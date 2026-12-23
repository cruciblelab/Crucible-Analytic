package beacon

import (
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/settings"
)

const (
	chromeUA  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"
	firefoxUA = "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0"
)

func newTestVisitorIDs(t *testing.T) *VisitorIDs {
	t.Helper()
	v, err := NewVisitorIDs()
	if err != nil {
		t.Fatalf("NewVisitorIDs: %v", err)
	}
	return v
}

func mustID(t *testing.T, v *VisitorIDs, site string, ip netip.Addr, ua string) string {
	t.Helper()
	id, err := v.ID(site, ip, ua)
	if err != nil {
		t.Fatalf("ID: %v", err)
	}
	return id
}

func TestVisitorIDs_SameVisitorGetsOneID(t *testing.T) {
	v := newTestVisitorIDs(t)
	ip := netip.MustParseAddr("198.51.100.7")

	first := mustID(t, v, "acme", ip, chromeUA)
	second := mustID(t, v, "acme", ip, chromeUA)
	if first != second {
		t.Errorf("same visitor got two IDs: %q and %q", first, second)
	}
	if len(first) != visitorIDBytes*2 {
		t.Errorf("ID is %d hex characters, want %d", len(first), visitorIDBytes*2)
	}
}

// The reason this type exists: Turkish mobile carriers run CGNAT, so
// very many real people share one address. Counting DISTINCT ip would
// report them as one visitor.
func TestVisitorIDs_TwoPeopleBehindOneAddressAreSeparated(t *testing.T) {
	v := newTestVisitorIDs(t)
	shared := netip.MustParseAddr("100.64.12.1") // RFC 6598 CGNAT space

	chrome := mustID(t, v, "acme", shared, chromeUA)
	firefox := mustID(t, v, "acme", shared, firefoxUA)
	if chrome == firefox {
		t.Errorf("two browsers behind one CGNAT address collapsed into one visitor: %q", chrome)
	}
}

func TestVisitorIDs_SitesDoNotShareVisitors(t *testing.T) {
	v := newTestVisitorIDs(t)
	ip := netip.MustParseAddr("198.51.100.7")

	if mustID(t, v, "acme", ip, chromeUA) == mustID(t, v, "other", ip, chromeUA) {
		t.Error("the same person on two sites got one shared ID; a visitor should not be linkable across customers")
	}
}

// IPv6 privacy extensions (RFC 8981) rotate the low 64 bits regularly.
// Hashing the whole address would turn one person into a brand new
// "unique visitor" every time their OS rotated its temporary address.
func TestVisitorIDs_IPv6PrivacyRotationStaysOneVisitor(t *testing.T) {
	v := newTestVisitorIDs(t)
	before := netip.MustParseAddr("2001:db8:abcd:1234::1111:2222")
	after := netip.MustParseAddr("2001:db8:abcd:1234:9999:8888:7777:6666")

	if mustID(t, v, "acme", before, chromeUA) != mustID(t, v, "acme", after, chromeUA) {
		t.Error("two addresses in one /64 produced different visitors; privacy-extension rotation would inflate unique counts")
	}
}

func TestVisitorIDs_DifferentIPv6PrefixesAreDifferentVisitors(t *testing.T) {
	v := newTestVisitorIDs(t)
	one := netip.MustParseAddr("2001:db8:abcd:1234::1")
	two := netip.MustParseAddr("2001:db8:abcd:5678::1")

	if mustID(t, v, "acme", one, chromeUA) == mustID(t, v, "acme", two, chromeUA) {
		t.Error("two distinct /64s collapsed into one visitor")
	}
}

// Plain concatenation would hash ("1.2.3.4" + "5") and ("1.2.3.45" + "")
// to the same input. Both are legitimate values - the first is an
// address with a one-character user agent, the second a different
// address with none - so this is a real collision, not a contrived one.
func TestVisitorIDs_FieldBoundariesAreUnambiguous(t *testing.T) {
	v := newTestVisitorIDs(t)

	shifted := mustID(t, v, "acme", netip.MustParseAddr("1.2.3.4"), "5")
	unshifted := mustID(t, v, "acme", netip.MustParseAddr("1.2.3.45"), "")
	if shifted == unshifted {
		t.Error("field boundaries are ambiguous: two different (ip, user agent) pairs hashed identically")
	}
}

// zoneNamed loads a zone the panel could name.
func zoneNamed(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("loading %s: %v (does this machine have tzdata?)", name, err)
	}
	return loc
}

// The number on the dashboard is distinct ids per calendar day of the
// deployment's zone, so that is what is counted here: one person, there
// every quarter of an hour for four days, is one visitor on each of them
// and never the same one on two. Counted from the hour the process
// started, as it was, they were two visitors on every single day.
//
// The zones are the ones a day can go wrong in: a clock change, and in
// Sao Paulo and Beirut one that skips midnight itself.
func TestVisitorIDs_OnePersonIsOneVisitorPerCalendarDay(t *testing.T) {
	ip := netip.MustParseAddr("198.51.100.7")
	for _, tc := range []struct{ zone, from string }{
		{"Europe/Istanbul", "2026-05-06"},
		{"UTC", "2026-05-06"},
		{"Asia/Kathmandu", "2026-05-06"},
		{"America/New_York", "2026-03-07"},
		{"America/New_York", "2026-10-31"},
		{"America/Sao_Paulo", "2018-11-03"},
		{"Asia/Beirut", "2022-03-26"},
	} {
		t.Run(tc.zone+" "+tc.from, func(t *testing.T) {
			zone := zoneNamed(t, tc.zone)
			first, err := time.ParseInLocation(time.DateOnly, tc.from, zone)
			if err != nil {
				t.Fatal(err)
			}
			now := first.Add(14*time.Hour + 7*time.Minute) // the process starts in the afternoon
			v := &VisitorIDs{Now: func() time.Time { return now }}
			v.SetZone(zone)

			ids, days := map[string]map[string]bool{}, map[string]string{}
			for end := now.Add(4 * 24 * time.Hour); now.Before(end); now = now.Add(15 * time.Minute) {
				day, id := now.In(zone).Format(time.DateOnly), mustID(t, v, "acme", ip, chromeUA)
				if ids[day] == nil {
					ids[day] = map[string]bool{}
				}
				ids[day][id] = true
				if other, seen := days[id]; seen && other != day {
					t.Fatalf("one id on %s and on %s: that is a durable identifier", other, day)
				}
				days[id] = day
			}
			for day, distinct := range ids {
				if len(distinct) != 1 {
					t.Errorf("%s: one person counted as %d visitors", day, len(distinct))
				}
			}
		})
	}
}

// Two requests at midnight read the clock on either side of it and arrive
// in the other order. The one behind must not start the old day again:
// everybody after it would be a new visitor twice over.
func TestVisitorIDs_ARequestStampedJustBeforeMidnightDoesNotTurnTheDayBack(t *testing.T) {
	midnight := time.Date(2026, 5, 7, 0, 0, 0, 0, time.UTC)
	now := midnight.Add(-time.Hour)
	v := &VisitorIDs{Now: func() time.Time { return now }}
	ip := netip.MustParseAddr("198.51.100.7")
	yesterday := mustID(t, v, "acme", ip, chromeUA)

	now = midnight.Add(time.Millisecond)
	today := mustID(t, v, "acme", ip, chromeUA)
	now = midnight.Add(-time.Millisecond)
	mustID(t, v, "acme", ip, chromeUA)
	now = midnight.Add(2 * time.Millisecond)
	if again := mustID(t, v, "acme", ip, chromeUA); again != today || again == yesterday {
		t.Error("a request stamped before midnight made the day start over")
	}

	// A clock set back by days is not that: the salt would otherwise live
	// until the clock caught up with it.
	now = midnight.Add(-72 * time.Hour)
	if back := mustID(t, v, "acme", ip, chromeUA); back == today {
		t.Error("the salt outlived its day because the clock was set back")
	}
}

// The first requests of the day arrive together, and the salt they draw is
// one salt.
func TestVisitorIDs_TheFirstRequestsOfTheDayAgree(t *testing.T) {
	ip := netip.MustParseAddr("198.51.100.7")
	for range 200 {
		var v VisitorIDs
		var wg sync.WaitGroup
		got := make([]string, 8)
		for i := range got {
			wg.Add(1)
			go func() {
				defer wg.Done()
				got[i], _ = v.ID("acme", ip, chromeUA)
			}()
		}
		wg.Wait()
		for _, id := range got {
			if id != got[0] || id == "" {
				t.Fatalf("one person's first requests got different ids: %q", got)
			}
		}
	}
}

// The panel's zone changed at noon. Whoever was already counted today
// stays counted once, unless the new zone puts the salt on another day.
func TestVisitorIDs_ANewZoneKeepsTheSaltOnlyWithinItsOwnDay(t *testing.T) {
	now := time.Date(2026, 5, 6, 9, 0, 0, 0, time.UTC)
	v := &VisitorIDs{Now: func() time.Time { return now }}
	ip := netip.MustParseAddr("198.51.100.7")
	drawn := mustID(t, v, "acme", ip, chromeUA)

	now = now.Add(3 * time.Hour)
	v.SetZone(zoneNamed(t, "Europe/Istanbul"))
	if mustID(t, v, "acme", ip, chromeUA) != drawn {
		t.Error("the day did not change with the zone, and the visitor did")
	}
	// In Tokyo it is already 21:00; four hours later is tomorrow there.
	v.SetZone(zoneNamed(t, "Asia/Tokyo"))
	now = now.Add(4 * time.Hour)
	if mustID(t, v, "acme", ip, chromeUA) == drawn {
		t.Error("the salt outlived the day of the zone in force")
	}
}

// Nobody has to visit for yesterday's salt to be forgotten. Until it is,
// whoever could read this process's memory could still tie yesterday's
// ids to addresses.
func TestVisitorIDs_YesterdaysSaltIsForgottenWithoutAVisitor(t *testing.T) {
	now := time.Date(2026, 5, 6, 23, 59, 0, 0, time.UTC)
	v := &VisitorIDs{Now: func() time.Time { return now }}
	mustID(t, v, "acme", netip.MustParseAddr("198.51.100.7"), chromeUA)

	v.forgetPast()
	if v.salt == nil {
		t.Fatal("today's salt was forgotten during today")
	}
	now = now.Add(2 * time.Minute)
	v.forgetPast()
	if v.salt != nil {
		t.Error("yesterday's salt is still held after midnight")
	}
}

func TestVisitorIDs_ZeroValueWorks(t *testing.T) {
	// Server.visitors() relies on this: a nil Visitors field is replaced
	// with &VisitorIDs{}, whose first use has to draw its own salt.
	var v VisitorIDs
	if _, err := v.ID("acme", netip.MustParseAddr("198.51.100.7"), chromeUA); err != nil {
		t.Fatalf("zero-value VisitorIDs failed: %v", err)
	}
}

func TestVisitorIDs_ConcurrentUseIsConsistent(t *testing.T) {
	v := newTestVisitorIDs(t)
	ip := netip.MustParseAddr("198.51.100.7")
	want := mustID(t, v, "acme", ip, chromeUA)

	var wg sync.WaitGroup
	errs := make(chan string, 64)
	for range 64 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := v.ID("acme", ip, chromeUA)
			if err != nil {
				errs <- err.Error()
				return
			}
			if got != want {
				errs <- "concurrent ID mismatch: " + got + " != " + want
			}
		}()
	}
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Error(msg)
	}
}

func TestVisitorNetwork_IPv4IsUsedWhole(t *testing.T) {
	ip := netip.MustParseAddr("203.0.113.45")
	if got := visitorNetwork(ip); got != ip {
		t.Errorf("visitorNetwork(%v) = %v, want it unchanged", ip, got)
	}
}

// The names the setting can hold and the zone each is a day in. Empty is
// the panel's own default and not UTC: the panel cuts its days there.
func TestReportingZone_IsThePanelsDay(t *testing.T) {
	for stored, want := range map[string]string{
		"": settings.DefaultTimezone, "UTC": "UTC", "America/New_York": "America/New_York",
		"Local": "", "Avrupa/İstanbul": "",
	} {
		zone, err := ReportingZone(stored)
		if want == "" {
			if err == nil {
				t.Errorf("%q was taken for a zone: %v", stored, zone)
			}
			continue
		}
		if err != nil || zone.String() != want {
			t.Errorf("ReportingZone(%q) = %v, %v, want %s", stored, zone, err, want)
		}
	}
}

// The setting is followed while the process runs, said once per change,
// and a name this machine does not know changes nothing.
func TestVisitorIDs_FollowThePanelsZone(t *testing.T) {
	out := &syncBuffer{}
	logger := slog.New(slog.NewTextHandler(out, nil))
	var v VisitorIDs
	for i, step := range []struct {
		stored, zone string
		lines        int
	}{
		{"", settings.DefaultTimezone, 1},
		{"", settings.DefaultTimezone, 1},
		{"America/New_York", "America/New_York", 2},
		{"Mars/Olympus", "America/New_York", 3},
		{"Mars/Olympus", "America/New_York", 3},
		{"UTC", "UTC", 4},
	} {
		v.FollowPanel(step.stored, logger)
		if got := v.Zone().String(); got != step.zone {
			t.Errorf("step %d: %q put %s in force, want %s", i, step.stored, got, step.zone)
		}
		if got := strings.Count(out.String(), "\n"); got != step.lines {
			t.Errorf("step %d: %d log lines, want %d", i, got, step.lines)
		}
	}
}
