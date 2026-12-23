//go:build integration

package web

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/panel/ui"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

const comparisonSite = "web-kesisim-baslangic"

// visitAt is one address reaching one source at one moment.
type visitAt struct {
	ip   string
	when time.Time
}

// seedVisits writes both tables under one cleanup: seedTraffic and
// seedBeacon each clean the site, so the second would delete the first's.
func seedVisits(t *testing.T, collector, beacon []visitAt) {
	t.Helper()
	testdb.CleanSite(t, testdb.Admin(t), comparisonSite)
	for _, v := range collector {
		if _, err := testdb.Pool(t, testdb.Collector).Exec(context.Background(), `
			INSERT INTO traffic_snapshots
			  (time, site_id, ip, ja4, prev_window_count, curr_window_count,
			   request_rate, bot_score, is_known_bot_ja4, country, asn, asn_org,
			   is_known_bot_asn)
			VALUES ($1, $2, $3, 't13d_kesisim', 1, 1, 1.0, 5, false, 'TR', 9121,
			        'Turk Telekom', false)`, v.when, comparisonSite, v.ip); err != nil {
			t.Fatalf("seeding the collector: %v", err)
		}
	}
	for _, v := range beacon {
		if _, err := testdb.Pool(t, testdb.Beacon).Exec(context.Background(), `
			INSERT INTO beacon_events
			  (time, site_id, visitor_id, event_type, event_name, path, ip, device,
			   country, is_bot_ua)
			VALUES ($1, $2, 'v1', 'pageview', '', '/', $3, 'desktop', 'TR', false)`,
			v.when, comparisonSite, v.ip); err != nil {
			t.Fatalf("seeding the beacon: %v", err)
		}
	}
}

// A coverage number is a comparison of two sources, and it is only one
// for as long as both were running. The page says so when that is not the
// whole period, and says nothing when it is.
func TestTheCrossoverSaysWhereTheComparisonStarts(t *testing.T) {
	srv, store := setupTestServer(t)
	withRealAPI(t, srv)
	lang := srv.Renderer.Catalogs().Base()
	client, base := developerOwner(t, srv, store, comparisonSite, "kesisim-baslangic-sahibi")
	f := ui.NewFormatter(lang, srv.zone(context.Background()))

	// Whole seconds: the page prints minutes and the database keeps
	// microseconds.
	now := time.Now().Truncate(time.Second)
	ago := func(hours int) time.Time { return now.Add(-time.Duration(hours) * time.Hour) }
	since := func(key string, at time.Time) string {
		return shown(lang.Tf("pano.kesisim."+key, f.DateTime(at)))
	}
	// What either sentence begins with, whatever moment it names.
	anySentence := shown(strings.SplitN(lang.T("pano.kesisim.sonradan_beacon"), "%s", 2)[0])
	notInstalled := shown(lang.T("pano.bos.kurulmamis.beacon"))
	everyAddress := shown(lang.T("pano.kesisim.kodsuz_liste"))

	page := func(path string) string {
		t.Helper()
		status, body := get(t, client, base+path)
		if status != http.StatusOK {
			t.Fatalf("%s answered %d", path, status)
		}
		return body
	}
	section := func() string {
		t.Helper()
		body := page(sitePath(comparisonSite) + "?gun=7")
		_, after, found := strings.Cut(body, `aria-labelledby="kesisim-baslik"`)
		if !found {
			t.Fatal("the crossover section is not on the page")
		}
		section, _, _ := strings.Cut(after, "</section>")
		return section
	}
	list := func() string {
		t.Helper()
		return page(addressListPath(comparisonSite, "sessiz") + "?gun=7")
	}
	mustHold := func(where, body string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("%s does not hold %q", where, w)
			}
		}
	}
	mustNotHold := func(where, body string, not ...string) {
		t.Helper()
		for _, n := range not {
			if strings.Contains(body, n) {
				t.Errorf("%s holds %q", where, n)
			}
		}
	}

	t.Run("the snippet was added yesterday", func(t *testing.T) {
		seedVisits(t,
			[]visitAt{{"203.0.113.10", ago(100)}, {"203.0.113.11", ago(90)},
				{"203.0.113.20", ago(20)}, {"203.0.113.21", ago(19)}},
			[]visitAt{{"203.0.113.20", ago(21)}})
		sentence := since("sonradan_beacon", ago(21))
		got := section()
		mustHold("the section", got, sentence, ">"+f.Share(1, 2)+"<")
		if strings.Index(got, sentence) > strings.Index(got, `class="kesisim-ozet"`) {
			t.Error("the sentence is under the numbers it is about")
		}
		silent := list()
		mustHold("the silent list", silent, sentence, "203.0.113.21")
		mustNotHold("the silent list", silent, "203.0.113.10", "203.0.113.11")
	})

	t.Run("the collector arrived yesterday", func(t *testing.T) {
		seedVisits(t,
			[]visitAt{{"203.0.113.20", ago(20)}, {"203.0.113.21", ago(19)}},
			[]visitAt{{"203.0.113.10", ago(100)}, {"203.0.113.20", ago(18)}})
		sentence := since("sonradan_trafik", ago(20))
		mustHold("the section", section(), sentence, ">"+f.Share(1, 2)+"<")
		mustHold("the silent list", list(), sentence)
	})

	t.Run("the snippet was never installed", func(t *testing.T) {
		seedVisits(t, []visitAt{{"203.0.113.20", ago(20)}, {"203.0.113.21", ago(19)}}, nil)
		got := section()
		mustHold("the section", got, notInstalled)
		mustNotHold("the section", got, `class="kesisim-ozet"`, anySentence)
		// The panel's only list of addresses, so it stays and stays
		// reachable. It says why it holds all of them.
		mustHold("the section", got, `href="`+addressListPath(comparisonSite, "sessiz"))
		silent := list()
		mustHold("the silent list", silent, everyAddress, "203.0.113.20", "203.0.113.21")
		mustNotHold("the silent list", silent, anySentence)
	})

	t.Run("both were running all along", func(t *testing.T) {
		seedVisits(t,
			[]visitAt{{"203.0.113.10", ago(7 * 24)}, {"203.0.113.10", ago(6*24 + 12)},
				{"203.0.113.10", ago(6 * 24)}, {"203.0.113.21", ago(19)}},
			[]visitAt{{"203.0.113.10", ago(7 * 24)}, {"203.0.113.10", ago(6*24 + 12)},
				{"203.0.113.10", ago(6 * 24)}})
		got := section()
		mustHold("the section", got, `class="kesisim-ozet"`)
		mustNotHold("the section", got, anySentence, notInstalled)
		mustNotHold("the silent list", list(), anySentence, everyAddress)
	})
}
