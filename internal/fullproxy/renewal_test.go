package fullproxy

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/ratestore"
)

// served is the fingerprint of the certificate a new visitor is shown.
func served(t *testing.T, addr string) [32]byte {
	t.Helper()
	conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatalf("no handshake: %v", err)
	}
	defer conn.Close()
	return sha256.Sum256(conn.ConnectionState().PeerCertificates[0].Raw)
}

func fingerprintOf(t *testing.T, certFile, keyFile string) [32]byte {
	t.Helper()
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(pair.Certificate[0])
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// startRenewing serves the two files, looking at them on every handshake.
func startRenewing(t *testing.T, certFile, keyFile string, log io.Writer) (addr string, store *ratestore.MemoryRateStore) {
	t.Helper()
	store = ratestore.NewMemoryRateStore(time.Minute, time.Minute, time.Hour)
	t.Cleanup(store.Close)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{BackendAddr: startBackend(t).Listener.Addr().String(), CertFile: certFile, KeyFile: keyFile,
		Store: store, Logger: slog.New(slog.NewTextHandler(log, nil)), certCheckEvery: time.Nanosecond}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()
	t.Cleanup(func() { cancel(); <-done })
	return ln.Addr().String(), store
}

// Certificates last ninety days and collectors run longer. The renewed
// pair is served to the next visitor without a restart; a pair that is
// half written, broken or gone leaves the one that works in place and
// says so once, not once for every visitor.
func TestARenewedCertificateIsServedWithoutARestart(t *testing.T) {
	certFile, keyFile := writeCertKeyFiles(t)
	newCert, newKey := writeCertKeyFiles(t)
	before, after := fingerprintOf(t, certFile, keyFile), fingerprintOf(t, newCert, newKey)
	log := &syncBuffer{}
	addr, store := startRenewing(t, certFile, keyFile, log)

	complaints := 0
	stays := func(what string, want [32]byte) {
		t.Helper()
		complaints++
		for range 10 {
			if served(t, addr) != want {
				t.Fatalf("%s: the certificate that worked is not served any more", what)
			}
		}
		if n := strings.Count(log.String(), "level=ERROR"); n != complaints {
			t.Errorf("%s: %d ERROR lines so far, want %d\n%s", what, n, complaints, log)
		}
	}

	if served(t, addr) != before {
		t.Fatal("the certificate in the file is not the one served")
	}
	copyFile(t, newCert, certFile)
	stays("the new certificate with the old key", before)
	copyFile(t, newKey, keyFile)
	if served(t, addr) != after {
		t.Fatal("the renewed certificate is not served")
	}
	if err := os.WriteFile(certFile, []byte("-----BEGIN CERTIFICATE-----\nMII"), 0o600); err != nil {
		t.Fatal(err)
	}
	stays("a certificate cut short", after)
	if err := os.Remove(certFile); err != nil {
		t.Fatal(err)
	}
	stays("no certificate at all", after)
	copyFile(t, newCert, certFile)

	// The fingerprint is taken from the same handshake hook.
	client := newInsecureClient()
	resp, err := client.Get("https://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	rows := store.Snapshot(time.Time{}, time.Now().Add(time.Second))
	if len(rows) != 1 || !strings.HasPrefix(rows[0].JA4, "t13") {
		t.Error("no JA4 was recorded for a request after the renewal")
	}
}

// certbot leaves the path a symlink and points it at another file. The
// new one may be as old and as long as the last.
func TestACertificateReplacedByASymlinkIsNoticed(t *testing.T) {
	oldCert, oldKey := writeCertKeyFiles(t)
	newCert, newKey := writeCertKeyFiles(t)
	pad := func(a, b string) {
		var size int64
		for _, f := range []string{a, b} {
			st, err := os.Stat(f)
			if err != nil {
				t.Fatal(err)
			}
			size = max(size, st.Size())
		}
		same := time.Now().Add(-time.Hour)
		for _, f := range []string{a, b} {
			b, _ := os.ReadFile(f)
			b = append(b, strings.Repeat("\n", int(size)-len(b))...)
			if err := os.WriteFile(f, b, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(f, same, same); err != nil {
				t.Fatal(err)
			}
		}
	}
	pad(oldCert, newCert)
	pad(oldKey, newKey)

	live := t.TempDir()
	certFile, keyFile := filepath.Join(live, "fullchain.pem"), filepath.Join(live, "privkey.pem")
	point := func(link, to string) {
		_ = os.Remove(link)
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
	}
	point(certFile, oldCert)
	point(keyFile, oldKey)
	addr, _ := startRenewing(t, certFile, keyFile, io.Discard)
	if served(t, addr) != fingerprintOf(t, oldCert, oldKey) {
		t.Fatal("the certificate behind the link is not the one served")
	}
	point(certFile, newCert)
	point(keyFile, newKey)
	if served(t, addr) != fingerprintOf(t, newCert, newKey) {
		t.Error("the link points at the renewed certificate and the old one is served")
	}
}
