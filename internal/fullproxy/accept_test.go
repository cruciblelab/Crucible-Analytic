package fullproxy

import (
	"context"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/ratestore"
)

// shortOnce is a real listener whose first accepts fail, as accept4
// reports it.
type shortOnce struct {
	net.Listener
	left atomic.Int32
	with syscall.Errno
}

func (l *shortOnce) Accept() (net.Conn, error) {
	if l.left.Add(-1) >= 0 {
		return nil, &net.OpError{Op: "accept", Net: "tcp", Err: os.NewSyscallError("accept4", l.with)}
	}
	return l.Listener.Accept()
}

// net/http waits out a missing descriptor by itself, writing a line per
// try, and gives up on missing socket memory. Neither may end this server
// or fill its log.
func TestServer_KeepsServingAfterAShortage(t *testing.T) {
	for _, errno := range []syscall.Errno{syscall.EMFILE, syscall.ENOBUFS} {
		t.Run(errno.Error(), func(t *testing.T) {
			backend := startBackend(t)
			certFile, keyFile := writeCertKeyFiles(t)
			inner, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			ln := &shortOnce{Listener: inner, with: errno}
			ln.left.Store(4)
			store := ratestore.NewMemoryRateStore(time.Minute, time.Minute, time.Hour)
			defer store.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			served := make(chan error, 1)
			srv := &Server{BackendAddr: strings.TrimPrefix(backend.URL, "http://"),
				CertFile: certFile, KeyFile: keyFile, Store: store}
			go func() { served <- srv.Serve(ctx, ln) }()

			client := newInsecureClient()
			client.Timeout = 5 * time.Second
			resp, err := client.Get("https://" + inner.Addr().String() + "/")
			if err != nil {
				select {
				case ended := <-served:
					t.Fatalf("the server ended instead of waiting: %v", ended)
				default:
					t.Fatal(err)
				}
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("status %d", resp.StatusCode)
			}
		})
	}
}
