//go:build integration

package beacon

import (
	"context"
	"testing"
)

// One event the database refuses does not take its batch with it.
//
// BuildRow makes every field storable, so the refused rows are built past
// it, with the two failures a value has caused here before: bytes that
// are not UTF-8, and an index entry over 2704 bytes - which PostgreSQL
// reports under a different error class (54, not 22).
func TestARefusedEventCostsOnlyItself(t *testing.T) {
	const site = "refused-event"
	w := newTestWriter(t, site, WriterConfig{})

	badText := testRow(site, "/bozuk")
	badText.Title = "a\xff"
	tooLong := testRow(site, "/uzun")
	tooLong.Campaign.Source = fourByteRunes(1, 400)
	tooLong.Campaign.Medium = fourByteRunes(2, 400)

	batch := []Row{testRow(site, "/bir"), badText, testRow(site, "/iki"), tooLong, testRow(site, "/uc")}
	w.flush(context.Background(), batch)

	if got := countRows(t, site); got != 3 {
		t.Errorf("%d of the 3 storable events are in the table", got)
	}
	if written, dropped := w.Counters(); written != 3 || dropped != 2 {
		t.Errorf("counters say %d written and %d dropped, want 3 and 2", written, dropped)
	}
}
