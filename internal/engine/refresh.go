package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/aria2"
)

// errStopped means the download stopped with an error while we waited for
// the pause; it is refreshed by re-adding instead.
var errStopped = errors.New("download stopped during refresh")

// ChangeURI points ref at a fresh link. A running download keeps its ref
// and switches URI in place; a paused or stopped one is re-added under the
// same gid (a paused one stays paused), and its .aria2 control file makes
// it resume. Only if aria2 refuses the old gid does the download come back
// under a new ref.
func (e *aria2Engine) ChangeURI(ctx context.Context, ref EngineRef, uri string, set map[string]string) (EngineRef, string, error) {
	if err := checkRefreshURI(uri); err != nil {
		return "", "", err
	}
	if err := checkOptions(set); err != nil {
		return "", "", err
	}
	auth := map[string]string{}
	clean := SplitAuth([]string{uri}, "", "", auth)[0]
	drops := false // a deletion cannot be done on a running download
	for k, v := range set {
		if v == "" {
			drops = true
		} else {
			auth[k] = v // changeOption on a running download, an add option otherwise
		}
	}
	unpause := false // the download was running: the paused path adds it again running
	for {
		var s aria2.Status
		if err := e.call(ctx, "aria2.tellStatus", &s, string(ref), []string{"status", "dir", "files", "bittorrent", "completedLength"}); err != nil {
			return "", "", fmt.Errorf("refresh %s: %w", ref, err)
		}
		if s.Bittorrent != nil {
			return "", "", ErrNotSupported
		}
		switch s.Status {
		case "paused":
			// changeUri on a paused download that has started makes aria2
			// open connections for it while its file is closed; seconds
			// later it fails with error 17 "Write disk cache flush failure"
			// (aria2 1.37). Removing and re-adding it paused avoids that.
			// Its options are read first: aria2 may forget it on remove.
			opts := e.keptOptions(ctx, ref)
			for k, v := range set {
				if v == "" {
					delete(opts, k)
				}
			}
			if !unpause {
				opts["pause"] = "true"
			}
			if err := e.call(ctx, "aria2.remove", nil, string(ref)); err != nil {
				return "", "", fmt.Errorf("refresh %s: %w", ref, err)
			}
			if _, err := e.waitState(ctx, ref, stopped...); err != nil && !isNotFound(err) {
				return "", "", fmt.Errorf("refresh %s: %w", ref, err)
			}
			return e.readd(ctx, ref, &s, clean, auth, opts)
		case "active", "waiting":
			if drops {
				if err := e.pause(ctx, ref); errors.Is(err, errStopped) {
					continue // it stopped on its own first: reread
				} else if err != nil {
					return "", "", fmt.Errorf("refresh %s: %w", ref, err)
				}
				if _, err := e.waitState(ctx, ref, "paused", "complete", "error", "removed"); err != nil {
					return "", "", fmt.Errorf("refresh %s: %w", ref, err)
				}
				unpause, drops = true, false
				continue // reread, then take the paused path
			}
			err := e.swapURI(ctx, ref, clean, auth)
			if errors.Is(err, errStopped) {
				continue // reread dir and files, then take the re-add path
			}
			if err != nil && !errors.Is(err, ErrAlreadyComplete) {
				err = fmt.Errorf("refresh %s: %w", ref, err)
			}
			if err != nil {
				return "", "", err
			}
			return ref, "", nil
		case "error":
			opts := e.keptOptions(ctx, ref)
			for k, v := range set {
				if v == "" {
					delete(opts, k)
				}
			}
			// A download in error was not running, so it comes back held;
			// the daemon's scheduler starts it.
			opts["pause"] = "true"
			return e.readd(ctx, ref, &s, clean, auth, opts)
		case "removed":
			return "", "", fmt.Errorf("refresh %s: the download was removed; add the link again", ref)
		}
		return "", "", ErrAlreadyComplete
	}
}

// pause pauses a download that was running a moment ago. aria2 refuses with
// "cannot be paused now" while a download is just starting or finishing, so
// it asks again; errStopped if the download left active and waiting meanwhile.
func (e *aria2Engine) pause(ctx context.Context, ref EngineRef) error {
	for try := 0; ; try++ {
		err := e.call(ctx, "aria2.pause", nil, string(ref))
		if err == nil {
			return nil
		}
		var s aria2.Status
		if e.call(ctx, "aria2.tellStatus", &s, string(ref), []string{"status"}) != nil {
			return err
		}
		if s.Status == "paused" { // the pause applied although the call failed
			return nil
		}
		if s.Status != "active" && s.Status != "waiting" {
			return errStopped
		}
		if try == 40 {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// swapURI does pause, changeUri, unpause on a running download.
func (e *aria2Engine) swapURI(ctx context.Context, ref EngineRef, uri string, auth map[string]string) (err error) {
	if err := e.pause(ctx, ref); err != nil {
		return err
	}
	// Never leave a download we paused stuck paused, even on failure.
	// Only a download that finished or failed meanwhile is left alone.
	keepStopped := false
	defer func() {
		if keepStopped {
			return
		}
		if uerr := e.call(context.WithoutCancel(ctx), "aria2.unpause", nil, string(ref)); err == nil {
			err = uerr
		}
	}()
	// unpause only works once the pause has finished; the download may
	// also finish or fail first.
	st, werr := e.waitState(ctx, ref, "paused", "complete", "error", "removed")
	switch {
	case werr != nil:
		return werr
	case st == "complete":
		keepStopped = true
		return ErrAlreadyComplete
	case st == "error":
		keepStopped = true
		return errStopped
	case st == "removed":
		return errors.New("the download was removed while refreshing")
	}
	// Read the list only now: aria2 repeats a URI to fill split and returns
	// in-use copies to the list on pause, so an earlier read misses some.
	var cur []aria2.URI
	if err := e.call(ctx, "aria2.getUris", &cur, string(ref)); err != nil {
		return err
	}
	old := make([]string, len(cur))
	for i, u := range cur {
		old[i] = u.URI
	}
	if err := e.call(ctx, "aria2.changeUri", nil, string(ref), 1, old, []string{uri}, 0); err != nil {
		return err
	}
	if len(auth) > 0 {
		return e.call(ctx, "aria2.changeOption", nil, string(ref), auth)
	}
	return nil
}

// alwaysCopy are kept on re-add even when they equal the global value.
var alwaysCopy = []string{"header", "http-user", "http-passwd", "ftp-user", "ftp-passwd"}

// keptOptions are the options ref's download set itself, to carry over to
// a re-add. A value equal to the global one came from aria2's defaults and
// must keep following them. aria2 returns list-valued options like header
// as arrays, which addUri accepts as is.
func (e *aria2Engine) keptOptions(ctx context.Context, ref EngineRef) map[string]any {
	opts := map[string]any{}
	var cur, global map[string]any
	// Without the globals every allowed option is kept, which is still correct.
	_ = e.call(ctx, "aria2.getGlobalOption", &global)
	if e.call(ctx, "aria2.getOption", &cur, string(ref)) == nil {
		for k, v := range cur {
			if !slices.Contains(AllowedOptions, k) || k == "pause" {
				continue
			}
			if slices.Contains(alwaysCopy, k) || !reflect.DeepEqual(v, global[k]) {
				opts[k] = v
			}
		}
	}
	return opts
}

// readd adds ref's download again from s with opts (see keptOptions), under
// the same gid when aria2 allows it.
func (e *aria2Engine) readd(ctx context.Context, ref EngineRef, s *aria2.Status, uri string, auth map[string]string, opts map[string]any) (newRef EngineRef, restarted string, err error) {
	for k, v := range auth {
		opts[k] = v
	}
	opts["dir"] = s.Dir
	derived := false
	if len(s.Files) > 0 && s.Files[0].Path != "" {
		if rel, err := filepath.Rel(s.Dir, s.Files[0].Path); err == nil && !strings.HasPrefix(rel, "..") {
			opts["out"], derived = rel, true
		}
	}
	// The old download wrote nothing, or never learned its file: a file at
	// the name now is not its own, so aria2 renames beside it rather than
	// resuming into it. A partial with its .aria2 still resumes; without it
	// aria2 would trust the file, preallocated to full size, and call it
	// complete, so the download starts over beside it.
	if s.CompletedLength == 0 || !derived || !hasControlFile(s.Files[0].Path) {
		opts["continue"] = "false"
		if s.CompletedLength > 0 && derived {
			restarted = s.Files[0].Path
		}
	}
	opts["allow-overwrite"] = "false" // see Add
	// A failure here only means the gid is still taken; the add below says so.
	_ = e.call(ctx, "aria2.removeDownloadResult", nil, string(ref))
	opts["gid"] = string(ref)
	var gid string
	err = e.call(ctx, "aria2.addUri", &gid, []string{uri}, opts)
	// Only a refusal from aria2 is safe to retry: after a timeout or a drop
	// the first add may have gone through, and a second would duplicate it.
	var rpcErr *aria2.RPCError
	if err != nil && errors.As(err, &rpcErr) {
		delete(opts, "gid")
		err = e.call(ctx, "aria2.addUri", &gid, []string{uri}, opts)
	}
	if err != nil {
		return "", "", fmt.Errorf("refresh %s: re-add: %w", ref, err)
	}
	return EngineRef(gid), restarted, nil
}

// hasControlFile: path has the .aria2 control file a resume needs.
func hasControlFile(path string) bool {
	_, err := os.Stat(path + ".aria2")
	return err == nil
}
