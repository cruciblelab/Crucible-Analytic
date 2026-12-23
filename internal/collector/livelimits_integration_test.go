//go:build integration

package collector

import (
	"context"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/limiter"
	"github.com/cruciblelab/crucible-analytic/internal/settings"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// A limit stored in the panel wins over the file, and a stored 0 is the
// file's own: the settings page draws 0 where nothing is stored and says
// so, while the limiter reads 0 as no limit at all.
func TestAStoredLimitWinsAndAStoredZeroIsTheFiles(t *testing.T) {
	ctx := context.Background()
	panel := testdb.Pool(t, testdb.Panel)
	keys := []string{settings.KeyCollectorMaxConcurrent, settings.KeyCollectorMaxPerSecond,
		settings.KeyCollectorThrottleQueue}
	store := func(value int) {
		t.Helper()
		for _, key := range keys {
			if _, err := panel.Exec(ctx, `
				INSERT INTO panel_settings (scope, site_id, key, value)
				VALUES ('global', '', $1, to_jsonb($2::int))
				ON CONFLICT (scope, site_id, key) DO UPDATE SET value = EXCLUDED.value`, key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Cleanup(func() {
		_, _ = panel.Exec(ctx, `DELETE FROM panel_settings WHERE key = ANY($1) AND site_id = ''`, keys)
	})

	file := LimitsConfig{MaxConcurrentConnections: 1000, MaxRequestsPerSecond: 500,
		OverloadPolicy: "fail_open", ThrottleQueueSize: 200}
	for _, tc := range []struct{ stored, concurrent, perSecond, queue int }{
		{stored: 40, concurrent: 40, perSecond: 40, queue: 40},
		{stored: 0, concurrent: 1000, perSecond: 500, queue: 200},
	} {
		store(tc.stored)
		src := settings.New(ctx, testdb.Pool(t, testdb.Collector), settings.Config{Interval: time.Minute})
		if !src.Loaded() {
			t.Fatal("the settings source never loaded")
		}
		want := limiter.Config{MaxConcurrentConnections: tc.concurrent, MaxRequestsPerSecond: tc.perSecond,
			Policy: limiter.PolicyFailOpen, ThrottleQueueSize: tc.queue}
		if got := file.LiveLimits(src); got != want {
			t.Errorf("with %d stored the limits are %+v, want %+v", tc.stored, got, want)
		}
	}
}
