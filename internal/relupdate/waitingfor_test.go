package relupdate

import (
	"strings"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
)

// Which processes a restart waits for: the ones that were writing when it
// began, each until it writes with a start of its own that is newer.
func TestARestartWaitsForEveryInstanceThatWasAlive(t *testing.T) {
	since := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	before := since.Add(-10 * time.Second)                        // alive when the restart began
	gone := since.Add(-3*heartbeat.DefaultInterval - time.Second) // quiet before it
	after := since.Add(5 * time.Second)
	// up is a process that started at one time and last wrote at another.
	up := func(instance string, started, at time.Time) heartbeat.Beat {
		return heartbeat.Beat{Service: "collector", Instance: instance, StartedAt: started, BeatAt: at}
	}
	alive := func(instance string) heartbeat.Beat { return up(instance, before.Add(-time.Hour), before) }
	quiet := func(instance string) heartbeat.Beat { return up(instance, gone.Add(-time.Hour), gone) }
	back := func(instance string) heartbeat.Beat { return up(instance, after, after) }
	// The process that was there all along, writing its row every minute.
	never := func(instance string) heartbeat.Beat { return up(instance, before.Add(-time.Hour), after) }

	for _, c := range []struct {
		name string
		rows []heartbeat.Beat
		want string
	}{
		{"both instances back", []heartbeat.Beat{back("a"), back("b")}, ""},
		{"one of two back: the other is named", []heartbeat.Beat{back("a"), alive("b")}, "collector@b"},
		{"neither back: both named", []heartbeat.Beat{alive("a"), alive("b")}, "collector@a,collector@b"},
		{"one still running the old binary: its ordinary heartbeat is not a restart",
			[]heartbeat.Beat{back("a"), never("b")}, "collector@b"},
		{"the only collector still running the old binary", []heartbeat.Beat{never("")}, "collector"},
		{"one back, one quiet before the restart: not waited for", []heartbeat.Beat{back("a"), quiet("b")}, ""},
		// A machine without a collector, or with one its operator has
		// stopped: nothing was there to come back.
		{"only a quiet row: the role was not running", []heartbeat.Beat{quiet("b")}, ""},
		{"no row at all: the role was never here", nil, ""},
		{"rolled back: the role's own row is back, the instances never will be",
			[]heartbeat.Beat{back(""), alive("a"), alive("b")}, ""},
		{"the role's own row alone, not back", []heartbeat.Beat{alive("")}, "collector"},
	} {
		rows := append([]heartbeat.Beat(nil), c.rows...)
		for _, role := range HealthServices[1:] {
			rows = append(rows, heartbeat.Beat{Service: role, StartedAt: after, BeatAt: after})
		}
		missing, any := waitingFor(rows, since)
		if got := strings.Join(missing, ","); got != c.want {
			t.Errorf("%s: waiting for %q, want %q", c.name, got, c.want)
		}
		if !any {
			t.Errorf("%s: the other three services were running and the answer is that nothing was", c.name)
		}
	}

	// With nothing running before and nothing started since, "nobody is
	// missing" would be true and worthless.
	if missing, any := waitingFor([]heartbeat.Beat{quiet("a")}, since); any || len(missing) > 0 {
		t.Errorf("nothing was running and the answer is %v, %v", missing, any)
	}
}
