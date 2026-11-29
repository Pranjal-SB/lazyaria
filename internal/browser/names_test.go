package browser

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/browser/crx"
)

// The public half of the key in a throwaway test extension.
const spikeKey = "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAlFvJOH5QdKCcwMVap7ZaRkWceDohSGvuhGSSiMkvP74F3/isq6LyCZzAJKxImW0qJHumSKAG2HWS3310i+n06iqnICzI5Cv35r3aqnzyPd3l6eeGmeejBfNI66XfZuqIT6ONtdnyzGpRIJy3oavW4ULvZzjHs7HlmH457E1PC2mjM54PFzv731NtD37nk62c5nUwjmwaihXf+YqiGSjhFW8aoLDuD/vmIb9/IFtjWkZDGQw/GsBGs88px8GaDqmIN4LEGypYALGUIUC35STXw2p0C1/8tESHZWnw3zHM59HcFvSSX6Vymt/4RptzS0Bjptdi8+3AqVGx2zQXYRPMDwIDAQAB"

func TestIDFromKeyKnownVector(t *testing.T) {
	got := idOf(t, spikeKey)
	if got != "oaidmebjmibddhenbbpoclejfhgaloop" {
		t.Errorf("id = %s", got)
	}
}

func TestChromiumIDShape(t *testing.T) {
	id := ChromiumID()
	if len(id) != 32 || strings.Trim(id, "abcdefghijklmnop") != "" {
		t.Errorf("bad id %q", id)
	}
}

func idOf(t *testing.T, b64 string) string {
	t.Helper()
	der, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	return crx.IDFromKey(der)
}
