package tui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// execRecorder stands in for running commands.
type execRecorder struct {
	args [][]string
	err  error
}

func (r *execRecorder) run(c *exec.Cmd) error {
	r.args = append(r.args, c.Args)
	return r.err
}

// finishedFile is a finished job whose file is name, written in a new folder.
func finishedFile(t *testing.T, name string, mode os.FileMode) (*store.Job, string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("x"), mode); err != nil {
		t.Fatal(err)
	}
	j := job(9, name, store.Done, daemon.ActRemove, daemon.ActOpen, daemon.ActOpenFolder)
	j.Dir, j.Path = dir, p
	return j, dir
}

// openModel is a model on the Finished tab with j selected, running
// commands through r.
func openModel(t *testing.T, r *execRecorder, set func(*Options), jobs ...*store.Job) Model {
	t.Helper()
	o := options(t)
	o.Exec = r.run
	o.LookPath = func(string) (string, error) { return "", exec.ErrNotFound } // no gio: the setting runs as set
	if set != nil {
		set(&o)
	}
	var m tea.Model = New(o)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 90, Height: 30}) // no details pane, so a key gives only its own command
	d := newFakeDaemon(jobs...)
	m, _ = m.Update(connectedMsg{d: d, snap: daemon.Snapshot{Jobs: jobs, Summary: daemon.Summary{Done: len(jobs)}}})
	return update(m.(Model), key("3"))
}

// press sends k and feeds the message its command returns back in.
func press(t *testing.T, m Model, k tea.Msg) Model {
	t.Helper()
	r, cmd := m.Update(k)
	m = r.(Model)
	if cmd != nil {
		m = update(m, cmd())
	}
	return m
}

func TestOpenRunsCommandWithPath(t *testing.T) {
	j, _ := finishedFile(t, "paper.pdf", 0o644)
	var r execRecorder
	m := press(t, openModel(t, &r, nil, j), key("o"))
	if want := [][]string{{"xdg-open", j.Path}}; !slices.EqualFunc(r.args, want, slices.Equal) {
		t.Fatalf("ran %q, want %q", r.args, want)
	}
	if m.toast.text != "Opened paper.pdf" || m.toast.bad {
		t.Fatalf("toast %+v", m.toast)
	}
}

func TestOpenExecutableOpensFolder(t *testing.T) {
	j, dir := finishedFile(t, "paper.sh", 0o644)
	var r execRecorder
	m := press(t, openModel(t, &r, func(o *Options) { o.Settings.UI.OpenFolderCommand = "thunar" }, j), key("o"))
	if want := [][]string{{"thunar", dir}}; !slices.EqualFunc(r.args, want, slices.Equal) {
		t.Fatalf("ran %q, want %q", r.args, want)
	}
	if m.toast.text != "Opened the folder: paper.sh can run programs" {
		t.Fatalf("toast %+v", m.toast)
	}
}

func TestOpenFolderUsesFolderCommand(t *testing.T) {
	j, dir := finishedFile(t, "paper.pdf", 0o644)
	var r execRecorder
	press(t, openModel(t, &r, func(o *Options) { o.Settings.UI.OpenFolderCommand = "thunar --new" }, j), key("O"))
	press(t, openModel(t, &r, nil, j), key("O")) // empty: the file command
	if want := [][]string{{"thunar", "--new", dir}, {"xdg-open", dir}}; !slices.EqualFunc(r.args, want, slices.Equal) {
		t.Fatalf("ran %q, want %q", r.args, want)
	}
}

func TestOpenNotOfferedWhenUnfinished(t *testing.T) {
	var r execRecorder
	o := options(t)
	o.Exec = r.run
	m := connectedModel(t, 90, 30, actionDaemon())
	m.o = o
	if hasHint(m.hints(), actOpen) {
		t.Fatalf("a running job offers %v", m.hints())
	}
	if m = press(t, m, key("o")); len(r.args) > 0 || m.toast.text != "" {
		t.Fatalf("o on a running job ran %q, toast %q", r.args, m.toast.text)
	}
	// Done, but the daemon sent no path: nothing to open.
	j, _ := finishedFile(t, "paper.pdf", 0o644)
	j.Path = ""
	if press(t, openModel(t, &r, nil, j), key("o")); len(r.args) > 0 {
		t.Fatalf("o with no path ran %q", r.args)
	}
}

// The default xdg-open runs a terminal program such as an editor on the
// interface's own terminal, where it hangs; gio opens it in a new one.
func TestOpenPrefersGio(t *testing.T) {
	j, dir := finishedFile(t, "notes.txt", 0o644)
	var r execRecorder
	gio := func(o *Options) {
		o.LookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	}
	press(t, openModel(t, &r, gio, j), key("o"))
	press(t, openModel(t, &r, gio, j), key("O"))
	press(t, openModel(t, &r, func(o *Options) { gio(o); o.Settings.UI.OpenCommand = "mimeo" }, j), key("o"))
	want := [][]string{{"gio", "open", j.Path}, {"gio", "open", dir}, {"mimeo", j.Path}}
	if !slices.EqualFunc(r.args, want, slices.Equal) {
		t.Fatalf("ran %q, want %q", r.args, want)
	}
}

func TestOpenErrorToasts(t *testing.T) {
	j, _ := finishedFile(t, "paper.pdf", 0o644)
	r := execRecorder{err: errors.New("exit status 3")}
	m := press(t, openModel(t, &r, nil, j), key("o"))
	if m.toast.text != "Could not open paper.pdf: exit status 3" || !m.toast.bad {
		t.Fatalf("toast %+v", m.toast)
	}
	os.Remove(j.Path) // gone since it finished
	if m = press(t, openModel(t, &execRecorder{}, nil, j), key("o")); !m.toast.bad {
		t.Fatalf("a missing file gave toast %+v", m.toast)
	}
}
