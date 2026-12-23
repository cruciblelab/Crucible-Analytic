package asnlookup

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// upstream serves the four default files in place of the library's hosts.
type upstream struct {
	mu    sync.Mutex
	files map[string]string // by file name; absent is a 404
	// cut is how many bytes of a file are sent before the connection
	// breaks, for the files in it.
	cut  map[string]int
	asks int
	srv  *httptest.Server
}

func newUpstream(t *testing.T) *upstream {
	t.Helper()
	u := &upstream{files: map[string]string{}, cut: map[string]int{}}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		body, ok := u.files[path.Base(r.URL.Path)]
		cut, broken := u.cut[path.Base(r.URL.Path)]
		u.asks++
		u.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		if broken {
			body = body[:cut]
		}
		io.WriteString(w, body)
	}))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) set(file, body string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.files[file] = body
}

func (u *upstream) cutAt(file string, n int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.cut[file] = n
}

func (u *upstream) asked() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.asks
}

// RoundTrip sends every request to the test's server, by file name.
func (u *upstream) RoundTrip(r *http.Request) (*http.Response, error) {
	base, _ := url.Parse(u.srv.URL)
	out := r.Clone(r.Context())
	out.URL.Scheme, out.URL.Host, out.Host = base.Scheme, base.Host, base.Host
	return http.DefaultTransport.RoundTrip(out)
}

func (u *upstream) resolver(log io.Writer) *Resolver {
	return &Resolver{cache: newTTLCache(1000, time.Hour), httpClient: &http.Client{Transport: u},
		SkipRangePersistence: true, Logger: slog.New(slog.NewTextHandler(log, nil))}
}

// countryRows and asnRows are n /24s, the i-th being 20.x.y.0.
func countryRows(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "20.%d.%d.0,20.%d.%d.255,TR\n", i>>8, i&255, i>>8, i&255)
	}
	return b.String()
}

func asnRows(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "20.%d.%d.0,20.%d.%d.255,%d,\"Örnek, A.Ş.\"\n", i>>8, i&255, i>>8, i&255, i+1)
	}
	return b.String()
}

func row(i int) netip.Addr { return netip.AddrFrom4([4]byte{20, byte(i >> 8), byte(i), 9}) }

func (u *upstream) good(n int) {
	u.set(countryIPv4Filename, countryRows(n))
	u.set(countryIPv6Filename, "2001:db8::,2001:db8::ffff,TR\n")
	u.set(asnIPv4Filename, asnRows(n))
	u.set(asnIPv6Filename, "2001:db8::,2001:db8::ffff,64500,Örnek\n")
}

type lockedLog struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// A download that breaks off is not a smaller dataset. What it leaves out
// is most of the world, and a country rule or an ASN rule would stop
// matching there without a word until the next week's file.
func TestABadDownloadNeverReplacesTheTableInUse(t *testing.T) {
	const n = 2000
	for name, spoil := range map[string]func(*upstream){
		"the connection broke": func(u *upstream) {
			u.cutAt(countryIPv4Filename, len(countryRows(n))*9/10)
			u.cutAt(asnIPv4Filename, len(asnRows(n))*9/10)
		},
		"an empty file": func(u *upstream) {
			u.set(countryIPv4Filename, "")
			u.set(asnIPv4Filename, "")
		},
		"an error page": func(u *upstream) {
			u.set(countryIPv4Filename, "<html>\nrate limited\n</html>\n")
			u.set(asnIPv4Filename, "<html>\nrate limited\n</html>\n")
		},
		"a file shrunk to a third": func(u *upstream) {
			u.set(countryIPv4Filename, countryRows(n/3))
			u.set(asnIPv4Filename, asnRows(n/3))
		},
		"a quote that swallows the rest": func(u *upstream) {
			u.set(countryIPv4Filename, countryRows(n/4)+"\""+countryRows(n))
		},
	} {
		t.Run(name, func(t *testing.T) {
			u, log := newUpstream(t), &lockedLog{}
			u.good(n)
			r := u.resolver(log)
			r.refresh(context.Background())
			if got := r.Resolve(row(n - 1)); got.Country != "TR" || got.ASN != n {
				t.Fatalf("before: %+v; the good files were not loaded, nothing is measured", got)
			}
			spoil(u)
			r.refresh(context.Background())
			// Another address than before, which nothing has cached.
			if got := r.Resolve(row(n - 2)); got.Country != "TR" || got.ASN != n-1 {
				t.Errorf("after the bad refresh: country %q, ASN %d; the table in use was replaced\n%s",
					got.Country, got.ASN, log)
			}
			if !strings.Contains(log.String(), "keeping previous table") {
				t.Errorf("nothing says the refresh was refused:\n%s", log)
			}
		})
	}
}

// And what is not absurd is taken: a dataset loses some ranges from one
// week to the next, and a malformed row costs that row.
func TestAnOrdinaryUpdateReplacesTheTable(t *testing.T) {
	u, log := newUpstream(t), &lockedLog{}
	u.good(1000)
	r := u.resolver(log)
	r.refresh(context.Background())
	u.set(countryIPv4Filename, countryRows(400)+"a \"stray\" quote\n"+strings.ReplaceAll(countryRows(800), "TR", "DE"))
	u.set(asnIPv4Filename, asnRows(800))
	r.refresh(context.Background())
	if got := r.Resolve(row(799)); got.Country != "DE" || got.ASN != 800 {
		t.Errorf("country %q, ASN %d after an ordinary update, want DE and 800\n%s", got.Country, got.ASN, log)
	}
	if got := r.Resolve(row(900)); got.Found {
		t.Errorf("a range the new file does not have still resolves: %+v", got)
	}
}

// An address asked about before the table was there is asked about again
// once it is. It used to stay unknown for the cache's six hours, and the
// first visitors after a start are the ones a rule has to hold for.
func TestAnAddressAskedAboutTooEarlyResolvesOnceTheTableIsThere(t *testing.T) {
	u := newUpstream(t)
	u.good(10)
	r := u.resolver(io.Discard)
	if got := r.Resolve(row(3)); got.Found {
		t.Fatalf("%+v before anything was loaded", got)
	}
	r.refreshCountry(context.Background())
	if got := r.Resolve(row(3)); got.Country != "TR" {
		t.Errorf("%+v after the countries were loaded; the answer from before is still in the cache", got)
	}
	r.refreshASN(context.Background())
	if got := r.Resolve(row(3)); got.ASN != 4 {
		t.Errorf("%+v after the ASNs were loaded; the answer from before is still in the cache", got)
	}

	// And a new week's answer replaces the old one's.
	u.set(countryIPv4Filename, strings.ReplaceAll(countryRows(10), "TR", "DE"))
	r.refresh(context.Background())
	if got := r.Resolve(row(3)); got.Country != "DE" {
		t.Errorf("country %q after the update, want DE", got.Country)
	}
}

// The network is often not up yet when a service is. The first fetch that
// fails is repeated soon, not at the next weekly refresh - and only until
// there is something to answer from. A file with nothing in it is a
// failure too.
func TestAFailedFirstFetchIsTriedAgainSoon(t *testing.T) {
	u := newUpstream(t)
	u.set(countryIPv4Filename, "")
	u.set(countryIPv6Filename, "")
	r := u.resolver(io.Discard)
	r.firstRetry = 20 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); r.Run(ctx, time.Hour) }()
	defer func() { cancel(); <-done }()

	for deadline := time.Now().Add(10 * time.Second); u.asked() < 4; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the first refresh never ran")
		}
	}
	u.good(10)
	want := Result{IP: row(3), Country: "TR", ASN: 4, ASNName: "Örnek, A.Ş.", Found: true}
	for deadline := time.Now().Add(10 * time.Second); r.Resolve(row(3)) != want; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("nothing resolves %d requests after the files appeared", u.asked())
		}
	}
	settled := u.asked()
	time.Sleep(300 * time.Millisecond)
	if again := u.asked(); again != settled {
		t.Errorf("%d more requests after everything was loaded, want none before the interval", again-settled)
	}
}
