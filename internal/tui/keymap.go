package tui

import (
	"fmt"
	"slices"

	"github.com/Pranjal-SB/lazyaria/internal/config"
)

// fixedKeys can never be bound: ctrl+c always quits and esc always
// closes, so no binding can leave the user without a way out.
var fixedKeys = []string{"ctrl+c", "esc"}

// keymap is the key table with the [keys] bindings applied. A binding
// replaces its action's keys and takes each of them from the action that
// had it by default, as the key reference says. When two bindings claim
// one key, the action earlier in config.KeyActions keeps it; that clash
// and a fixed key in a binding are the problems.
func keymap(s *config.Settings) (table []keyDef, problems []string) {
	table = make([]keyDef, len(keyTable))
	for i, d := range keyTable {
		table[i] = keyDef{d.action, slices.Clone(d.keys), d.help}
	}
	owner := map[string]string{} // a bound key and the action that won it
	for _, a := range config.KeyActions {
		ks, ok := s.Keys[a]
		if !ok {
			continue
		}
		var keep []string
		for _, k := range ks {
			switch {
			case slices.Contains(fixedKeys, k):
				problems = append(problems, fmt.Sprintf(fmtKeyFixed, k, a))
			case !keyNameOK(k):
				problems = append(problems, fmt.Sprintf(fmtKeyName, k, a))
			case owner[k] != "" && owner[k] != a:
				problems = append(problems, fmt.Sprintf(fmtKeyTwice, k, owner[k], a, owner[k]))
			case owner[k] == "":
				owner[k] = a
				keep = append(keep, k)
			}
		}
		if i := slices.IndexFunc(table, func(d keyDef) bool { return d.action == a }); i >= 0 {
			table[i].keys = keep
		}
	}
	for i, d := range table {
		if _, bound := s.Keys[d.action]; bound {
			continue
		}
		table[i].keys = slices.DeleteFunc(d.keys, func(k string) bool { return owner[k] != "" })
	}
	for i, d := range table {
		if len(d.keys) == 0 && len(keyTable[i].keys) > 0 {
			problems = append(problems, fmt.Sprintf(fmtKeyNone, d.action))
		}
	}
	return table, problems
}

// KeymapProblems says what is wrong with the [keys] bindings, for doctor.
func KeymapProblems(s *config.Settings) []string {
	_, p := keymap(s)
	return p
}

// keyTable is the one in use: the rebound one, once New has built it.
func (m Model) keyTable() []keyDef {
	if m.keys == nil {
		return keyTable
	}
	return m.keys
}

// actionFor is the action bound to key, or "".
func (m Model) actionFor(key string) string {
	for _, d := range m.keyTable() {
		if slices.Contains(d.keys, key) {
			return d.action
		}
	}
	return ""
}

// keyFor is the first key bound to action, as the footer shows it; ""
// when a binding left the action without one.
func (m Model) keyFor(action string) string {
	for _, d := range m.keyTable() {
		if d.action == action && len(d.keys) > 0 {
			return d.keys[0]
		}
	}
	return ""
}
