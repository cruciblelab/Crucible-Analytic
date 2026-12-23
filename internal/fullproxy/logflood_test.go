package fullproxy

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/logging"
	"github.com/cruciblelab/crucible-analytic/internal/ratestore"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Two lines net/http writes by itself, one for each connection that is
// not TLS and one for each request whose backend does not answer. Both
// are the visitor's to repeat; the first also went past this server's own
// logger, with the visitor's address in it.
func TestConnectionsAndRequestsThatFailDoNotFillTheLog(t *testing.T) {
	down, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	backend := down.Addr().String()
	down.Close()

	certFile, keyFile := writeCertKeyFiles(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	store := ratestore.NewMemoryRateStore(time.Minute, time.Minute, time.Hour)
	defer store.Close()
	out, elsewhere := &syncBuffer{}, &syncBuffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(elsewhere, nil)))
	defer slog.SetDefault(previous)

	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	srv := &Server{BackendAddr: backend, CertFile: certFile, KeyFile: keyFile, Store: store,
		Logger: slog.New(slog.NewTextHandler(out, nil))}
	go func() { served <- srv.Serve(ctx, ln) }()

	const each = 50
	for range each {
		conn, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		conn.Write([]byte("GET / HTTP/1.1\r\n\r\n"))
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		conn.Read(make([]byte, 64)) // the server's refusal, after its line
		conn.Close()
	}
	client := newInsecureClient()
	for range each {
		resp, err := client.Get("https://" + ln.Addr().String() + "/")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadGateway {
			t.Fatalf("status %d", resp.StatusCode)
		}
	}
	client.CloseIdleConnections()
	cancel()
	if err := <-served; err != nil {
		t.Error(err)
	}

	for _, line := range []string{"TLS handshake error", "http: proxy error"} {
		if n := strings.Count(out.String(), line); n != logging.BoundedLines {
			t.Errorf("%d lines saying %q for %d of them, want %d", n, line, each, logging.BoundedLines)
		}
	}
	if elsewhere.String() != "" {
		t.Errorf("written past this server's logger:\n%.300s", elsewhere)
	}
}
