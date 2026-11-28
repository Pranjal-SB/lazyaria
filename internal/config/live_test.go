package config

import "testing"

func TestWithLive(t *testing.T) {
	cur, next := defaults(), defaults()
	next.Limits.GlobalDown = "1M"
	next.Engine.Aria2cPath = "/opt/aria2c"
	next.Keys["quit"] = []string{"Q"}
	got := WithLive(cur, next)
	if got.Limits.GlobalDown != "1M" || got.Keys["quit"][0] != "Q" {
		t.Errorf("live keys not taken: down=%q quit=%v", got.Limits.GlobalDown, got.Keys["quit"])
	}
	if got.Engine.Aria2cPath != "aria2c" {
		t.Errorf("restart-only key changed: aria2c_path=%q", got.Engine.Aria2cPath)
	}
	if cur.Limits.GlobalDown != "0" || cur.Keys["quit"] != nil {
		t.Error("WithLive changed its input")
	}
}
