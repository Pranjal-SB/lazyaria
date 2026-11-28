package config

import (
	"strings"
	"testing"
)

// A binding must name an action the terminal interface has, from config
// set and from the file alike.
func TestConfigRejectsUnknownAction(t *testing.T) {
	s := defaults()
	if err := Set(s, "keys.quit", "Q,ctrl+q"); err != nil || len(s.Keys["quit"]) != 2 {
		t.Fatalf("keys.quit: %v %q", err, s.Keys["quit"])
	}
	for _, key := range []string{"keys.foo", "keys.preset"} {
		if err := Set(s, key, "x"); err == nil || !strings.Contains(err.Error(), "unknown setting") {
			t.Errorf("%s: %v, want unknown setting", key, err)
		}
	}
	s, _, w, err := Load(writeCfg(t, "[keys]\nfoo = [\"x\"]\nquit = [\"Q\"]\n"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Keys["foo"]; ok || s.Keys["quit"][0] != "Q" {
		t.Errorf("keys %v", s.Keys)
	}
	if len(w) != 1 || w[0].Key != "keys.foo" || w[0].Msg != "unknown setting" {
		t.Errorf("warnings %+v", w)
	}
}
