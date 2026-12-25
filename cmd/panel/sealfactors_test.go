package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/relupdate"
)

// The secrets a deployment already has are sealed by the new panel, and
// a release that does not come up is put back by the upgrader. The panel
// it puts back may be one that cannot read a sealed secret, and would
// answer every right code with "wrong". So nothing is sealed until that
// can no longer happen.
func TestNothingIsSealedWhileTheReleaseCanStillBePutBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(context.Background())
		start := time.Now()
		var (
			mu     sync.Mutex
			passes []time.Duration
		)
		// after lets d go by and returns when each pass so far ran.
		after := func(d time.Duration) []time.Duration {
			time.Sleep(d)
			synctest.Wait()
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(passes)
		}
		go keepSecondFactorsSealed(ctx, func(context.Context) (int, error) {
			mu.Lock()
			defer mu.Unlock()
			passes = append(passes, time.Since(start))
			if len(passes) == 1 {
				return 0, errors.New("the database was away")
			}
			return 1, nil
		}, slog.New(slog.NewTextHandler(io.Discard, nil)))

		if at := after(relupdate.HealthWindow * 4); len(at) != 0 {
			t.Fatalf("sealed %v after the start, while the upgrader may still put the old release back", at[0])
		}
		if at := after(20 * time.Minute); len(at) != 1 {
			t.Fatalf("%d passes in the first twenty minutes, want one: %v", len(at), at)
		}
		// A pass that failed is not the last one, and a restored backup
		// brings clear rows to a panel that has been up for weeks.
		if at := after(2 * time.Hour); len(at) != 3 {
			t.Errorf("%d passes after two more hours, want one an hour: %v", len(at), at)
		}
		stop()
		synctest.Wait()
	})
}
