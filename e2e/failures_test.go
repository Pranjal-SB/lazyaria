//go:build e2e && linux

package e2e

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/store"
	"github.com/Pranjal-SB/lazyaria/internal/testutil"
)

// fastRetry keeps aria2's own retries and lazyaria's backoff short.
const fastRetry = "[retry]\nmax_tries = 2\nretry_wait = \"1s\"\nbackoff_base = \"1s\"\n"

// TestFailurePaths: every failure a download can meet ends in the
// documented state, and the recoverable ones recover.
func TestFailurePaths(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		mode testutil.Mode
		kind string
	}{
		{testutil.Mode404, "not-found"},
		{testutil.Mode410, "link-expired"},
		{testutil.Mode503, "server-busy"},
	} {
		t.Run(string(c.mode), func(t *testing.T) {
			t.Parallel()
			srv := testutil.NewFaultServer(t, map[string][]byte{"f.bin": payload(64<<10, 0x41)})
			e := newEnv(t, fastRetry)
			j := e.failed(srv.URL("f.bin", c.mode))
			code := -1
			if j.ErrorCode != nil {
				code = *j.ErrorCode
			}
			t.Logf("error %s, aria2 code %d: %s", deref(j.ErrorKind), code, deref(j.ErrorMsg))
			if got := deref(j.ErrorKind); got != c.kind {
				t.Errorf("error kind %q, want %q (message %q)", got, c.kind, deref(j.ErrorMsg))
			}
		})
	}
	t.Run("403-refresh", testExpiredRefresh)
	t.Run("429-retry", testRateLimited)
	t.Run("exists-rename", testExistsRename)
	t.Run("disk-full", testDiskFull)
	t.Run("crash-loop", testCrashLoop)
}

// failed adds link and waits for the job to fail.
func (e *env) failed(link string) *store.Job {
	e.t.Helper()
	ids := e.add(link)
	if len(ids) != 1 {
		e.t.Fatalf("add returned %v", ids)
	}
	j := e.waitState(ids[0], time.Minute, store.Error, store.Done)
	if j.State != store.Error {
		e.t.Fatalf("job ended %s, want error", j.State)
	}
	return j
}

// checkFile asserts the job's file holds want.
func checkFile(t *testing.T, j *store.Job, want []byte) {
	t.Helper()
	path := filepath.Join(j.Dir, j.Name)
	if got := testutil.SHA256File(t, path); got != sha(want) {
		t.Errorf("%s: sha256 %s, want %s", path, got, sha(want))
	}
}

func testExpiredRefresh(t *testing.T) {
	t.Parallel()
	data := payload(512<<10, 0x42)
	srv := testutil.NewFaultServer(t, map[string][]byte{"exp.bin": data})
	e := newEnv(t, fastRetry)
	j := e.failed(srv.URL("exp.bin", testutil.Mode403))
	if got := deref(j.ErrorKind); got != "link-expired" {
		t.Fatalf("error kind %q, want link-expired", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := e.dial().Refresh(ctx, j.ID, srv.URL("exp.bin", testutil.ModeOK)); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	j = e.waitState(j.ID, 30*time.Second, store.Done, store.Error)
	if j.State != store.Done {
		t.Fatalf("after refresh the job is %s (%s)", j.State, deref(j.ErrorMsg))
	}
	checkFile(t, j, data)
}

func testRateLimited(t *testing.T) {
	t.Parallel()
	data := payload(256<<10, 0x43)
	srv := testutil.NewFaultServer(t, map[string][]byte{"rl.bin": data})
	e := newEnv(t, fastRetry)
	ids := e.add(srv.URL("rl.bin", testutil.Mode429))
	if len(ids) != 1 {
		t.Fatalf("add returned %v", ids)
	}
	e.waitState(ids[0], 30*time.Second, store.RetryWait)
	srv.SetMode("rl.bin", testutil.ModeOK)
	j := e.waitState(ids[0], time.Minute, store.Done, store.Error)
	if j.State != store.Done {
		t.Fatalf("job ended %s (%s), want done after the server recovered", j.State, deref(j.ErrorMsg))
	}
	// retry_count is cleared on done, so count the requests instead.
	if n := srv.Hits("rl.bin"); n < 2 {
		t.Errorf("server saw %d requests, want the 429 and at least one retry", n)
	}
	checkFile(t, j, data)
}

// TestBrokenCertificateChain: a server that sends only its leaf, signed by
// an intermediate, cannot be verified against the root the client trusts.
func TestBrokenCertificateChain(t *testing.T) {
	t.Parallel()
	cert, rootPEM := brokenChain(t)
	caFile := filepath.Join(t.TempDir(), "root.pem")
	if err := os.WriteFile(caFile, rootPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload(128, 0x45))
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	e := newEnv(t, fastRetry+fmt.Sprintf("[network]\nca_certificate = %q\n", caFile))
	j := e.failed(srv.URL + "/chain.bin")
	code := -1
	if j.ErrorCode != nil {
		code = *j.ErrorCode
	}
	// The store keeps no HTTP status; a handshake failure never gets a reply.
	t.Logf("aria2 error code %d (HTTP status none): %s", code, deref(j.ErrorMsg))
	if got := deref(j.ErrorKind); got != "tls" {
		t.Errorf("error kind %q, want tls (message %q)", got, deref(j.ErrorMsg))
	}
	if msg := deref(j.ErrorMsg); !strings.Contains(msg, "SSL/TLS handshake failure") {
		t.Errorf("error message %q does not name the handshake failure", msg)
	}
}

// brokenChain returns a server certificate whose issuer is not sent, and
// the root the client should trust.
func brokenChain(t *testing.T) (tls.Certificate, []byte) {
	t.Helper()
	now := time.Now()
	newKey := func() *ecdsa.PrivateKey {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	rootKey, midKey, leafKey := newKey(), newKey(), newKey()
	root := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test root"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	rootDER, err := x509.CreateCertificate(rand.Reader, root, root, &rootKey.PublicKey, rootKey)
	if err != nil {
		t.Fatal(err)
	}
	mid := &x509.Certificate{
		SerialNumber:          big.NewInt(2),
		Subject:               pkix.Name{CommonName: "test intermediate"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
	}
	midDER, err := x509.CreateCertificate(rand.Reader, mid, root, &midKey.PublicKey, rootKey)
	if err != nil {
		t.Fatal(err)
	}
	midCert, err := x509.ParseCertificate(midDER)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(3),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, midCert, &leafKey.PublicKey, midKey)
	if err != nil {
		t.Fatal(err)
	}
	rootPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: rootDER})
	return tls.Certificate{Certificate: [][]byte{leafDER}, PrivateKey: leafKey}, rootPEM
}

// testExistsRename: by default a link whose file already exists is refused
// with exit 4; when allowed, aria2 renames the new file and the job follows.
func testExistsRename(t *testing.T) {
	t.Parallel()
	data := payload(128<<10, 0x44)
	srv := testutil.NewFaultServer(t, map[string][]byte{"ex.bin": data})
	e := newEnv(t, "")
	old := []byte("an unrelated file the user already had\n")
	orig := filepath.Join(e.dl, "ex.bin")
	if err := os.WriteFile(orig, old, 0o644); err != nil {
		t.Fatal(err)
	}
	link := srv.URL("ex.bin", testutil.ModeOK)
	if out, errOut, code := e.run("add", link); code != 4 {
		t.Fatalf("add over an existing file exited %d, want 4\n%s%s", code, out, errOut)
	}
	e.ok("config", "set", "reliability.duplicates", "allow")
	ids := e.add(link)
	if len(ids) != 1 {
		t.Fatalf("add returned %v", ids)
	}
	j := e.waitState(ids[0], 30*time.Second, store.Done, store.Error)
	if j.State != store.Done {
		t.Fatalf("job ended %s (%s)", j.State, deref(j.ErrorMsg))
	}
	if j.Name == "ex.bin" || j.Out == nil || *j.Out != j.Name {
		t.Errorf("job name %q out %q; want the renamed file tracked", j.Name, deref(j.Out))
	}
	checkFile(t, j, data)
	if b, _ := os.ReadFile(orig); !bytes.Equal(b, old) {
		t.Errorf("the existing file was changed (now %d bytes; requests sent Range %q)", len(b), srv.Ranges("ex.bin"))
	}
}
