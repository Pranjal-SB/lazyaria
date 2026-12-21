package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/browser/crx"
)

// startBrowser opens a page in a browser; it does nothing under go test.
var startBrowser = func(bin string, args ...string) error {
	if testing.Testing() { // a test must never start a real browser
		return nil
	}
	cmd := exec.Command(bin, args...)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// writeAtomic writes through a temp file and a rename, creating the dirs.
func writeAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".lazyaria-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(mode)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(b, '\n'), 0o644)
}

// pick resolves ids to browsers: none means every detected one.
func pick(e Env, ids []string) ([]Browser, error) {
	if len(ids) == 0 {
		return Detect(e), nil
	}
	var out []Browser
	for _, id := range ids {
		b, ok := ByID(id)
		if !ok {
			return nil, fmt.Errorf("unknown browser %q (known: %s)", id, strings.Join(IDs(), ", "))
		}
		if !e.native(b) && !e.sandboxed(b) {
			return nil, fmt.Errorf("%s was not found (no %s command on PATH, or it has no profile folder yet; start it once)", b.Name, b.Bins[0])
		}
		out = append(out, b)
	}
	return out, nil
}

// Install connects the named browsers (none named: every detected one) by
// writing per-user files only. A Chromium browser takes effect at its next
// start; a Firefox one also needs the add-on.
func Install(ctx context.Context, e Env, o InstallOptions, ids ...string) ([]Status, error) {
	bs, err := pick(e, ids)
	if err != nil {
		return nil, err
	}
	exe, err := filepath.Abs(o.Exe)
	if err != nil {
		return nil, err
	}
	exe = StableExe(e, exe)
	var (
		crxFile, crxVersion string
		crxErr              error
		crxDone             bool
		out                 []Status
	)
	for _, b := range bs {
		if !e.native(b) { // Flatpak/Snap only, or not installed at all
			out = append(out, StatusOf(e, b))
			continue
		}
		wrapper := func() error { return writeAtomic(WrapperPath(e), []byte(wrapperScript(exe)), 0o755) }
		if b.Kind == Chromium {
			if !crxDone {
				crxDone = true
				if crxFile, crxErr = FindCRX(ctx, e, o); crxErr == nil {
					data, err := os.ReadFile(crxFile)
					if err == nil {
						crxVersion, err = crx.Manifest(data)
					}
					if err == nil {
						err = writeAtomic(CRXPath(e), data, 0o644)
					}
					if err != nil {
						return out, err
					}
				}
			}
			if crxErr != nil {
				s := StatusOf(e, b)
				s.State, s.Detail, s.Fix = Broken, crxErr.Error(), "pass the extension with --crx FILE"
				out = append(out, s)
				continue
			}
			if err := wrapper(); err != nil { // only once the extension file is there
				return out, err
			}
			if err := writeJSON(e.HostManifestPath(b), map[string]any{
				"name": HostName, "description": "lazyaria browser capture", "path": WrapperPath(e),
				"type": "stdio", "allowed_origins": []string{"chrome-extension://" + ChromiumID() + "/"},
			}); err != nil {
				return out, err
			}
			if err := writeJSON(e.externalPath(b), map[string]string{
				"external_crx": CRXPath(e), "external_version": crxVersion,
			}); err != nil {
				return out, err
			}
		} else {
			if err := wrapper(); err != nil {
				return out, err
			}
			if err := writeJSON(e.HostManifestPath(b), map[string]any{
				"name": HostName, "description": "lazyaria browser capture", "path": WrapperPath(e),
				"type": "stdio", "allowed_extensions": []string{GeckoID},
			}); err != nil {
				return out, err
			}
		}
		st := StatusOf(e, b)
		if b.Kind == Firefox && st.State == AddonPending {
			if bin := e.binary(b); bin != "" {
				_ = startBrowser(bin, AMOURL) // best effort: status still says what is missing
			}
		}
		out = append(out, st)
	}
	return out, nil
}

// sharesGecko finds a detected Firefox-family browser, other than b and not
// in removing, that reads the same host file as b.
func (e Env) sharesGecko(b Browser, removing []Browser) (Browser, bool) {
	for _, o := range Known {
		if o.Kind != Firefox || o.ID == b.ID || e.HostManifestPath(o) != e.HostManifestPath(b) || !(e.native(o) || e.sandboxed(o)) {
			continue
		}
		if !slices.ContainsFunc(removing, func(r Browser) bool { return r.ID == o.ID }) {
			return o, true
		}
	}
	return Browser{}, false
}

// ours reports whether a JSON file in a browser dir is one lazyaria wrote.
func (e Env) ours(path string) bool {
	var m struct {
		Name string `json:"name"`
		CRX  string `json:"external_crx"`
	}
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &m) != nil {
		return false
	}
	return m.Name == HostName || (m.CRX != "" && filepath.Dir(m.CRX) == DataDir(e))
}

// Uninstall removes the files Install wrote for the named browsers (none
// named: all of them), and only those that are ours. A named browser need
// not be installed any more. Firefox and Zen share one host file, so it
// stays, with a line on w, while the other is detected and not being
// removed. Once no browser is connected, the wrapper and the extension
// files go too.
func Uninstall(e Env, w io.Writer, ids ...string) ([]Status, error) {
	if w == nil {
		w = io.Discard
	}
	bs := Known
	if len(ids) > 0 {
		bs = nil
		for _, id := range ids {
			b, ok := ByID(id)
			if !ok {
				return nil, fmt.Errorf("unknown browser %q (known: %s)", id, strings.Join(IDs(), ", "))
			}
			bs = append(bs, b)
		}
	}
	var out []Status
	for _, b := range bs {
		for _, p := range []string{e.HostManifestPath(b), e.externalPath(b)} {
			if p != "" && e.ours(p) {
				if b.Kind == Firefox && p == e.HostManifestPath(b) {
					if other, ok := e.sharesGecko(b, bs); ok {
						fmt.Fprintf(w, "kept %s: %s still uses it (run `lazyaria browser uninstall %s %s` to remove it)\n", p, other.Name, b.ID, other.ID)
						continue
					}
				}
				if err := os.Remove(p); err != nil {
					return out, err
				}
			}
		}
	}
	left := false
	for _, b := range Known {
		for _, p := range []string{e.HostManifestPath(b), e.externalPath(b)} {
			if p != "" && e.ours(p) {
				left = true
			}
		}
	}
	if !left {
		files, _ := filepath.Glob(filepath.Join(DataDir(e), "lazyaria*.crx"))
		for _, p := range append(files, WrapperPath(e)) {
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
				return out, err
			}
		}
	}
	for _, b := range bs {
		if e.native(b) || e.sandboxed(b) {
			out = append(out, StatusOf(e, b))
		}
	}
	return out, nil
}
