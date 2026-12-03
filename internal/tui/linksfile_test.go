package tui

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
)

func ctrlO() tea.Msg { return tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl} }

func typeIn(m Model, s string) Model {
	for _, r := range s {
		m = update(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

func localModel(t *testing.T) Model {
	t.Helper()
	m := sampleModel(t, 120, 40)
	m.o.LocalFiles = true
	return m
}

// loadFile opens the file row, types the path and presses enter, then
// delivers the message the read cmd returns.
func loadFile(t *testing.T, m Model, path string) Model {
	t.Helper()
	m = typeIn(update(m, ctrlO()), path)
	r, cmd := m.Update(key("enter"))
	m = r.(Model)
	if cmd == nil {
		t.Fatal("enter in the file field returned no cmd")
	}
	return update(m, cmd())
}

func writeTmp(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLinksFileAppends(t *testing.T) {
	p := writeTmp(t, "links.txt", []byte("see http://a/1 and http://b/2\nhttp://c/3 junk"))
	m := update(localModel(t), key("a"), tea.PasteMsg{Content: "http://a/1"})
	m = loadFile(t, m, p)
	want := []string{"http://a/1", "http://b/2", "http://c/3"}
	if !m.add.list || !slices.Equal(m.add.rows, want) || m.add.checked() != 3 {
		t.Fatalf("rows %q checked %d list %v", m.add.rows, m.add.checked(), m.add.list)
	}
	if m.add.msg != fmt.Sprintf(fmtLinksLoaded, 2, "links.txt") || m.add.bad || m.add.focus != stopLink || m.add.fileOpen {
		t.Fatalf("msg %q bad %v focus %d open %v", m.add.msg, m.add.bad, m.add.focus, m.add.fileOpen)
	}
}

func TestLinksFileTilde(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	if err := os.WriteFile(filepath.Join(h, "links.txt"), []byte("http://a/1"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := loadFile(t, update(localModel(t), key("a")), "~/links.txt")
	if got := m.add.links(); !slices.Equal(got, []string{"http://a/1"}) {
		t.Fatalf("links %q", got)
	}
}

func TestLinksFileTorrent(t *testing.T) {
	data := []byte("d4:infod4:name1:xee")
	for _, name := range []string{"x.TORRENT", "download"} {
		p := writeTmp(t, name, data)
		m := loadFile(t, update(localModel(t), key("a")), p)
		if want := "file://" + (&url.URL{Path: p}).EscapedPath(); !slices.Equal(m.add.links(), []string{want}) {
			t.Fatalf("%s: links %q, want %q", name, m.add.links(), want)
		}
		it := m.add.items()
		if len(it) != 1 {
			t.Fatalf("items %+v", it)
		}
		if ap, err := resolve(it[0]); err != nil || string(ap.Torrent) != string(data) {
			t.Fatalf("%s: params %+v (%v)", name, ap, err)
		}
	}
}

func TestLinksFileErrors(t *testing.T) {
	dir := t.TempDir()
	big := writeTmp(t, "big.txt", make([]byte, linksFileMax+1))
	none := writeTmp(t, "none.txt", []byte("no links here"))
	for _, c := range []struct{ path, want string }{
		{filepath.Join(dir, "missing"), "Could not read"},
		{dir, "Could not read"},
		{big, "big.txt is larger than 4 MiB"},
		{none, "No links found in none.txt"},
	} {
		m := update(localModel(t), key("a"), tea.PasteMsg{Content: "http://a/1"})
		m = loadFile(t, m, c.path)
		if !m.add.open || !m.add.bad || !strings.Contains(m.add.msg, c.want) {
			t.Fatalf("%s: open %v bad %v msg %q", c.path, m.add.open, m.add.bad, m.add.msg)
		}
		if !slices.Equal(m.add.links(), []string{"http://a/1"}) {
			t.Fatalf("%s: links %q", c.path, m.add.links())
		}
	}
}

func TestLinksFileReadInCmd(t *testing.T) {
	p := writeTmp(t, "l.txt", []byte("http://a/1 http://b/2"))
	m := typeIn(update(localModel(t), key("a"), ctrlO()), p)
	r, cmd := m.Update(key("enter"))
	m = r.(Model)
	if cmd == nil || len(m.add.links()) != 0 {
		t.Fatalf("cmd nil %v, links %q before the message", cmd == nil, m.add.links())
	}
	m = update(m, cmd())
	if len(m.add.links()) != 2 {
		t.Fatalf("links %q after the message", m.add.links())
	}
}

func TestLinksFileHidden(t *testing.T) {
	m := sampleModel(t, 120, 40) // LocalFiles off
	m = update(m, key("a"), ctrlO())
	if m.add.fileOpen || m.add.focus != stopLink {
		t.Fatal("ctrl+o opened the file row with LocalFiles off")
	}
	if strings.Contains(fmt.Sprint(m.View().Content), textLinksFileKey) {
		t.Fatal("the view shows the links-file key")
	}
	m, _ = m.formClick(stopIDs[stopFile])
	if m.add.fileOpen || m.add.focus == stopFile {
		t.Fatal("a click opened the file row with LocalFiles off")
	}
}

func TestLinksFileEsc(t *testing.T) {
	m := update(localModel(t), key("a"), ctrlO())
	if !m.add.fileOpen || m.add.focus != stopFile {
		t.Fatalf("open %v focus %d", m.add.fileOpen, m.add.focus)
	}
	m = update(m, key("esc"))
	if !m.add.open || m.add.fileOpen || m.add.focus != stopLink {
		t.Fatalf("first esc: open %v file %v focus %d", m.add.open, m.add.fileOpen, m.add.focus)
	}
	if m = update(m, key("esc")); m.add.open {
		t.Fatal("second esc left the form open")
	}
}

func TestLinksFileClick(t *testing.T) {
	m := update(localModel(t), key("a"))
	if !strings.Contains(fmt.Sprint(m.View().Content), textLinksFileKey) {
		t.Fatal("the view lacks the links-file key")
	}
	m, _ = m.formClick(stopIDs[stopFile])
	if !m.add.fileOpen || m.add.focus != stopFile {
		t.Fatalf("open %v focus %d", m.add.fileOpen, m.add.focus)
	}
}

func TestLinksFileFormFits(t *testing.T) {
	var many []string
	for i := 1; i <= 12; i++ {
		many = append(many, fmt.Sprintf("https://example.com/files/part-%02d.bin", i))
	}
	for _, h := range []int{24, 20} {
		for _, c := range []struct {
			local, open bool
		}{{false, false}, {true, false}, {true, true}} {
			m := sampleModel(t, 80, h)
			m.o.LocalFiles = c.local
			m = update(m, tea.PasteMsg{Content: strings.Join(many, " ")})
			m.add.msg = fmt.Sprintf(fmtLinksLoaded, 2, "links.txt")
			if c.open {
				m = update(m, ctrlO())
			}
			ov := m.formView(m.w)
			if n := strings.Count(ov.body, "\n") + 1; n > h-2 {
				t.Errorf("h=%d local=%v open=%v: form is %d lines, want at most %d", h, c.local, c.open, n, h-2)
			}
		}
	}
}

func TestLinksFileGolden(t *testing.T) {
	var many []string
	for i := 1; i <= 12; i++ {
		many = append(many, fmt.Sprintf("https://example.com/files/part-%02d.bin", i))
	}
	tc := goldenCase{name: "add_links_file_80x24_ansi", w: 80, h: 24, d: sampleDaemon(),
		keys: []tea.Msg{tea.PasteMsg{Content: strings.Join(many, " ")}, ctrlO()},
		set:  func(o *Options) { o.LocalFiles = true }}
	tc.profile = colorprofile.ANSI
	t.Run(tc.name, func(t *testing.T) { runGolden(t, tc) })
}
