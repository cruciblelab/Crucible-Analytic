//go:build integration

package backup_test

import (
	"context"
	"runtime"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/backup"
)

// TestABackupsMemoryDoesNotGrowWithTheTable.
//
// A whole table used to be collected in memory before its archive entry
// was written: 600 000 connection rows took the upgrader to 393 MB, on
// the machine the collector shares with the customer's website. The
// kernel does not necessarily pick the upgrader when that runs out.
//
// Everything allocated is counted rather than the peak, because the peak
// depends on when the collector last ran and this has to say the same
// thing twice.
func TestABackupsMemoryDoesNotGrowWithTheTable(t *testing.T) {
	ctx := context.Background()
	pool := scratchDatabase(t, "ca_yedek_bellek")
	if _, err := pool.Exec(ctx, `
		INSERT INTO traffic_snapshots
		    (time, site_id, ip, ja4, prev_window_count, curr_window_count,
		     request_rate, bot_score, is_known_bot_ja4,
		     country, asn, asn_org, is_known_bot_asn)
		SELECT now() - (g || ' seconds')::interval, 'bellek',
		       ('10.0.' || (g / 256) % 256 || '.' || (g % 256))::inet,
		       't13d1516h2_' || left(md5(g::text), 12) || '_b186095e22b6',
		       0, 0, 0, 0, false, 'TR', 0, repeat('Uzun Kurum Adi ', 10), false
		FROM generate_series(1, 100000) AS g`); err != nil {
		t.Fatal(err)
	}

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	res, err := backup.Writer{Pool: pool, Dir: t.TempDir()}.
		Write(ctx, "yedek.tar.gz", []string{backup.SetAnalitik})
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)

	var text int64
	for _, table := range res.Manifest.Tables {
		text += table.Bytes
	}
	if text < 20<<20 {
		t.Fatalf("the tables came to %d bytes; too little to tell a stream from a buffer", text)
	}
	if spent := int64(after.TotalAlloc - before.TotalAlloc); spent > text/4 {
		t.Errorf("writing %d MB of rows allocated %d MB, so a table that is ten times "+
			"longer needs ten times the memory", text>>20, spent>>20)
	}
}
