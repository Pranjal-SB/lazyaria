package ipc

import "testing"

// A value read off the wire goes back to config set in the form it takes.
func TestConfigEntryText(t *testing.T) {
	for _, tc := range []struct {
		v    any
		want string
	}{
		{"", ""},
		{"xdg-open", "xdg-open"},
		{true, "true"},
		{float64(5), "5"},
		{2.5, "2.5"},
		{float64(1 << 40), "1099511627776"},
		{[]any{"429", "network"}, "429,network"},
		{[]any{}, ""},
		{[]string{"Q", "ctrl+q"}, "Q,ctrl+q"},
		{nil, ""},
	} {
		if got := (ConfigEntry{Value: tc.v}).Text(); got != tc.want {
			t.Errorf("Text(%#v) = %q, want %q", tc.v, got, tc.want)
		}
	}
}
