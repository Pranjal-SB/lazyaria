package tui

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/textutil"
)

// linksFileMax is the largest links file the form reads.
const linksFileMax = 4 << 20

// linksFileMsg is what reading the links file found.
type linksFileMsg struct {
	path  string
	links []string
	err   error
}

// readLinksFile returns the links in a text file, or one file:// link for a
// torrent file.
func readLinksFile(p string) ([]string, error) {
	abs, err := filepath.Abs(expandHome(strings.TrimSpace(p)))
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New(textNotAFile)
	}
	if st.Size() > linksFileMax {
		return nil, errTooBig
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(strings.ToLower(abs), ".torrent") || bytes.HasPrefix(data, []byte("d")) && bytes.Contains(data, []byte("4:info")) {
		return []string{"file://" + (&url.URL{Path: abs}).EscapedPath()}, nil
	}
	links := textutil.ExtractLinks(string(data))
	if len(links) == 0 {
		return nil, errNoLinks
	}
	return links, nil
}

// Reasons a links file is refused; each has its own message.
type linksFileErr int

const (
	errTooBig linksFileErr = iota + 1
	errNoLinks
)

func (e linksFileErr) Error() string { return strconv.Itoa(int(e)) }

// readLinksCmd reads the file off the update loop.
func readLinksCmd(p string) tea.Cmd {
	return func() tea.Msg {
		links, err := readLinksFile(p)
		return linksFileMsg{path: strings.TrimSpace(p), links: links, err: err}
	}
}

// linksFileLoaded adds the file's links to the form's.
func (m Model) linksFileLoaded(msg linksFileMsg) Model {
	f := &m.add
	if !f.open || f.busy || f.dup != nil {
		return m
	}
	name := filepath.Base(msg.path)
	if msg.err != nil {
		f.bad = true
		switch {
		case msg.err == errTooBig:
			f.msg = fmt.Sprintf(fmtLinksFileBig, name)
		case msg.err == errNoLinks:
			f.msg = fmt.Sprintf(fmtLinksFileNone, name)
		case errors.Is(msg.err, fs.ErrNotExist):
			f.msg = fmt.Sprintf(fmtLinksFileGone, msg.path)
		case errors.Is(msg.err, fs.ErrPermission):
			f.msg = fmt.Sprintf(fmtLinksFilePerm, msg.path)
		default:
			f.msg = fmt.Sprintf(fmtLinksFileRead, name, msg.err)
		}
		return m
	}
	all := f.links()
	if f.list {
		all = slices.Clone(f.rows)
	}
	old := len(all)
	for _, l := range msg.links {
		if !slices.Contains(all, l) {
			all = append(all, l)
		}
	}
	ticks := slices.Clone(f.ticks)
	f.setList(all)
	if f.list {
		copy(f.ticks, ticks)
	}
	f.fileOpen, f.bad = false, false
	f.setFocus(stopLink)
	f.msg = fmt.Sprintf(fmtLinksLoaded, len(all)-old, name)
	return m
}
