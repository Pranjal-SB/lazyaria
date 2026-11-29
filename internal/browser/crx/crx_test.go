package crx

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"testing"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

func testZip(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	f, _ := w.Create("manifest.json")
	f.Write([]byte(`{"version":"1.2.3"}`))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func testKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestPackParseRoundTrip(t *testing.T) {
	key, z := testKey(t), testZip(t)
	c, err := Pack(z, key)
	if err != nil {
		t.Fatal(err)
	}
	id, got, err := Parse(c)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if id != browser.IDFromKey(der) || !bytes.Equal(got, z) {
		t.Errorf("id %s, zip equal %v", id, bytes.Equal(got, z))
	}
	if v, err := Manifest(c); err != nil || v != "1.2.3" {
		t.Errorf("Manifest = %q, %v", v, err)
	}
}

func TestParseRejectsTampered(t *testing.T) {
	c, err := Pack(testZip(t), testKey(t))
	if err != nil {
		t.Fatal(err)
	}
	c[len(c)-30] ^= 1
	if _, _, err := Parse(c); err == nil {
		t.Error("tampered CRX accepted")
	}
}

func TestParseRejectsNotCRX(t *testing.T) {
	if _, _, err := Parse(testZip(t)); err == nil {
		t.Error("plain zip accepted")
	}
}
