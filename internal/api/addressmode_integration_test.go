//go:build integration

package api

import (
	"context"
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/privacy"
	"github.com/cruciblelab/crucible-analytic/internal/scoring"
	"github.com/cruciblelab/crucible-analytic/internal/storage"
)

// Six visitors on three networks, small enough to count by hand.
//
//	network        visitor   first hour   second hour
//	203.0.113.0    a1        score 5
//	               a2        score 5      score 90
//	               a3                     score 10
//	198.51.100.0   b1        score 55
//	192.0.2.0      c1                     score 20
//	               c2                     score 30
//
// tokenFrom is the hour from which the rows carry a token: 0 is full
// mode, 2 is masked mode, 1 is a site that switched in between.
func sixVisitors(site string, base time.Time, tokenFrom int) []seedRow {
	const chrome, firefox, scraper = "t13d_mod_chrome", "t13d_mod_firefox", "t13d_mod_scraper"
	rows := []struct {
		visitor, network string
		hour             int
		score            int16
		ja4, country     string
		asn              int
	}{
		{"a1", "203.0.113.0", 0, 5, chrome, "TR", 9121},
		{"a2", "203.0.113.0", 0, 5, scraper, "TR", 9121},
		{"a2", "203.0.113.0", 1, 90, scraper, "TR", 9121},
		{"a3", "203.0.113.0", 1, 10, chrome, "TR", 9121},
		{"b1", "198.51.100.0", 0, 55, scraper, "DE", 3320},
		{"c1", "192.0.2.0", 1, 20, firefox, "TR", 9121},
		{"c2", "192.0.2.0", 1, 30, firefox, "TR", 9121},
	}
	var out []seedRow
	for i, r := range rows {
		row := seedRow{site: site, ip: r.network, score: r.score, rate: 1, currWin: 1,
			at:  base.Add(time.Duration(r.hour)*time.Hour + time.Duration(i)*time.Minute),
			ja4: r.ja4, botJA4: r.ja4 == scraper, country: r.country, asn: r.asn}
		if r.hour >= tokenFrom {
			row.ipHash = []byte("mod-ziyaretci-" + r.visitor)
		}
		out = append(out, row)
	}
	return out
}

// Every number that counts addresses counts the sharpest form a row has:
// the token where there is one, the network where there is not. The cards,
// the breakdowns, the histogram and the chart used to count networks
// always, beside a crossover that counted tokens, so one page gave two
// answers to one question.
func TestStore_RealTimescaleDB_EveryCountOfAddressesUsesTheSameKey(t *testing.T) {
	base := time.Now().UTC().Truncate(time.Hour).Add(-4 * time.Hour)
	from, to := base, base.Add(3*time.Hour)
	ctx := context.Background()

	for _, tc := range []struct {
		name, site string
		tokenFrom  int
		unique     int
		bots       int
		mixed      bool
		countries  string
		asns       string
		ja4s       string
		scores     string
		hours      string
	}{
		{
			name: "full mode counts visitors", site: "api-mod-tam", tokenFrom: 0,
			unique: 6, bots: 2,
			countries: "TR 5/1, DE 1/1", asns: "9121 5/1, 3320 1/1",
			ja4s:   "t13d_mod_chrome 2/0, t13d_mod_firefox 2/0, t13d_mod_scraper 2/2",
			scores: "0:1 10:1 20:1 30:1 50:1 90:1", hours: "3/1 4/1",
		},
		{
			// What every deployment that never turned the setting on has.
			name: "masked mode counts networks", site: "api-mod-maskeli", tokenFrom: 2,
			unique: 3, bots: 2,
			countries: "TR 2/1, DE 1/1", asns: "9121 2/1, 3320 1/1",
			ja4s:   "t13d_mod_scraper 2/2, t13d_mod_firefox 1/0",
			scores: "30:1 50:1 90:1", hours: "2/1 2/1",
		},
		{
			// Two networks, then four visitors. Nothing can say which of
			// the four were behind the two, so the answer says it is mixed.
			name: "a range across the switch counts both and says so", site: "api-mod-gecis", tokenFrom: 1,
			unique: 6, bots: 2, mixed: true,
			countries: "TR 5/1, DE 1/1", asns: "9121 5/1, 3320 1/1",
			ja4s:   "t13d_mod_scraper 3/2, t13d_mod_firefox 2/0, t13d_mod_chrome 1/0",
			scores: "0:1 10:1 20:1 30:1 50:1 90:1", hours: "2/1 4/1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestStoreWithJA4(t, "", sixVisitors(tc.site, base, tc.tokenFrom))
			check := func(what, got, want string) {
				t.Helper()
				if got != want {
					t.Errorf("%s = %s, want %s", what, got, want)
				}
			}
			split := func(unique, bot, human int) string {
				return fmt.Sprintf("%d unique, %d bot, %d human", unique, bot, human)
			}
			want := split(tc.unique, tc.bots, tc.unique-tc.bots)

			sum, err := store.Summary(ctx, tc.site, from, to, scoring.BotCutoff)
			if err != nil {
				t.Fatal(err)
			}
			check("summary", split(sum.UniqueIPs, sum.BotIPs, sum.HumanIPs), want)
			if sum.AddressFormsMixed != tc.mixed {
				t.Errorf("address_forms_mixed = %v, want %v", sum.AddressFormsMixed, tc.mixed)
			}

			cross, err := store.CrossoverSummary(ctx, tc.site, from, to)
			if err != nil {
				t.Fatal(err)
			}
			if cross.IPsSeen != sum.UniqueIPs {
				t.Errorf("the crossover saw %d addresses and the cards beside it %d",
					cross.IPsSeen, sum.UniqueIPs)
			}

			over, err := store.Overview(ctx, []string{tc.site}, from, to, scoring.BotCutoff)
			if err != nil || len(over) != 1 {
				t.Fatalf("overview: %d row(s), %v", len(over), err)
			}
			check("overview", split(over[0].UniqueIPs, over[0].BotIPs, over[0].HumanIPs), want)

			groups := func(stats []GroupStat, _ int, err error) string {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
				return joined(stats, func(g GroupStat) string {
					return fmt.Sprintf("%s %d/%d", g.Key, g.UniqueIPs, g.BotIPs)
				}, ", ")
			}
			check("countries", groups(store.Countries(ctx, tc.site, from, to, 10, 0, scoring.BotCutoff)), tc.countries)
			check("asns", groups(store.ASNs(ctx, tc.site, from, to, 10, 0, scoring.BotCutoff)), tc.asns)

			ja4s, _, err := store.JA4s(ctx, tc.site, from, to, 10, 0, scoring.BotCutoff)
			if err != nil {
				t.Fatal(err)
			}
			check("ja4", joined(ja4s, func(j JA4Stat) string {
				return fmt.Sprintf("%s %d/%d", j.JA4, j.UniqueIPs, j.BotIPs)
			}, ", "), tc.ja4s)

			bands, err := store.ScoreDistribution(ctx, tc.site, from, to)
			if err != nil {
				t.Fatal(err)
			}
			check("scores", joined(bands, func(b ScoreBucket) string {
				if b.UniqueIPs == 0 {
					return ""
				}
				return fmt.Sprintf("%d:%d", b.Min, b.UniqueIPs)
			}, " "), tc.scores)

			hours, err := store.Timeseries(ctx, tc.site, from, to, "1 hour", "UTC", scoring.BotCutoff)
			if err != nil {
				t.Fatal(err)
			}
			check("hours", joined(hours, func(b Bucket) string {
				return fmt.Sprintf("%d/%d", b.UniqueIPs, b.BotIPs)
			}, " "), tc.hours)

			// The one list whose rows are networks in either mode: the
			// address is what a row shows and what its link asks for, and
			// two tokens on one network would be two identical rows.
			top, total, err := store.TopIPs(ctx, tc.site, from, to, 10, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(top) != 3 || total != 3 {
				t.Errorf("top ips = %d row(s), total %d; want the three networks", len(top), total)
			}
		})
	}
}

// tokenOf is what the product stores for the i-th address of
// 203.0.113.0/24. The real function, because a sketch keeps part of a
// token and a made-up one is not random where a real one is.
func tokenOf(i int) []byte {
	return privacy.TokenIP(netip.AddrFrom4([4]byte{203, 0, 113, byte(i)}),
		[]byte("test-anahtari-test-anahtari-test-anahtari"))
}

// joined renders the rows that say something, in the order they came.
func joined[T any](rows []T, render func(T) string, sep string) string {
	out := ""
	for _, r := range rows {
		if s := render(r); s != "" {
			if out != "" {
				out += sep
			}
			out += s
		}
	}
	return out
}

// The estimate counts the same visitors as the count: per token in full
// mode, across whole days and the ragged end that is read from the raw
// rows, with a visitor who came on both counted once.
func TestStore_RealToolkit_TheEstimateCountsVisitorsInFullMode(t *testing.T) {
	f := newSketchFixture(t, "api-sketch-tam")
	base := sketchBase()

	// Three days: 0 and 1 become sketches, the last morning stays raw.
	// Fifty visitors on one network every day; six of them are bots on one
	// day each, two a day, and visitors 60 and 61 come only on the last
	// morning. Two of each, because one would equal the one network an edge
	// counted the old way adds.
	var rows []sketchRow
	for day := range 3 {
		at := base.AddDate(0, 0, day).Add(9 * time.Hour)
		for i := range 50 {
			score := 10
			if i < 6 && i%3 == day {
				score = 80
			}
			rows = append(rows, sketchRow{IP: "203.0.113.0", At: at, Score: score, Token: tokenOf(i)})
		}
	}
	end := base.AddDate(0, 0, 2).Add(12 * time.Hour)
	for _, i := range []int{60, 61} {
		rows = append(rows, sketchRow{IP: "203.0.113.0", At: end.Add(-time.Hour), Score: 10, Token: tokenOf(i)})
	}
	f.Seed(t, rows)
	f.Refresh(t)

	for _, got := range []visitors{
		f.Counted(t, base, end, scoring.BotCutoff),
		f.Estimated(t, base, end, scoring.BotCutoff),
	} {
		if got.Unique != 52 || got.Bot != 6 || got.Human != 46 {
			t.Errorf("%s: %d unique, %d bot, %d human; want 52, 6, 46",
				got.Method, got.Unique, got.Bot, got.Human)
		}
		if got.Mixed {
			t.Errorf("%s: one mode throughout is reported as two", got.Method)
		}
	}
}

// Masked days keep the sketch they always had, bit for bit, so what an
// earlier build stored still merges with what this one writes.
func TestStore_RealToolkit_AMaskedDaysSketchIsUnchanged(t *testing.T) {
	f := newSketchFixture(t, "api-sketch-maskeli")
	base := sketchBase()
	var rows []sketchRow
	for i := range 40 {
		rows = append(rows, sketchRow{IP: sketchIP(i), At: base.Add(time.Duration(i) * time.Minute), Score: i * 2})
	}
	f.Seed(t, rows)
	f.Refresh(t)

	var same, botSame bool
	if err := f.Admin.QueryRow(context.Background(), `
		SELECT ips::text = (SELECT hyperloglog($2::int, ip)::text FROM (
		           SELECT DISTINCT ip FROM traffic_snapshots WHERE site_id = $1) a),
		       bot_ips::text = (SELECT hyperloglog($2::int, ip)::text FROM (
		           SELECT DISTINCT ip FROM traffic_snapshots WHERE site_id = $1 AND bot_score >= $3) b)
		  FROM visitor_sketch WHERE site_id = $1`,
		f.Site, storage.SketchPrecision, scoring.BotCutoff).Scan(&same, &botSame); err != nil {
		t.Fatal(err)
	}
	if !same || !botSame {
		t.Errorf("sketch of the addresses unchanged: %v, of the bots: %v", same, botSame)
	}
}

// Over the switch the estimate counts what the count does, and says it.
func TestStore_RealToolkit_TheEstimateSaysTheAddressFormChanged(t *testing.T) {
	f := newSketchFixture(t, "api-sketch-gecis")
	base := sketchBase()
	f.Seed(t, []sketchRow{
		{IP: "203.0.113.0", At: base.Add(time.Hour), Score: 10},
		{IP: "203.0.113.0", At: base.AddDate(0, 0, 1).Add(time.Hour), Score: 10, Token: tokenOf(1)},
		{IP: "203.0.113.0", At: base.AddDate(0, 0, 1).Add(time.Hour), Score: 80, Token: tokenOf(2)},
	})
	f.Refresh(t)
	from, to := base, base.AddDate(0, 0, 2)
	for _, got := range []visitors{
		f.Counted(t, from, to, scoring.BotCutoff), f.Estimated(t, from, to, scoring.BotCutoff),
	} {
		if got.Unique != 3 || got.Bot != 1 || !got.Mixed {
			t.Errorf("%s: %d unique, %d bot, mixed %v; want 3, 1, true",
				got.Method, got.Unique, got.Bot, got.Mixed)
		}
	}
}
