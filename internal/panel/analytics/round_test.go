package analytics

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// fakeAPI answers calls without a network, so these tests can run on
// synctest's clock: the limits below are the real ones and nobody waits
// for them.
type fakeAPI struct {
	// takes is how long one call's work lasts once it has a connection.
	takes func(path string) time.Duration
	// pool is the API's connections. A call beyond them waits its turn,
	// as it does in the real one.
	pool chan struct{}

	mu       sync.Mutex
	asked    []string
	inFlight int
	peak     int
}

func (a *fakeAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/sites/site/")
	a.mu.Lock()
	a.asked = append(a.asked, path)
	a.inFlight++
	a.peak = max(a.peak, a.inFlight)
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.inFlight--
		a.mu.Unlock()
	}()

	select {
	case a.pool <- struct{}{}:
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
	defer func() { <-a.pool }()
	select {
	case <-time.After(a.takes(path)):
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
	return &http.Response{
		StatusCode: http.StatusOK, Status: "200 OK",
		Body: io.NopCloser(strings.NewReader(emptyBody(r.URL.Path))),
	}, nil
}

// fullPage is the largest page the panel draws: every card, the chart,
// every breakdown and the developer's two views.
func fullPage() SiteRequest {
	req := SiteRequest{Traffic: true, Beacon: true, SeriesDays: 30,
		Technical: TechnicalRequest{Scores: true, Crossover: true}}
	for _, kind := range []BreakdownKind{BreakdownPages, BreakdownReferrers, BreakdownCampaigns,
		BreakdownDevices, BreakdownCountries, BreakdownEvents,
		BreakdownFingerprints, BreakdownASNs, BreakdownServerCountries} {
		req.Breakdowns = append(req.Breakdowns, BreakdownRequest{Kind: kind, Limit: 8})
	}
	return req
}

// fetchFrom reads one full page from api and reports how long the reader
// waited and which blocks came back without their numbers.
func fetchFrom(t *testing.T, api *fakeAPI) (took time.Duration, missing map[string]error) {
	t.Helper()
	c, err := New("http://api.example", "jeton")
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = api
	api.pool = make(chan struct{}, 4)

	from, to := window()
	started := time.Now()
	site := c.FetchSite(context.Background(), "site", from, to, fullPage())
	took = time.Since(started)

	missing = map[string]error{}
	note := func(block string, err error) {
		if err != nil {
			missing[block] = err
		}
	}
	note("traffic", site.TrafficErr)
	note("beacon", site.BeaconErr)
	note("series", site.Series.Err)
	note("scores", site.Technical.Scores.Err)
	note("crossover", site.Technical.Crossover.Err)
	for kind, b := range site.Breakdowns {
		note(string(kind), b.Err)
	}
	return took, missing
}

// A page whose calls each answer promptly is drawn whole, however many of
// them had to wait for a connection.
//
// Fourteen calls of a second and a half through an API with four
// connections: no call is slow, and the last one still finishes six
// seconds after the page began. Counting that wait against the call is
// what blanked blocks on a healthy deployment.
func TestWaitingForAConnectionDoesNotLoseABlock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		took, missing := fetchFrom(t, &fakeAPI{
			takes: func(string) time.Duration { return 1500 * time.Millisecond },
		})
		if len(missing) != 0 {
			t.Errorf("%d blocks came back empty from an API that answered every call: %v", len(missing), missing)
		}
		if took > PageTimeout {
			t.Errorf("the page took %v, past its own %v", took, PageTimeout)
		}
	})
}

// One block that never answers costs the page that block and nothing else.
func TestOneSlowBlockDoesNotTakeTheOthersDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		took, missing := fetchFrom(t, &fakeAPI{takes: func(path string) time.Duration {
			if path == "beacon/countries" {
				return time.Hour
			}
			return time.Second
		}})
		if len(missing) != 1 || !errors.Is(missing[string(BreakdownCountries)], ErrUnavailable) {
			t.Errorf("missing blocks = %v, want the countries alone", missing)
		}
		if took != PageTimeout {
			t.Errorf("the page took %v, want its budget of %v", took, PageTimeout)
		}
	})
}

// An API that accepts calls and answers none is reported after
// RequestTimeout, not after the page's whole budget.
func TestASilentApiIsReportedBeforeThePageRunsOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		api := &fakeAPI{takes: func(string) time.Duration { return time.Hour }}
		took, missing := fetchFrom(t, api)
		if len(missing) != 14 {
			t.Errorf("%d blocks reported missing, want all 14", len(missing))
		}
		if took != RequestTimeout {
			t.Errorf("a silent API was reported after %v, want %v", took, RequestTimeout)
		}
		if err := missing["traffic"]; err == nil || !strings.Contains(err.Error(), "answered nothing") {
			t.Errorf("the error the log gets is %v; it should say the API answered nothing", err)
		}
	})
}

// The page asks for its cards first, a pool's worth at a time.
//
// The order is what a reader loses last: when the time does run out, it
// is the sections at the foot of the page that go without.
func TestThePageAsksForItsCardsFirst(t *testing.T) {
	// The number of calls at once follows the machine's processors, and
	// one with fourteen would ask for the whole page in one go.
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(4))
	synctest.Test(t, func(t *testing.T) {
		api := &fakeAPI{takes: func(string) time.Duration { return time.Second }}
		fetchFrom(t, api)

		if api.peak != callsAtOnce() {
			t.Errorf("%d calls were in flight at once, want %d", api.peak, callsAtOnce())
		}
		// Calls that start together may be seen in either order, so the
		// claim is about the first few and the last few.
		first, last := api.asked[:callsAtOnce()], api.asked[len(api.asked)-2:]
		for _, card := range []string{"summary", "beacon/summary", "beacon/timeseries"} {
			if !slices.Contains(first, card) {
				t.Errorf("%s is not among the first calls: %v", card, api.asked)
			}
		}
		for _, view := range []string{"score-distribution", "crossover/summary"} {
			if !slices.Contains(last, view) {
				t.Errorf("%s is not among the last calls: %v", view, api.asked)
			}
		}
	})
}

// The lookups a page makes outside its round notice a silent API as fast
// as the round does.
func TestEverySingleLookupNoticesASilentApi(t *testing.T) {
	lookups := map[string]func(*Client) error{
		"known sites": func(c *Client) error {
			_, _, err := c.KnownSites(context.Background(), true, true)
			return err
		},
		"beacon activity": func(c *Client) error {
			_, err := c.BeaconActivity(context.Background(), "site")
			return err
		},
		"blocklist preview": func(c *Client) error {
			_, err := c.BlocklistPreview(context.Background(), []string{"TR"}, nil)
			return err
		},
		"address list": func(c *Client) error {
			from, to := window()
			return c.FetchTechnical(context.Background(), "site", from, to,
				TechnicalRequest{List: ListSilent, Limit: 25}).List.Err
		},
	}
	for name, lookup := range lookups {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := &Client{base: &url.URL{Scheme: "http", Host: "api.example"}, http: &http.Client{
					Transport: &fakeAPI{pool: make(chan struct{}, 4),
						takes: func(string) time.Duration { return time.Hour }},
				}}
				started := time.Now()
				if err := lookup(c); !errors.Is(err, ErrUnavailable) {
					t.Errorf("err = %v, want ErrUnavailable", err)
				}
				if took := time.Since(started); took != RequestTimeout {
					t.Errorf("reported after %v, want %v", took, RequestTimeout)
				}
			})
		})
	}
}
