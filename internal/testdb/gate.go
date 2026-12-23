//go:build integration

package testdb

import (
	"bytes"
	"io"
	"net"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
)

// Gate stands between a client and the real server, so a test can take
// the database away from one program without taking it from the others
// using it.
//
// Closed, it refuses connections and drops the ones it had, as a server
// that is down does. It starts closed.
type Gate struct {
	// Addr is what the client connects to; see DSN.
	Addr string

	t      *testing.T
	server string
	mu     sync.Mutex
	ln     net.Listener
	conns  []net.Conn
	cut    atomic.Int32
}

// The two places CutNextCommit can cut.
const (
	BeforeCommit = 1 + iota // the server never sees the COMMIT
	AfterCommit             // it carries it out and its answer is lost
)

// NewGate returns a closed gate on an address of its own.
func NewGate(t *testing.T) *Gate {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	g := &Gate{t: t, Addr: ln.Addr().String(), server: "127.0.0.1:5432"}
	ln.Close()
	t.Cleanup(g.Close)
	return g
}

// DSN is role's DSN through the gate. In clear, because a gate that
// cannot read a COMMIT cannot cut one.
func (g *Gate) DSN(role string) string {
	g.t.Helper()
	u, err := url.Parse(DSN(role))
	if err != nil {
		g.t.Fatal(err)
	}
	g.server, u.Host = u.Host, g.Addr
	q := u.Query()
	q.Set("sslmode", "disable")
	u.RawQuery = q.Encode()
	return u.String()
}

// CutNextCommit cuts the connection of the next COMMIT that passes, once,
// at one of the two places the client cannot tell apart.
func (g *Gate) CutNextCommit(where int32) { g.cut.Store(where) }

// Open lets connections through.
func (g *Gate) Open() {
	g.t.Helper()
	ln, err := net.Listen("tcp", g.Addr)
	if err != nil {
		g.t.Fatal(err)
	}
	g.mu.Lock()
	g.ln = ln
	g.mu.Unlock()
	// no-recover: a test's own helper; a panic here ends the test, as it should.
	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", g.server)
			if err != nil {
				client.Close()
				continue
			}
			g.mu.Lock()
			g.conns = append(g.conns, client, server)
			g.mu.Unlock()
			g.pipe(client, server)
		}
	}()
}

func (g *Gate) pipe(client, server net.Conn) {
	var answerLost atomic.Bool
	// no-recover: a test's own helper; a panic here ends the test, as it should.
	go func() {
		defer client.Close()
		buf := make([]byte, 64<<10)
		for {
			n, err := server.Read(buf)
			if answerLost.Load() {
				return
			}
			if n > 0 {
				client.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	// no-recover: a test's own helper; a panic here ends the test, as it should.
	go func() {
		defer server.Close()
		buf := make([]byte, 64<<10)
		for {
			n, err := client.Read(buf)
			if where := g.cut.Load(); where != 0 && bytes.Contains(buf[:n], []byte("commit\x00")) {
				g.cut.Store(0)
				if where == BeforeCommit {
					client.Close()
					return
				}
				answerLost.Store(true)
				server.Write(buf[:n])
				// Until the server has answered: closing at once could
				// reach it before the COMMIT does.
				io.Copy(io.Discard, client)
				return
			}
			if n > 0 {
				server.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
}

// Close takes the server away.
func (g *Gate) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ln != nil {
		g.ln.Close()
		g.ln = nil
	}
	for _, c := range g.conns {
		c.Close()
	}
	g.conns = nil
}
