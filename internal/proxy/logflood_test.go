package proxy

import (
	"bytes"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/logging"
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

// A site that is down is one line per visitor's connection, and visitors
// decide how many connections there are.
func TestABackendThatIsDownDoesNotFillTheLog(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	backend := ln.Addr().String()
	ln.Close()

	out := &syncBuffer{}
	s := &Server{BackendAddr: backend, Logger: slog.New(slog.NewTextHandler(out, nil))}
	for range 200 {
		client, server := net.Pipe()
		s.pipeToBackend(t.Context(), &tracked{client: server}, server)
		client.Close()
		server.Close()
	}
	if n := strings.Count(out.String(), "dial backend failed"); n != logging.BoundedLines {
		t.Errorf("%d lines for 200 connections, want %d", n, logging.BoundedLines)
	}
}
