package tui

import (
	"context"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/textutil"
)

func (m Model) key(k tea.KeyPressMsg) (Model, tea.Cmd) {
	a := m.actionFor(k.String())
	switch {
	case k.String() == "ctrl+c":
		return m, tea.Quit
	case m.set.open:
		return m.settingsInput(k)
	case m.first.open:
		return m.firstRunKey(k)
	case m.remove.open():
		return m.removeKey(k)
	case m.add.open:
		return m.formKey(k)
	case m.prompt.open():
		return m.promptKey(k)
	case m.menu.open():
		return m.menuKey(k)
	case m.upd.open:
		return m.whatsNewKey(k)
	case m.help:
		switch {
		case a == actHelp || a == actQuit || k.String() == "esc":
			m.help = false
		case a == actDown:
			m.helpScroll(1)
		case a == actUp:
			m.helpScroll(-1)
		case a == actPageDown:
			m.helpScroll(m.h)
		case a == actPageUp:
			m.helpScroll(-m.h)
		}
		return m, nil
	case m.filter.focused:
		return m.filterKey(k)
	case m.filter.on && k.String() == "esc":
		m.closeFilter()
		return m, nil
	}
	return m.run(a)
}

// run does what an action means on the list. Keys and footer clicks both
// come here.
func (m Model) run(a string) (Model, tea.Cmd) {
	l := m.layout()
	if slices.Contains(selectionKeys, a) {
		m.selMoved = time.Time{} // the person moved; what they see is what they get
	}
	if m.filter.on && slices.Contains(tabActions, a) {
		m.closeFilter()
	}
	if slices.Contains(jobActions, a) {
		if m.filter.stale() || m.selJustMoved() {
			return m, nil
		}
		return m.jobAction(a, m.selected())
	}
	switch a {
	case actQuit:
		return m, tea.Quit
	case actWhatsNew:
		return m.openWhatsNew()
	case actDown:
		m.move(1)
	case actUp:
		m.move(-1)
	case actTop:
		m.move(-len(m.jobs))
	case actBottom:
		m.move(len(m.jobs))
	case actPageUp:
		m.move(-l.visibleRows())
	case actPageDown:
		m.move(l.visibleRows())
	case actTab1, actTab2, actTab3, actTab4:
		if i := int(a[len(a)-1] - '1'); i < m.tabsShown() {
			m.tab = i
		}
	case actNextTab:
		m.tab = (m.tab + 1) % m.tabsShown()
	case actPrevTab:
		m.tab = (m.tab + m.tabsShown() - 1) % m.tabsShown()
	case actDetails:
		if l.narrow() {
			m.showDetails = !m.showDetails
		}
	case actDetDown:
		m.detTop = min(m.detTop+1, m.detailsMaxTop())
	case actDetUp:
		m.detTop = max(m.detTop-1, 0)
	case actDetView:
		if j := m.selected(); j != nil && isTorrent(j) {
			m.detView, m.detTop = (m.detView+1)%3, 0
		} else if j != nil {
			return m, m.showToast(toast{text: textNotTorrent})
		}
	case actPauseAll:
		return m, m.pauseAll()
	case actResumeAll:
		return m, m.resumeAll()
	case actGlobalLimit:
		return m, m.askGlobalLimits()
	case actUndo:
		return m.undo()
	case actHelp:
		m.help, m.helpTop = true, 0
	case actAdd:
		return m.openAdd(nil)
	case actFilter:
		return m.openFilter()
	case actSettings:
		return m.openSettings()
	}
	return m, nil
}

// jobActions act on the selected job. They wait while the filter's rows
// are not yet the results for what was typed. New job keys belong here.
var jobActions = []string{actToggle, actRemove, actStopSeeding, actRefresh, actOpen, actOpenFolder, actCopyLink, actCopyPath, actLimit, actSeedLimits, actFirstLast, actMoveTop, actMoveUp, actMoveDown, actMoveBottom}

// jobAction runs an action on j: the selected job for a key.
func (m Model) jobAction(a string, j *store.Job) (Model, tea.Cmd) {
	if j == nil {
		return m, nil
	}
	if why := notApplicable(a, j); why != "" {
		return m, m.showToast(toast{text: why})
	}
	switch a {
	case actToggle:
		return m, m.toggle(j)
	case actRemove:
		if allows(j, daemon.ActRemove) {
			m.remove = newRemoveModal(j.ID, j.Name)
		}
	case actStopSeeding:
		return m, m.stopSeeding(j)
	case actRefresh:
		return m.openRefresh(j), nil
	case actOpen:
		return m, m.openFile(j)
	case actOpenFolder:
		return m, m.openFolder(j)
	case actCopyLink:
		return m, m.copyLink(j)
	case actCopyPath:
		return m, m.copyPath(j)
	case actLimit:
		return m.openJobLimit(j), nil
	case actSeedLimits:
		return m.openSeedLimits(j), nil
	case actFirstLast:
		return m, m.toggleFirstLast(j)
	case actMoveTop:
		return m, m.moveJob(j, "top")
	case actMoveUp:
		return m, m.moveJob(j, "up")
	case actMoveDown:
		return m, m.moveJob(j, "down")
	case actMoveBottom:
		return m, m.moveJob(j, "bottom")
	}
	return m, nil
}

// allows says whether the daemon lists action a for j.
func allows(j *store.Job, a string) bool { return j != nil && slices.Contains(j.Actions, a) }

// canRefresh says j is failed or expired and the daemon takes a new link for it.
func canRefresh(j *store.Job) bool { return allows(j, daemon.ActRefresh) && j.State == store.Error }

// notApplicable is why action a does nothing for j, or "" when it can run.
func notApplicable(a string, j *store.Job) string {
	switch a {
	case actStopSeeding:
		if !allows(j, daemon.ActStopSeeding) {
			return textNotSeeding
		}
	case actRefresh:
		if !canRefresh(j) {
			return textRefreshOnly
		}
	case actOpen:
		if !allows(j, daemon.ActOpen) || j.Path == "" {
			return textNotFinished
		}
	case actSeedLimits, actFirstLast:
		if !isTorrent(j) {
			return textNotTorrent
		}
	case actMoveTop, actMoveUp, actMoveDown, actMoveBottom:
		if !allows(j, daemon.ActMove) {
			return fmt.Sprintf(fmtMoveNotWaiting, j.Num)
		}
	}
	return ""
}

// openAdd opens the add form with links filled in, saving to the daemon's
// folder, which it only knows once connected.
func (m Model) openAdd(links []string) (Model, tea.Cmd) {
	if m.d == nil {
		return m, m.showToast(toast{text: textNotConnected})
	}
	m.add = newAddForm(m.theme, m.status.DownloadDir, links)
	m.add.setWidth(m.formFieldWidth())
	return m, nil
}

func (m Model) formFieldWidth() int { return min(formMaxW, m.layout().w-2) - 7 }

// paste goes to the focused text field. Elsewhere the links in it open
// the add form, unless ui.paste_detection is off.
func (m Model) paste(msg tea.PasteMsg) (Model, tea.Cmd) {
	switch {
	case m.set.open:
		return m.settingsInput(msg)
	case m.first.open:
		if m.first.focus == frDir && !m.first.busy {
			m.first.dir, _ = m.first.dir.Update(msg)
		}
		return m, nil
	case m.add.open:
		return m.formInput(msg)
	case m.prompt.open():
		var cmd tea.Cmd
		m.prompt, cmd = m.prompt.Update(msg)
		return m, cmd
	case m.filter.focused && !m.remove.open() && !m.help && !m.menu.open():
		return m.filterInput(msg)
	case m.remove.open() || m.help || m.menu.open() || !m.o.Settings.UI.PasteDetection:
		return m, nil
	}
	links := textutil.ExtractLinks(msg.Content)
	if len(links) == 0 {
		return m, m.showToast(toast{text: textNoLinks})
	}
	return m.openAdd(links)
}

// toggle pauses or resumes j, whichever the daemon allows.
func (m Model) toggle(j *store.Job) tea.Cmd {
	switch {
	case allows(j, daemon.ActPause):
		return m.pauseResume(j.ID, daemon.ActPause)
	case allows(j, daemon.ActResume):
		return m.pauseResume(j.ID, daemon.ActResume)
	}
	return nil
}

// pauseResume pauses (daemon.ActPause) or resumes the job with id.
func (m Model) pauseResume(id, act string) tea.Cmd {
	if m.d == nil {
		return nil
	}
	ids := []string{id}
	if act == daemon.ActPause {
		return m.act(act, ids, func(ctx context.Context, d Daemon) error { return d.Pause(ctx, ids...) })
	}
	return m.act(act, ids, func(ctx context.Context, d Daemon) error { return d.Resume(ctx, ids...) })
}

// removeJobs asks the daemon to remove jobs; the reply carries the undo token.
func (m Model) removeJobs(ids []string, name string, deleteFiles bool) tea.Cmd {
	if m.d == nil {
		return nil
	}
	d, ctx := m.d, m.o.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	// No deadline: moving files to the Trash across disks can take long,
	// and giving up here would lose the undo token while the daemon goes on.
	return m.cmd(func() tea.Msg {
		token, _, err := d.Remove(ctx, ids, deleteFiles)
		return doneMsg{act: daemon.ActRemove, ids: ids, name: name, undo: token, err: err}
	})
}

// undo puts back what the toast says was removed, while the toast shows.
func (m Model) undo() (Model, tea.Cmd) {
	token, name, d := m.toast.undo, m.toast.name, m.d
	if token == "" || d == nil {
		return m, m.showToast(toast{text: textNothingUndo})
	}
	m.toast = toast{}
	return m, m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		return doneMsg{act: actUndo, name: name, err: d.Undo(ctx, token)}
	})
}

// done shows how an action went: the daemon's message when it failed.
func (m Model) done(msg doneMsg) (Model, tea.Cmd) {
	switch {
	case msg.err != nil:
		return m, m.showToast(toast{text: msg.err.Error(), bad: true})
	case msg.note != "":
		return m, m.showToast(toast{text: msg.note, bad: msg.bad})
	case msg.act == daemon.ActRemove:
		return m, m.showToast(toast{text: fmt.Sprintf(fmtRemoved, msg.name), undo: msg.undo, name: msg.name})
	case msg.act == actUndo:
		return m, m.showToast(toast{text: fmt.Sprintf(fmtRestored, msg.name)})
	}
	return m, nil
}

// Actions that pick what is selected.
var selectionKeys = []string{actDown, actUp, actTop, actBottom, actPageUp, actPageDown,
	actTab1, actTab2, actTab3, actTab4, actNextTab, actPrevTab}

// selectionGuard is how long space and remove do nothing after the
// daemon moved the selection to another job, so a key meant for the job
// that just left does not hit its neighbour.
const selectionGuard = 300 * time.Millisecond

func (m Model) selJustMoved() bool {
	return !m.selMoved.IsZero() && m.now().Sub(m.selMoved) < selectionGuard
}
