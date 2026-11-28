package tui

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Key names as Bubble Tea's KeyPressMsg.String gives them: the key's text
// when it has some (so shift+q arrives as "Q"), else the modifiers in
// this order, then the key's name or its unshifted character.
var (
	keyMods  = []string{"ctrl", "alt", "shift", "meta", "hyper", "super"}
	keyNames = func() []string {
		ns := []string{"enter", "tab", "backspace", "esc", "space", "up", "down", "left", "right",
			"begin", "find", "insert", "delete", "select", "pgup", "pgdown", "home", "end",
			"equal", "mul", "plus", "comma", "minus", "period", "div", "sep",
			"capslock", "scrolllock", "numlock", "printscreen", "pause", "menu",
			"mediaplay", "mediapause", "mediaplaypause", "mediareverse", "mediastop", "mediafastforward",
			"mediarewind", "medianext", "mediaprev", "mediarecord", "lowervol", "raisevol", "mute",
			"leftshift", "leftalt", "leftctrl", "leftsuper", "lefthyper", "leftmeta",
			"rightshift", "rightalt", "rightctrl", "rightsuper", "righthyper", "rightmeta",
			"isolevel3shift", "isolevel5shift"}
		for i := 1; i <= 63; i++ {
			ns = append(ns, "f"+strconv.Itoa(i))
		}
		return ns
	}()
)

// keyNameOK reports whether a key press can ever be named k.
func keyNameOK(k string) bool {
	if k == "" {
		return false
	}
	if utf8.RuneCountInString(k) == 1 {
		r, _ := utf8.DecodeRuneInString(k)
		return unicode.IsPrint(r) && !unicode.IsSpace(r)
	}
	base, mods := k, []string(nil)
	if i := strings.LastIndex(k[:len(k)-1], "+"); i >= 0 { // "ctrl++" is ctrl and plus
		base, mods = k[i+1:], strings.Split(k[:i], "+")
	}
	last := -1
	for _, m := range mods {
		i := slices.Index(keyMods, m)
		if i <= last { // unknown, repeated or out of order
			return false
		}
		last = i
	}
	if slices.Contains(keyNames, base) {
		return true
	}
	r, n := utf8.DecodeRuneInString(base)
	switch {
	case n != len(base) || !unicode.IsPrint(r) || unicode.IsSpace(r):
		return false
	case slices.Equal(mods, []string{"shift"}):
		return false // the text, such as "Q", names it instead
	}
	return len(mods) > 0 && !unicode.IsUpper(r) // with ctrl or alt the unshifted character is used
}
