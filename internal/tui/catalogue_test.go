package tui

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// The catalogue is every strings*.go file here and in form. Text the
// user reads lives there, so a translation can replace it in one place.
//
// Known limit: the daemon's Label words ("link expired") reach the
// interface as English from the daemon. A translation will need stable
// label keys on the wire.

// catalogueAllowed are literals with a letter that may sit outside the
// catalogue, each with the reason it is not text to translate.
var catalogueAllowed = map[string]string{
	titlePush:         "terminal escape that saves the window title",
	titlePop:          "terminal escape that restores the window title",
	"[x] ":            "checkbox glyph, not a word",
	"-selection":      "xclip flag",
	".torrent":        "torrent file suffix",
	"4:info":          "bencoded key every torrent file holds",
	"http-":           "prefix of the daemon's error kind for an HTTP status",
	"file://":         "scheme of a link to a local file",
	"crash-":          "crash file name",
	".log":            "crash file name",
	"## [v":           "CHANGELOG heading the What's new screen looks for",
	"## [Unreleased]": "CHANGELOG heading the What's new screen looks for",
	"lazyaria %s on %s/%s, TERM=%s\n\npanic: %v\n\n%s": "crash file body; bug reports stay in English",
}

// catalogueTokens are kinds of literal that hold no words, each with its
// reason. Known limit: a stray one-word lowercase label passes as a name.
var catalogueTokens = []struct {
	ok     func(string) bool
	reason string
}{
	{keyNameOK, "a key name, as Bubble Tea names a key press"},
	{regexp.MustCompile(`^[a-z][a-z0-9]*([._-][a-z0-9]+)*:?$`).MatchString,
		"a lowercase name: an action, setting key, hit-layer ID or prefix, JSON field, command or option value"},
	{regexp.MustCompile(`^[A-Z][A-Z0-9_]+$`).MatchString, "an environment variable name"},
	{regexp.MustCompile(`^\{[a-z]+\}$`).MatchString, "a ui.title_format placeholder"},
}

// fmtVerb matches a fmt verb such as %d or %[2]s, which holds no words.
var fmtVerb = regexp.MustCompile(`%[-+# 0-9.*\[\]]*[a-zA-Z%]`)

// userText reports whether literal v may be words a user reads.
func userText(v string) bool {
	if _, ok := catalogueAllowed[v]; ok || !strings.ContainsFunc(fmtVerb.ReplaceAllString(v, ""), unicode.IsLetter) {
		return false
	}
	for _, t := range catalogueTokens {
		if t.ok(v) {
			return false
		}
	}
	return true
}

func isCatalogue(name string) bool {
	base := filepath.Base(name)
	return strings.HasPrefix(base, "strings") && strings.HasSuffix(base, ".go")
}

// strayLiterals parses src and returns "file:line: literal" for every
// string literal that may be words a user reads.
func strayLiterals(name string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var out []string
	tags := map[*ast.BasicLit]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ImportSpec:
			return false // import paths
		case *ast.Field:
			tags[n.Tag] = true
		case *ast.BasicLit:
			if n.Kind != token.STRING || tags[n] {
				return true
			}
			v, err := strconv.Unquote(n.Value)
			if err != nil {
				v = n.Value
			}
			if userText(v) {
				out = append(out, fmt.Sprintf("%s:%d: %s", filepath.Base(name), fset.Position(n.Pos()).Line, n.Value))
			}
		}
		return true
	})
	return out, nil
}

func TestNoUserTextOutsideCatalogue(t *testing.T) {
	var stray []string
	for _, dir := range []string{".", "form"} {
		names, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			if strings.HasSuffix(name, "_test.go") || isCatalogue(name) {
				continue
			}
			src, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			found, err := strayLiterals(name, src)
			if err != nil {
				t.Fatal(err)
			}
			stray = append(stray, found...)
		}
	}
	sort.Strings(stray)
	if len(stray) > 0 {
		t.Errorf("move these into a strings*.go file, or allow them with a reason:\n%s", strings.Join(stray, "\n"))
	}
}

func TestCatalogueCheckerCatches(t *testing.T) {
	src := `package tui

import "fmt"

type row struct {
	Name string ` + "`json:\"name\"`" + `
}

func emptyView() string { return fmt.Sprint("Nothing here yet", "%d", 3) }
`
	got, err := strayLiterals("view.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`view.go:9: "Nothing here yet"`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got %q, want %q", got, want)
	}
}
