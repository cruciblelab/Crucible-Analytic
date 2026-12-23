//go:build integration

package storage

import (
	"context"
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/ratestore"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// A flush interval's rows are one COPY, and one value PostgreSQL refuses
// used to erase all of them: a single unauthenticated TLS hello per
// interval, with a byte in its ALPN that is not UTF-8, and no visitor was
// recorded at all.
//
// The row here is refused whatever the code above the writer does, which
// is the point: BuildRows makes the text storable, and this is what
// happens the day a value gets past it.
func TestARefusedRowCostsOnlyItself(t *testing.T) {
	ctx := context.Background()
	w, err := NewWriter(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	t.Cleanup(w.Close)
	const site = "refused-row"
	testdb.CleanSite(t, testdb.Admin(t), site)

	const n = 200
	now := time.Now().UTC().Truncate(time.Microsecond)
	rows := make([]Row, n)
	for i := range rows {
		rows[i] = Row{Time: now, SiteID: site, JA4: fmt.Sprintf("row-%03d", i),
			IP: netip.AddrFrom4([4]byte{203, 0, 113, byte(i)})}
	}
	refused := map[int]bool{0: true, 77: true, 78: true, n - 1: true}
	for i := range refused {
		rows[i].JA4 = "h\xff"
	}

	written, err := w.WriteRows(ctx, rows)
	if err != nil {
		t.Errorf("WriteRows: %v", err)
	}
	if want := int64(n - len(refused)); written != want {
		t.Errorf("WriteRows says %d rows were written, want %d", written, want)
	}
	var stored int
	if err := w.pool.QueryRow(ctx,
		`SELECT count(DISTINCT ja4) FROM traffic_snapshots WHERE site_id = $1`, site).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if want := n - len(refused); stored != want {
		t.Errorf("%d of the %d storable rows are in the table; %d refused rows took the rest with them",
			stored, want, len(refused))
	}
	okRows, lost := w.Counters()
	if okRows != uint64(n-len(refused)) || lost != uint64(len(refused)) {
		t.Errorf("counters say %d written and %d lost, want %d and %d", okRows, lost, n-len(refused), len(refused))
	}
}

// The same from the other end: the fingerprint a hostile hello produced
// before it was made storable at its source, through the flusher.
func TestAFlushWritesAFingerprintPostgreSQLWouldRefuse(t *testing.T) {
	ctx := context.Background()
	w, err := NewWriter(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	t.Cleanup(w.Close)
	const site = "refused-ja4"
	testdb.CleanSite(t, testdb.Admin(t), site)

	store := ratestore.NewMemoryRateStore(time.Minute, 5*time.Minute, time.Hour)
	defer store.Close()
	for i, ja4 := range []string{"t13d1516h2_a_b", "t13d1516h\xff_a_b", "t13d1516h\x00_a_b"} {
		store.RecordRequest(netip.AddrFrom4([4]byte{203, 0, 113, byte(i)}), ja4, time.Now())
	}
	f := &Flusher{Store: store, SiteID: site, Writer: w, Interval: time.Hour}
	f.flushOnce(ctx, time.Time{}, time.Now())

	var stored int
	if err := w.pool.QueryRow(ctx,
		`SELECT count(*) FROM traffic_snapshots WHERE site_id = $1`, site).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != 3 {
		t.Errorf("%d of 3 visitors were written", stored)
	}
	if _, lost := w.Counters(); lost != 0 {
		t.Errorf("%d rows lost; BuildRows should have made them storable", lost)
	}
}
