// Command relnotes prints the GitHub release notes for a tag: the CHANGELOG
// section for it, then the commits since the previous tag, collapsed.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// groups mirror the old goreleaser changelog groups; other types (chore,
// test, ci, ...) are left out.
var groups = []struct {
	title string
	re    *regexp.Regexp
}{
	{"Features", regexp.MustCompile(`^feat(\(.+\))?!?:`)},
	{"Fixes", regexp.MustCompile(`^fix(\(.+\))?!?:`)},
	{"Documentation", regexp.MustCompile(`^docs(\(.+\))?!?:`)},
}

// section returns the body under "## [X.Y.Z] - date" for tag (with or
// without the leading v), up to the next "## " heading or the end.
func section(changelog, tag string) (string, error) {
	want := "## [" + strings.TrimPrefix(tag, "v") + "]"
	var body []string
	found := false
	for _, line := range strings.Split(changelog, "\n") {
		switch {
		case found && strings.HasPrefix(line, "## "):
			return unwrap(strings.TrimSpace(strings.Join(body, "\n"))), nil
		case found:
			body = append(body, line)
		case strings.HasPrefix(line, want):
			found = true
		}
	}
	if !found {
		return "", fmt.Errorf("CHANGELOG.md has no section %q; rename [Unreleased] before tagging", want)
	}
	return unwrap(strings.TrimSpace(strings.Join(body, "\n"))), nil
}

var numbered = regexp.MustCompile(`^\d+\. `)

// unwrap joins hard-wrapped continuation lines onto the line above, because
// GitHub release bodies turn a single newline into a line break.
func unwrap(text string) string {
	var out []string
	fenced := false
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") {
			fenced = !fenced
			out = append(out, line)
			continue
		}
		n := len(out)
		cont := !fenced && t != "" && n > 0 && strings.TrimSpace(out[n-1]) != "" &&
			!strings.HasPrefix(strings.TrimSpace(out[n-1]), "#") &&
			!strings.HasPrefix(strings.TrimSpace(out[n-1]), "```") &&
			!strings.HasPrefix(t, "- ") && !strings.HasPrefix(t, "* ") && !strings.HasPrefix(t, "#") &&
			!strings.HasPrefix(t, "<") && !strings.HasPrefix(t, "> ") && !numbered.MatchString(t)
		if cont {
			out[n-1] += " " + t
		} else {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// notes builds the release body. commits are "shortsha subject" lines.
func notes(changelog, tag string, commits []string) (string, error) {
	sec, err := section(changelog, tag)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(sec + "\n")
	var list strings.Builder
	for _, g := range groups {
		var lines []string
		for _, c := range commits {
			sha, subj, _ := strings.Cut(c, " ")
			if g.re.MatchString(subj) {
				lines = append(lines, "- "+sha+" "+subj)
			}
		}
		if len(lines) > 0 {
			list.WriteString("\n### " + g.title + "\n\n" + strings.Join(lines, "\n") + "\n")
		}
	}
	if list.Len() > 0 {
		b.WriteString("\n<details><summary>All commits</summary>\n" + list.String() + "\n</details>\n")
	}
	return b.String(), nil
}

func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	return strings.TrimSpace(string(out)), err
}

func run() error {
	tag := flag.String("tag", "", "release tag, for example v0.2.2")
	file := flag.String("changelog", "CHANGELOG.md", "changelog file")
	flag.Parse()
	if *tag == "" {
		return errors.New("-tag is required")
	}
	data, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	// A tag that does not exist yet (a dry run) ends the range at HEAD.
	end := "HEAD"
	if _, err := git("rev-parse", "-q", "--verify", "refs/tags/"+*tag); err == nil {
		end = *tag
	}
	rng := end
	startFrom := end
	if end != "HEAD" {
		startFrom = end + "^"
	}
	if prev, err := git("describe", "--tags", "--abbrev=0", "--match", "v*", startFrom); err == nil && prev != "" {
		rng = prev + ".." + end
	}
	log, err := git("log", "--no-merges", "--format=%h %s", rng)
	if err != nil {
		return fmt.Errorf("git log %s: %w", rng, err)
	}
	var commits []string
	if log != "" {
		commits = strings.Split(log, "\n")
	}
	out, err := notes(string(data), *tag, commits)
	if err != nil {
		return err
	}
	_, err = fmt.Print(out)
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "relnotes:", err)
		os.Exit(1)
	}
}
