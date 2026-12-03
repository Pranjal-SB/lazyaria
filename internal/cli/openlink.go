package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/addlink"
	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/ipc"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
)

// OpenLink is the hidden `lazyaria open-link <link|file>`: the desktop's
// links entry runs it for a clicked magnet link or .torrent file. It adds
// the job as a browser capture would (capture.confirm applies) and tells
// the user what happened with a desktop notification, since nothing else
// is on screen.
func OpenLink(ctx context.Context, args []string, out, errOut io.Writer) int {
	if len(args) > 0 && isHelp(args[0]) {
		fmt.Fprintln(errOut, "usage: lazyaria open-link <magnet link|.torrent file> (the desktop starts this; use `lazyaria add` by hand)")
		return exitOK
	}
	if len(args) != 1 {
		return fail(errOut, "open-link", usagef("give exactly one magnet link, link or .torrent file"))
	}
	link := args[0]
	display := linkDisplay(link)
	var p daemon.AddParams
	var err error
	if st, serr := os.Stat(link); serr == nil && st.Mode().IsRegular() {
		p, err = addlink.File(link)
	} else {
		p, err = addlink.Params(link)
	}
	var j *store.Job
	if err == nil {
		p.Confirm = true
		var c *ipc.Client
		if c, err = connect(ctx); err == nil {
			defer c.Close()
			j, err = c.Add(ctx, p)
		}
	}
	name := display
	if j != nil && j.Name != "" {
		name = j.Name
	}
	_, skipped := errors.AsType[*daemon.SkippedError](err)
	if d, ok := errors.AsType[*daemon.DuplicateError](err); ok && d.Existing != nil {
		skipped = true // ask: the job is already there, nothing to confirm from a click
		if d.Existing.Name != "" {
			name = d.Existing.Name
		}
	}
	switch {
	case skipped:
		notify(ctx, "Already in lazyaria", safeText(name))
	case err != nil:
		msg := safeText(strings.ReplaceAll(err.Error(), link, display))
		notify(ctx, "lazyaria could not add this link", safeText(display)+": "+msg)
		fmt.Fprintf(errOut, "%s open-link: %s\n", Prog, msg)
		return exitCode(err)
	case j != nil && j.State == store.Paused:
		notify(ctx, "Waiting in lazyaria", safeText(name)+" · open lazyaria to start")
	default:
		notify(ctx, "Added to lazyaria", safeText(name))
	}
	return exitOK
}

// linkDisplay is what to call link in a notification: a magnet's name or
// hash, a file's base name, else the link without credentials and query.
func linkDisplay(link string) string {
	if strings.HasPrefix(strings.ToLower(link), "magnet:?") {
		q, _ := url.ParseQuery(link[8:])
		if dn := q.Get("dn"); dn != "" {
			return cut(dn)
		}
		return cut(strings.TrimPrefix(q.Get("xt"), "urn:"))
	}
	if len(link) >= 7 && strings.EqualFold(link[:7], "file://") {
		if u, err := url.Parse(link); err == nil {
			return cut(filepath.Base(u.Path))
		}
	}
	if !strings.Contains(link, "://") {
		return cut(filepath.Base(link))
	}
	return cut(noQuery(textutil.MaskURL(link)))
}

// noQuery drops the query and fragment, where tokens live.
func noQuery(u string) string {
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		return u[:i]
	}
	return u
}

// safeText masks every link inside s.
func safeText(s string) string {
	for _, l := range textutil.ExtractLinks(s) {
		s = strings.ReplaceAll(s, l, noQuery(textutil.MaskURL(textutil.StripUserinfo(l, "***@"))))
	}
	return s
}

func cut(s string) string {
	if r := []rune(s); len(r) > 80 {
		return string(r[:79]) + "…"
	}
	return s
}

// markupEscaper escapes only what a markup parser reads; quotes stay as they are
// because gnome-shell would show an escaped one literally.
var markupEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// notify shows a desktop notification; no notify-send, no notification.
func notify(ctx context.Context, title, body string) {
	path, err := exec.LookPath("notify-send")
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// Servers (mako, dunst, GNOME) parse the body as markup, and a name comes from the web.
	_ = exec.CommandContext(ctx, path, "--app-name=lazyaria", "--icon="+browser.IconName, "--", title, markupEscaper.Replace(body)).Run()
}
