package main

import (
	"strings"
	"testing"
)

const cl = `# Changelog

## [0.2.2] - 2026-12-03

### Fixed

- A fix.
  Wrapped on two lines.

## [0.2.1] - 2026-12-02

- Old.

## [0.1.0] - 2026-01-01

- First.
`

var commits = []string{
	"aaa1111 feat(tui): a feature",
	"bbb2222 fix: a fix",
	"ccc3333 chore: tidy",
	"ddd4444 test: more",
	"eee5555 ci: workflow",
	"fff6666 docs(changelog): words",
}

func TestNotes(t *testing.T) {
	tests := []struct {
		name, tag string
		commits   []string
		want      []string
		not       []string
		err       string
	}{
		{"found", "v0.2.2", commits,
			[]string{"### Fixed\n\n- A fix. Wrapped on two lines.\n", "<details><summary>All commits</summary>\n\n### Features\n\n- aaa1111 feat(tui): a feature\n",
				"### Fixes\n\n- bbb2222 fix: a fix\n", "### Documentation\n\n- fff6666 docs(changelog): words\n", "\n</details>\n"},
			[]string{"Old.", "## [", "chore", "test:", "ci:"}, ""},
		{"missing", "v9.9.9", commits, nil, nil, `no section "## [9.9.9]"`},
		{"last section", "v0.1.0", nil, []string{"- First.\n"}, []string{"<details>", "Old."}, ""},
		{"only excluded", "v0.2.1", commits[2:5], []string{"- Old.\n"}, []string{"<details>"}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := notes(cl, tc.tag, tc.commits)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("err = %v, want %q", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q in:\n%s", w, got)
				}
			}
			for _, n := range tc.not {
				if strings.Contains(got, n) {
					t.Errorf("unexpected %q in:\n%s", n, got)
				}
			}
		})
	}
}

func TestUnwrap(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"wrapped bullet", "- one two\n  three four\n  five", "- one two three four five"},
		{"wrapped nested bullet", "- a\n  - b c\n    d e", "- a\n  - b c d e"},
		{"two bullets", "- a\n- b", "- a\n- b"},
		{"heading then blank", "### Fixed\n\n- x\n  y", "### Fixed\n\n- x y"},
		{"heading then text", "### Fixed\ntext", "### Fixed\ntext"},
		{"fence untouched", "```\na\nb\n```", "```\na\nb\n```"},
		{"numbered", "1. a\n2. b\n   c", "1. a\n2. b c"},
	}
	for _, tc := range tests {
		if got := unwrap(tc.in); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
