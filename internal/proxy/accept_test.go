package proxy

import (
	"context"
	"net"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/ratestore"
)

// shortOnce is a real listener whose first accepts fail for want of a
// descriptor, as accept4 reports it.
type shortOnce struct {
	net.Listener
	left atomic.Int32
}

func (l *shortOnce) Accept() (net.Conn, error) {
	if l.left.Add(-1) >= 0 {
		return nil, &net.OpError{Op: "accept", Net: "tcp", Err: os.NewSyscallError("accept4", syscall.EMFILE)}
	}
	return l.Listener.Accept()
}

// Running out of descriptors for a moment used to end the proxy, and with
// it the website behind it, for good.
func TestServer_KeepsServingAfterRunningOutOfDescriptors(t *testing.T) {
	backend, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	go startEchoBackend(t, backend, 4)

	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := &shortOnce{Listener: inner}
	ln.left.Store(3)
	store := ratestore.NewMemoryRateStore(time.Minute, time.Minute, time.Hour)
	defer store.Close()
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	srv := &Server{BackendAddr: backend.Addr().String(), Store: store, HandshakeTimeout: 100 * time.Millisecond}
	go func() { served <- srv.Serve(ctx, ln) }()

	conn, err := net.Dial("tcp", inner.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := conn.Read(buf); err != nil {
		select {
		case err := <-served:
			t.Fatalf("the proxy ended instead of waiting: %v", err)
		default:
			t.Fatalf("no answer through the proxy: %v", err)
		}
	}
	conn.Close()
	cancel()
	if err := <-served; err != nil {
		t.Errorf("Serve = %v after a shutdown, want nil", err)
	}
}
