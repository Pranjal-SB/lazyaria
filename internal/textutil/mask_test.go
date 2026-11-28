package textutil

import "testing"

func TestMaskSetting(t *testing.T) {
	for _, tc := range []struct {
		key  string
		v    any
		want any
	}{
		{"network.all_proxy", "http://user:secret@proxy:3128", "http://***@proxy:3128"},
		{"network.all_proxy", "user:secret@proxy:3128", "***@proxy:3128"},
		{"network.all_proxy", "http://proxy:3128", "http://proxy:3128"},
		{"engine.attach_url", "http://u:p@127.0.0.1:6800/jsonrpc", "http://***@127.0.0.1:6800/jsonrpc"},
		{"ui.open_command", "a:b@c", "a:b@c"},
		{"network.all_proxy", true, true},
	} {
		if got := MaskSetting(tc.key, tc.v); got != tc.want {
			t.Errorf("MaskSetting(%s, %v) = %v, want %v", tc.key, tc.v, got, tc.want)
		}
	}
}
