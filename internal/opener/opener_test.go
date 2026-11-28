package opener

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func write(t *testing.T, path string, mode os.FileMode) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

// resolve is dir with symlinks resolved, as Target returns paths.
func resolve(t *testing.T, dir string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func check(t *testing.T, path, wantTarget string, wantFolder bool) {
	t.Helper()
	got, folder, err := Target(path)
	if err != nil || got != wantTarget || folder != wantFolder {
		t.Fatalf("Target(%s) = %q, %v, %v; want %q, %v", path, got, folder, err, wantTarget, wantFolder)
	}
}

func TestTargetPlainFile(t *testing.T) {
	dir := resolve(t, t.TempDir())
	p := write(t, filepath.Join(dir, "paper.pdf"), 0o644)
	check(t, p, p, false)
}

func TestTargetExecutableOpensFolder(t *testing.T) {
	dir := resolve(t, t.TempDir())
	check(t, write(t, filepath.Join(dir, "tool"), 0o755), dir, true)
	check(t, write(t, filepath.Join(dir, "group-only"), 0o610), dir, true)
	check(t, write(t, filepath.Join(dir, "setup.sh"), 0o644), dir, true) // a script runs without its x bit
	check(t, write(t, filepath.Join(dir, "App.AppImage"), 0o644), dir, true)
}

func TestTargetDesktopFileOpensFolder(t *testing.T) {
	dir := resolve(t, t.TempDir())
	check(t, write(t, filepath.Join(dir, "paper.pdf.desktop"), 0o644), dir, true)
	check(t, write(t, filepath.Join(dir, "LAUNCH.DESKTOP"), 0o644), dir, true)
}

func TestTargetSymlinkToExecutable(t *testing.T) {
	dir := resolve(t, t.TempDir())
	exe := write(t, filepath.Join(dir, "tool"), 0o755)
	link := filepath.Join(dir, "paper.pdf")
	if err := os.Symlink(exe, link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	check(t, link, dir, true)

	// A link that leaves its folder opens that folder, not the target's.
	other := resolve(t, t.TempDir())
	doc := write(t, filepath.Join(other, "doc.pdf"), 0o644)
	out := filepath.Join(dir, "doc.pdf")
	if err := os.Symlink(doc, out); err != nil {
		t.Fatal(err)
	}
	check(t, out, dir, true)

	// A link to a plain file next to it opens that file.
	in := filepath.Join(dir, "paper-link.pdf")
	plain := write(t, filepath.Join(dir, "plain.pdf"), 0o644)
	if err := os.Symlink(plain, in); err != nil {
		t.Fatal(err)
	}
	check(t, in, plain, false)
}

func TestTargetFolder(t *testing.T) {
	dir := resolve(t, t.TempDir())
	sub := filepath.Join(dir, "album")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	check(t, sub, sub, true)
}

func TestTargetMissing(t *testing.T) {
	if _, _, err := Target(filepath.Join(t.TempDir(), "gone.pdf")); err == nil {
		t.Fatal("no error for a missing file")
	}
}

func TestTargetMoreRunnableExtensions(t *testing.T) {
	dir := resolve(t, t.TempDir())
	for _, name := range []string{"site.url", "app.jnlp", "app.flatpak", "repo.flatpakrepo", "pkg.deb", "pkg.rpm", "app.snap", "tool.pyz"} {
		check(t, write(t, filepath.Join(dir, name), 0o644), dir, true)
	}
}

// A program with a harmless name and no execute bit still opens its folder.
func TestTargetProgramContentOpensFolder(t *testing.T) {
	dir := resolve(t, t.TempDir())
	for name, head := range map[string]string{
		"script.txt": "#!/bin/sh\necho hi\n",
		"elf.pdf":    "\x7fELF\x02\x01\x01",
		"pe.jpg":     "MZ\x90\x00",
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(head), 0o644); err != nil {
			t.Fatal(err)
		}
		check(t, p, dir, true)
	}
	short := filepath.Join(dir, "one.txt")
	if err := os.WriteFile(short, []byte("#"), 0o644); err != nil {
		t.Fatal(err)
	}
	check(t, short, short, false)
}

func TestResolvePrefersGio(t *testing.T) {
	have := func(tools ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			if slices.Contains(tools, name) {
				return "/usr/bin/" + name, nil
			}
			return "", os.ErrNotExist
		}
	}
	for _, tc := range []struct {
		tmpl  string
		tools []string
		want  string
	}{
		{"xdg-open", []string{"gio", "xdg-open"}, "gio open"},
		{"xdg-open", []string{"xdg-open"}, "xdg-open"},
		{"thunar", []string{"gio"}, "thunar"},
		{"xdg-open --x", []string{"gio"}, "xdg-open --x"},
	} {
		if got := Resolve(tc.tmpl, have(tc.tools...)); got != tc.want {
			t.Errorf("Resolve(%q) with %v = %q, want %q", tc.tmpl, tc.tools, got, tc.want)
		}
	}
}

func TestCommandNoShell(t *testing.T) {
	c, err := Command("xdg-open", "/dl/a; rm -rf ~")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"xdg-open", "/dl/a; rm -rf ~"}; !slices.Equal(c.Args, want) {
		t.Fatalf("args %q, want %q", c.Args, want)
	}
	c, err = Command("  gio   open ", "/dl/$(x).pdf")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"gio", "open", "/dl/$(x).pdf"}; !slices.Equal(c.Args, want) {
		t.Fatalf("args %q, want %q", c.Args, want)
	}
}

func TestCommandEmptyTemplate(t *testing.T) {
	if _, err := Command("   ", "/dl/a.pdf"); err == nil {
		t.Fatal("no error for an empty command")
	}
}
