package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The collector as a process, because what these tests ask about - does it
// serve, does it exit, with what code and which last words - is decided in
// main, where no other test can look.

// binary is the collector, built once for the package's tests.
var binary = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "ca-collector-test")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "collector")
	if out, err := exec.Command("go", "build", "-o", path, ".").CombinedOutput(); err != nil {
		return "", fmt.Errorf("%w\n%s", err, out)
	}
	return path, nil
})

func TestMain(m *testing.M) {
	code := m.Run()
	if path, err := binary(); err == nil {
		os.RemoveAll(filepath.Dir(path))
	}
	os.Exit(code)
}

// process is a running collector and everything it has said.
type process struct {
	t    *testing.T
	cmd  *exec.Cmd
	out  *lockedBuffer
	done chan struct{}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// startCollector runs the collector on listen, in front of backend, with
// more appended to its configuration.
func startCollector(t *testing.T, listen, backend, dsn, more string) *process {
	t.Helper()
	path, err := binary()
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(t.TempDir(), "collector.toml")
	if err := os.WriteFile(config, []byte(fmt.Sprintf(`site_id = "process-test"
[network]
listen_addr = %q
backend_addr = %q
[storage]
timescale_dsn = %q
flush_interval_seconds = 1
[settings]
interval_seconds = 1
[logging]
dir = %q
also_stderr = true
%s`, listen, backend, dsn, t.TempDir(), more)), 0o600); err != nil {
		t.Fatal(err)
	}
	p := &process{t: t, cmd: exec.Command(path, "-config", config), out: &lockedBuffer{}, done: make(chan struct{})}
	p.cmd.Stdout, p.cmd.Stderr = p.out, p.out
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { p.cmd.Wait(); close(p.done) }()
	t.Cleanup(func() { p.cmd.Process.Kill(); <-p.done })
	return p
}

// exit waits for the process to end and returns its code.
func (p *process) exit(within time.Duration) int {
	p.t.Helper()
	select {
	case <-p.done:
		return p.cmd.ProcessState.ExitCode()
	case <-time.After(within):
		p.t.Fatalf("still running after %s:\n%s", within, p.out)
		return 0
	}
}

// site is a customer's website, and its address.
func site(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "the site")
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://")
}

// freeAddr is an address nothing listens on.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

// visit fetches the site through the collector, waiting for it to listen.
func visit(t *testing.T, addr string, within time.Duration) error {
	t.Helper()
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	var last error
	for deadline := time.Now().Add(within); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		resp, err := client.Get("http://" + addr + "/")
		if err != nil {
			last = err
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(body) != "the site" {
			return fmt.Errorf("answered %d %q", resp.StatusCode, body)
		}
		return nil
	}
	return last
}

// The site is served while the database is away, and the log says that
// nothing is recorded. Two ways of being away: nobody listens, and a host
// that takes the connection and never answers.
func TestTheSiteIsServedWhileTheDatabaseIsAway(t *testing.T) {
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()

	for name, database := range map[string]string{
		"refuses connections": freeAddr(t),
		"never answers":       silent.Addr().String(),
	} {
		t.Run(name, func(t *testing.T) {
			listen := freeAddr(t)
			p := startCollector(t, listen, site(t), "postgres://collector:x@"+database+"/analytics", "")
			// Soon, and not when the database host has been given up on.
			if err := visit(t, listen, settingsFirstRead+2*time.Second); err != nil {
				t.Fatalf("the site is not served: %v\n%s", err, p.out)
			}
			for deadline := time.Now().Add(20 * time.Second); !strings.Contains(p.out.String(), "NOTHING IS BEING RECORDED"); {
				if time.Now().After(deadline) {
					t.Fatalf("nothing in the log says that nothing is recorded:\n%s", p.out)
				}
				time.Sleep(50 * time.Millisecond)
			}
			p.cmd.Process.Signal(syscall.SIGTERM)
			if code := p.exit(20 * time.Second); code != 0 {
				t.Errorf("exit code %d after SIGTERM, want 0:\n%s", code, p.out)
			}
		})
	}
}

// An address the collector cannot have ends it, whether or not there is a
// database: there is no site to protect by staying.
func TestATakenAddressEndsTheCollector(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	p := startCollector(t, taken.Addr().String(), site(t), "postgres://collector:x@"+freeAddr(t)+"/analytics", "")
	if code := p.exit(10 * time.Second); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if !strings.Contains(p.out.String(), "address already in use") {
		t.Errorf("the log does not say why:\n%s", p.out)
	}
}

// A connection string nobody could use is a mistake in the file, and ends
// the collector the way every other mistake in it does.
func TestAnUnreadableConnectionStringEndsTheCollector(t *testing.T) {
	p := startCollector(t, freeAddr(t), site(t), "postgres://collector:x@127.0.0.1:port/analytics", "")
	if code := p.exit(10 * time.Second); code != 1 {
		t.Errorf("exit code %d, want 1:\n%s", code, p.out)
	}
}
