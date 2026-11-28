package tui

import (
	"cmp"
	"fmt"
	"os/exec"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/opener"
	"github.com/Pranjal-SB/lazyaria/internal/store"
)

// runner is how commands run: Options.Exec, else opener.Launch.
func (m Model) runner() func(*exec.Cmd) error {
	if m.o.Exec != nil {
		return m.o.Exec
	}
	return opener.Launch
}

// lookPath finds a program: Options.LookPath, else exec.LookPath.
func (m Model) lookPath() func(string) (string, error) {
	if m.o.LookPath != nil {
		return m.o.LookPath
	}
	return exec.LookPath
}

// openFile opens a finished job's file with ui.open_command. The check
// for a file that could run a program happens here, at launch time:
// such a file, or a link to one, opens its folder instead.
func (m Model) openFile(j *store.Job) tea.Cmd {
	if !allows(j, daemon.ActOpen) || j.Path == "" {
		return nil
	}
	look := m.lookPath()
	fileCmd := opener.Resolve(m.o.Settings.UI.OpenCommand, look)
	folderCmd := opener.Resolve(cmp.Or(m.o.Settings.UI.OpenFolderCommand, m.o.Settings.UI.OpenCommand), look)
	path, name, run := j.Path, j.Name, m.runner()
	return m.cmd(func() tea.Msg {
		target, folder, err := opener.Target(path)
		if err != nil {
			return doneMsg{note: fmt.Sprintf(fmtCannotOpen, name, err), bad: true}
		}
		tmpl, note := fileCmd, fmt.Sprintf(fmtOpened, name)
		if folder {
			tmpl = folderCmd
			if target != path {
				note = fmt.Sprintf(fmtOpenedGuard, name)
			}
		}
		return runOpener(run, tmpl, target, name, note)
	})
}

// openFolder opens the folder a job saves to, or the one its finished
// file is in, with ui.open_folder_command.
func (m Model) openFolder(j *store.Job) tea.Cmd {
	if !allows(j, daemon.ActOpenFolder) {
		return nil
	}
	tmpl := opener.Resolve(cmp.Or(m.o.Settings.UI.OpenFolderCommand, m.o.Settings.UI.OpenCommand), m.lookPath())
	run := m.runner()
	dir := j.Dir
	if j.Path != "" {
		dir = filepath.Dir(j.Path)
	}
	return m.cmd(func() tea.Msg {
		return runOpener(run, tmpl, dir, home(dir), fmt.Sprintf(fmtOpenedFolder, home(dir)))
	})
}

func runOpener(run func(*exec.Cmd) error, tmpl, target, name, note string) tea.Msg {
	c, err := opener.Command(tmpl, target)
	if err == nil {
		err = run(c)
	}
	if err != nil {
		return doneMsg{note: fmt.Sprintf(fmtCannotOpen, name, err), bad: true}
	}
	return doneMsg{note: note}
}
