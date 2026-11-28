package cli

import "testing"

func TestUpdatedToOnlyOnUpgrade(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ version, want string }{
		{"0.1.0", ""},      // the first run ever
		{"0.1.0", ""},      // the same version again
		{"0.2.0", "0.2.0"}, // an update
		{"0.2.0", ""},      // shown once
		{"0.1.0", ""},      // a rollback or downgrade is not an update
		{"dev", ""},
	} {
		if got := updatedTo(dir, tc.version); got != tc.want {
			t.Errorf("run of %s: updatedTo = %q, want %q", tc.version, got, tc.want)
		}
	}
}
