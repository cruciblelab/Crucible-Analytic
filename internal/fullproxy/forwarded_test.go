package fullproxy

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/privacy"
	"github.com/cruciblelab/crucible-analytic/internal/ratestore"
	"github.com/cruciblelab/crucible-analytic/internal/verdict"
)

// startRecording is the proxy in front of a backend that hands every
// request it receives to the test.
func startRecording(t *testing.T, key []byte) (addr string, seen <-chan *http.Request) {
	t.Helper()
	got := make(chan *http.Request, 8)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r
		if r.Header.Get("X-Forwarded-Proto") != "https" {
			// What a site that insists on HTTPS does, and a site that is
			// told nothing does it for ever.
			http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusMovedPermanently)
		}
	}))
	t.Cleanup(backend.Close)
	certFile, keyFile := writeCertKeyFiles(t)
	store := ratestore.NewMemoryRateStore(time.Minute, time.Minute, time.Hour)
	t.Cleanup(store.Close)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{BackendAddr: backend.Listener.Addr().String(), CertFile: certFile, KeyFile: keyFile, Store: store,
		VerdictKey: key, IdentityScore: func(netip.Addr, string) int { return 70 }}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(t.Context(), ln) }()
	t.Cleanup(func() { <-done })
	return ln.Addr().String(), got
}

// sendRaw writes request as it is: an http.Client would tidy up exactly
// what these tests are about.
func sendRaw(t *testing.T, addr string, request ...string) *http.Response {
	t.Helper()
	conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(conn, strings.Join(request, "\r\n")+"\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// The proxy ends TLS, so it is the only one who knows the visitor came
// over it. A site that forces HTTPS and is not told answers every page
// with a redirect to itself.
func TestTheSiteIsToldTheRequestCameOverHTTPS(t *testing.T) {
	addr, seen := startRecording(t, nil)
	resp := sendRaw(t, addr, "GET / HTTP/1.1", "Host: site.example")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status %d, Location %q: the site sends the visitor round in a circle", resp.StatusCode, resp.Header.Get("Location"))
	}
	r := <-seen
	for name, want := range map[string]string{
		"X-Forwarded-Proto": "https", "X-Forwarded-Host": "site.example",
		"X-Real-Ip": "127.0.0.1", "X-Forwarded-For": "127.0.0.1",
	} {
		if got := r.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

// What the visitor writes under those names is not what the site reads -
// neither directly nor by naming them in Connection, which asks a proxy
// to take a header off again. The verdict is one of them: without it a
// bot's event would be an unremarkable one.
//
// X-Forwarded-For alone keeps what came in, with the peer's address after
// it: a proxy in front of this one writes the visitor there, and
// clientip.Resolver reads the chain from the end the visitor cannot reach.
func TestAVisitorNeitherWritesNorRemovesWhatTheProxyConcludes(t *testing.T) {
	key := verdict.Key(bytes.Repeat([]byte("k"), privacy.MinHashKeyLen))
	addr, seen := startRecording(t, key)
	for name, connection := range map[string]string{
		"written": "keep-alive",
		"removed": "X-Crucible-Verdict, X-Forwarded-Proto, X-Forwarded-Host, X-Forwarded-For, X-Real-IP",
	} {
		t.Run(name, func(t *testing.T) {
			sendRaw(t, addr, "POST /_ca/event HTTP/1.1", "Host: site.example", "Content-Length: 0",
				"Connection: "+connection,
				"X-Forwarded-Proto: http", "X-Forwarded-Host: evil.example", "X-Real-IP: 198.51.100.9",
				"Forwarded: for=198.51.100.9;proto=http", "X-Forwarded-For: 198.51.100.1", "X-Forwarded-For: 198.51.100.2",
				verdict.Header+": v1 0 0 127.0.0.1 x")
			r := <-seen
			for name, want := range map[string]string{
				"X-Forwarded-Proto": "https", "X-Forwarded-Host": "site.example", "X-Real-Ip": "127.0.0.1",
				"Forwarded": "", "X-Forwarded-For": "198.51.100.1, 198.51.100.2, 127.0.0.1",
			} {
				if got := strings.Join(r.Header.Values(name), " + "); got != want {
					t.Errorf("%s = %q, want %q", name, got, want)
				}
			}
			h := r.Header.Values(verdict.Header)
			if len(h) != 1 {
				t.Fatalf("verdict headers %q, want the collector's one", h)
			}
			if score, out := verdict.Check(key, h[0], netip.MustParseAddr("127.0.0.1"), time.Now()); out != verdict.Verified || score != 70 {
				t.Errorf("verdict checks as (%d, %v), want (70, Verified)", score, out)
			}
		})
	}
}

// The rest of the request is the site's business and arrives as it was
// sent: its Host, a path with an escaped slash, and a query net/url would
// not have written - ReverseProxy's own Rewrite drops the parts of one it
// cannot parse.
func TestHostPathAndQueryArriveAsTheyWereSent(t *testing.T) {
	addr, seen := startRecording(t, nil)
	for _, target := range []string{"/a%2Fb//c/../d?x=1;y=2&z=%zz&w=", "/?", "/plain"} {
		sendRaw(t, addr, "GET "+target+" HTTP/1.1", "Host: Site.Example:8443")
		r := <-seen
		if r.RequestURI != target || r.Host != "Site.Example:8443" {
			t.Errorf("the site saw %q for host %q, want %q for Site.Example:8443", r.RequestURI, r.Host, target)
		}
	}
}

// A WebSocket still gets through: Upgrade is a hop-by-hop header the
// proxy has to put back.
func TestAWebSocketUpgradeGetsThrough(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" {
			t.Errorf("Upgrade = %q", r.Header.Get("Upgrade"))
		}
		conn, buf, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
		buf.Flush()
		line, _ := buf.ReadString('\n')
		buf.WriteString("echo " + line)
		buf.Flush()
	}))
	defer backend.Close()
	certFile, keyFile := writeCertKeyFiles(t)
	store := ratestore.NewMemoryRateStore(time.Minute, time.Minute, time.Hour)
	defer store.Close()
	addr := startFullProxy(t, backend.Listener.Addr().String(), certFile, keyFile, store)

	conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	io.WriteString(conn, "GET /ws HTTP/1.1\r\nHost: site.example\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
	r := bufio.NewReader(conn)
	resp, err := http.ReadResponse(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("status %d", resp.StatusCode)
	}
	io.WriteString(conn, "hello\n")
	if line, err := r.ReadString('\n'); line != "echo hello\n" {
		t.Errorf("got %q, %v", line, err)
	}
}
