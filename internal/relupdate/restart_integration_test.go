//go:build integration

// The escape: what happens when the new version does not come back.
//
// This is the path with the least testing in any system, because it
// runs only when something else has already gone wrong. It is also the
// path whose failure costs the customer's website, so it gets the
// tests the happy path does not need.

package relupdate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// beat writes a heartbeat row for one service, as that service, at the
// database's clock.
//
// Written through the service's own role rather than as an
// administrator, because the row-level policy on service_heartbeat
// checks the connected role: a fixture that inserted as a superuser
// would prove the reader works against rows production cannot produce.
//
// # And timed by now(), not by a value this test picked
//
// The same argument, one layer down. The real reporter writes
// `beat_at = now()`; a fixture that chose the timestamp could write one
// production never produces, and the first version of this file wrote
// them a second into the *future*.
//
// That is not a tidiness point. Every test in this package shares one
// database, and a row dated a second from now looks, to whatever runs
// next, exactly like a service that has just come back. It is how
// TestAReleaseThatDoesNotComeBackIsPutBackAutomatically was made to
// pass while the escape it tests did nothing at all: the services in
// that test never reported, and four rows left behind by the test
// before it said they had.
//
// So the fixture writes what a service writes, and the tests get the
// before and after they need by *ordering* rather than by arithmetic:
// beat before Since for a stale row, after it for a fresh one.
//
// The first row a process writes: it has just started. The ones after it
// carry the same started_at, which waitingfor_test.go has.
func beat(t *testing.T, role string) {
	t.Helper()
	pool := testdb.Pool(t, role)
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO service_heartbeat (service, version, started_at, beat_at, counters)
		VALUES (current_user, 'test', now(), now(), '{}'::jsonb)
		ON CONFLICT (service) DO UPDATE SET started_at = now(), beat_at = now()`); err != nil {
		t.Fatalf("writing a heartbeat as %s: %v", role, err)
	}
}

// allBeat makes every watched service report now.
func allBeat(t *testing.T) {
	t.Helper()
	for _, role := range []string{testdb.Collector, testdb.Beacon, testdb.Reader, testdb.Panel} {
		beat(t, role)
	}
}

// clockOf reads the database's clock, failing the test rather than
// returning an error nobody checks.
func clockOf(t *testing.T, d Doorbell) time.Time {
	t.Helper()
	at, err := d.Since(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// nothingIsComing shortens the wait for the tests whose answer cannot
// change by waiting.
//
// Those tests write no heartbeat for the services they expect to be
// missing, so the full window would buy three seconds of sleep per test
// and no additional evidence. The tests where waiting *is* the point -
// the runner's, where a goroutine reports partway through - keep the
// real window.
func nothingIsComing(d *Doorbell) { d.Window = 200 * time.Millisecond }

// doorbellIn is a doorbell wired to a temporary directory, with the
// product's own health window.
//
// # The window is HealthWindow, not a smaller number of its own
//
// It was three seconds, a tenth of the product's thirty, and that is
// what made TestAReleaseThatComesBackKeepsRunningAndDropsTheCheckpoint
// fail on CI (run 34423937265, 2026-09-10): a goroutine that sleeps
// 150ms and then opens four connections lost a race with a three-second
// deadline on a runner executing the whole integration suite under
// -race.
//
// HealthWindow's own comment says why it is thirty seconds: "The margin
// is for a machine under load and a database that has just had four
// clients reconnect at once." The fixture had removed precisely that
// margin and then met precisely that machine.
//
// Nothing is bought by shortening it here. The window is only ever spent
// when services do *not* report, and the tests about that case say so
// with nothingIsComing.
func doorbellIn(t *testing.T, pool *pgxpool.Pool) (Doorbell, string) {
	t.Helper()
	// Every test that asks "who reported after the restart" starts here,
	// and the answer is only this test's if nobody else writes a service's
	// row meanwhile - internal/panel/web's health tests write the
	// collector's, fresh. So the lock is taken where the question starts,
	// not only where this package beats: a test that trusts an absence is
	// a party to the row as much as one that writes it.
	//
	// Only with a pool: the tests that exercise the file alone pass nil,
	// read no heartbeat, and have no connection to lock on.
	if pool != nil {
		testdb.Lock(t, pool, testdb.HeartbeatLock)
	}
	dir := t.TempDir()
	return Doorbell{
		Dir:    dir,
		Pool:   pool,
		Window: HealthWindow,
		Poll:   50 * time.Millisecond,
	}, dir
}

// TestNoRestarterMeansNoRestartAndNoFailure.
//
// The default, and it has to stay boring: a deployment that never
// installed the units updates exactly as it did before, and the absence
// is not reported as a fault.
func TestNoRestarterMeansNoRestartAndNoFailure(t *testing.T) {
	d := Doorbell{Dir: filepath.Join(t.TempDir(), "not-created")}
	if d.Configured() {
		t.Fatal("a directory that does not exist was reported as a configured restarter")
	}
	if err := d.Ring(); err == nil {
		t.Error("ringing a doorbell nobody installed reported success")
	} else if !strings.Contains(err.Error(), "restart") {
		t.Errorf("the refusal does not say what is missing: %v", err)
	}
}

// TestTheRequestCarriesNothing.
//
// The whole security argument for this channel. A request naming units,
// paths or a version would be a request choosing what root runs; this
// one is a doorbell, and the test asserts the file is empty rather than
// trusting the code to keep writing nothing into it.
func TestTheRequestCarriesNothing(t *testing.T) {
	d, dir := doorbellIn(t, nil)
	if err := d.Ring(); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(dir, DoorbellName))
	if err != nil {
		t.Fatal(err)
	}
	if len(body) != 0 {
		t.Errorf("the request carries %d bytes (%q). Every field in a request is a "+
			"permission granted to whoever writes it, and this one is triggered by the "+
			"component that fetches archives off the network", len(body), body)
	}
}

// TestRingingTwiceRewritesTheSameFile.
//
// The .path unit fires on modification. A second request that left the
// file untouched would not fire, and the rollback's own restart - the
// second ring - is exactly that case.
func TestRingingTwiceRewritesTheSameFile(t *testing.T) {
	d, dir := doorbellIn(t, nil)
	if err := d.Ring(); err != nil {
		t.Fatal(err)
	}
	first, err := os.Stat(filepath.Join(dir, DoorbellName))
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if err := d.Ring(); err != nil {
		t.Fatal(err)
	}
	second, err := os.Stat(filepath.Join(dir, DoorbellName))
	if err != nil {
		t.Fatal(err)
	}
	if !second.ModTime().After(first.ModTime()) {
		t.Error("the second request did not change the file's modification time, so a " +
			"unit watching for modification would not fire - and the second ring is the " +
			"one that starts the services again after a rollback")
	}
}

// TestEveryServiceHasToReportBackNotJustOne.
//
// The check that would otherwise be satisfied by the panel alone, which
// is the service least likely to be broken by a collector's bad release
// and the one most likely to answer first.
func TestEveryServiceHasToReportBackNotJustOne(t *testing.T) {
	pool := testdb.Pool(t, testdb.SchemaAdmin)
	d, _ := doorbellIn(t, pool)
	nothingIsComing(&d)
	ctx := context.Background()

	allBeat(t)
	since := clockOf(t, d)
	// Only the panel comes back.
	beat(t, testdb.Panel)

	missing, err := d.Healthy(ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) == 0 {
		t.Fatal("one service reporting back was accepted as all of them")
	}
	for _, want := range []string{"collector", "beacon_writer", "analytics_reader"} {
		found := false
		for _, m := range missing {
			if m == want {
				found = true
			}
		}
		if !found {
			t.Errorf("%s did not report and is not in the missing list %v", want, missing)
		}
	}
}

// TestAStaleHeartbeatIsNotAServiceComingBack.
//
// The subtle one, and the reason Healthy compares against a time rather
// than asking whether a row exists. Every service has a row from before
// the restart; a check that looked for presence would pass instantly and
// always, and the rollback would never fire.
func TestAStaleHeartbeatIsNotAServiceComingBack(t *testing.T) {
	pool := testdb.Pool(t, testdb.SchemaAdmin)
	d, _ := doorbellIn(t, pool)
	nothingIsComing(&d)
	ctx := context.Background()

	// Rows exist, all of them - and then the restart is asked for. The
	// order is the whole fixture: nothing here backdates anything, the
	// rows are simply older than the question.
	allBeat(t)
	since := clockOf(t, d)

	missing, err := d.Healthy(ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != len(HealthServices) {
		t.Errorf("with every row written before the restart, %d of %d services were "+
			"treated as having come back. A row that was already there is not evidence "+
			"of a restart", len(HealthServices)-len(missing), len(HealthServices))
	}
}

// TestEveryServiceReportingIsAccepted is the positive case, so the two
// above cannot be satisfied by a check that always says "missing".
func TestEveryServiceReportingIsAccepted(t *testing.T) {
	pool := testdb.Pool(t, testdb.SchemaAdmin)
	d, _ := doorbellIn(t, pool)
	ctx := context.Background()

	since := clockOf(t, d)
	allBeat(t)

	missing, err := d.Healthy(ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) > 0 {
		t.Errorf("every service reported back and %v were still called missing", missing)
	}
}

// TestAServiceThisDeploymentDoesNotRunIsNotWaitedFor: a collector and a
// panel, with no beacon and no read API. The restart used to wait for all
// four, so this deployment's every update was undone after thirty seconds.
//
// And with nothing running at all there is no evidence either way, which
// is its own answer: neither "everything came back" nor a list of names.
func TestAServiceThisDeploymentDoesNotRunIsNotWaitedFor(t *testing.T) {
	pool := testdb.Pool(t, testdb.SchemaAdmin)
	d, _ := doorbellIn(t, pool)
	nothingIsComing(&d)
	ctx := context.Background()
	none := func() {
		if _, err := testdb.Admin(t).Exec(ctx, `DELETE FROM service_heartbeat`); err != nil {
			t.Fatal(err)
		}
	}

	none()
	beat(t, testdb.Collector)
	beat(t, testdb.Panel)
	since := clockOf(t, d)
	if missing, err := d.Healthy(ctx, since); err != nil || strings.Join(missing, ",") != "collector,panel_user" {
		t.Errorf("before they are back, missing is %v (%v)", missing, err)
	}
	beat(t, testdb.Collector)
	beat(t, testdb.Panel)
	if missing, err := d.Healthy(ctx, since); err != nil || len(missing) > 0 {
		t.Errorf("both services of this deployment are back and %v is missing (%v)", missing, err)
	}

	none()
	if missing, err := d.Healthy(ctx, clockOf(t, d)); !errors.Is(err, ErrNothingWasRunning) {
		t.Errorf("with no service running the answer is %v, %v", missing, err)
	}
}

// TestTheRestartIsTimedByTheDatabaseClockNotThisMachines.
//
// beat_at is written by the database - the heartbeat's INSERT says
// now() - and the moment the restart was asked for used to be read from
// the upgrader's own clock. Two clocks, one comparison, and what that
// comparison decides is whether to undo a release.
//
// The test runs the local clock an hour fast, which is the direction
// that used to roll back healthy releases: every service reports, every
// row is dated an hour before the restart, and the escape fires on a
// version that was fine. An hour slow is the other failure and needs no
// second test - it is the same single comparison.
//
// The skew has to be invisible. Nothing in the decision may come from
// this machine's clock.
func TestTheRestartIsTimedByTheDatabaseClockNotThisMachines(t *testing.T) {
	pool := testdb.Pool(t, testdb.SchemaAdmin)
	d, _ := doorbellIn(t, pool)
	// A skewed clock that still runs, so Healthy's own deadline still
	// arrives; a frozen one would test something else.
	d.Now = func() time.Time { return time.Now().Add(time.Hour) }
	ctx := context.Background()

	since := clockOf(t, d)
	allBeat(t)

	missing, err := d.Healthy(ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) > 0 {
		t.Errorf("with this machine's clock an hour ahead of the database's, %v were "+
			"reported as not having come back. They did come back. A release is rolled "+
			"back on the strength of this answer, so a wrong clock here uninstalls "+
			"working software", missing)
	}
}

// TestTheCheckpointIsRestoredByteForByte.
//
// The escape's own mechanism. Copied rather than renamed, so a restore
// that fails halfway can be run again - which the test asserts by
// running it twice.
func TestTheCheckpointIsRestoredByteForByte(t *testing.T) {
	prefix := t.TempDir()
	binDir := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	previous := filepath.Join(binDir, ".previous-test")
	if err := os.MkdirAll(previous, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(previous, "collector"), []byte("the old one"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "collector"), []byte("the new one"), 0o755); err != nil {
		t.Fatal(err)
	}

	in := Installer{Prefix: prefix}
	for attempt := 1; attempt <= 2; attempt++ {
		if err := in.Restore(previous); err != nil {
			t.Fatalf("attempt %d: %v", attempt, err)
		}
		body, err := os.ReadFile(filepath.Join(binDir, "collector"))
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != "the old one" {
			t.Fatalf("attempt %d: the binary is %q", attempt, body)
		}
		// And the file is still executable, or nothing installed runs.
		info, err := os.Stat(filepath.Join(binDir, "collector"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("attempt %d: restored as %v, which systemd cannot execute",
				attempt, info.Mode().Perm())
		}
	}
}

// TestAnEmptyCheckpointSaysSoRatherThanReportingSuccess.
//
// A release that only *added* binaries leaves an empty checkpoint.
// Restoring it does nothing, and a nil error there would tell an
// operator their rollback worked.
func TestAnEmptyCheckpointSaysSoRatherThanReportingSuccess(t *testing.T) {
	prefix := t.TempDir()
	previous := filepath.Join(prefix, "bin", ".previous-empty")
	if err := os.MkdirAll(previous, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := (Installer{Prefix: prefix}).Restore(previous); err == nil {
		t.Error("restoring an empty checkpoint reported success. Nothing was put back, " +
			"and an operator told otherwise stops looking")
	}
}

// When Forget may be called is the runner's, and is asserted in
// runner_integration_test.go; here it is the narrow claim that it removes
// the directory and tolerates being handed nothing.
func TestForgetRemovesTheCheckpointAndToleratesNothing(t *testing.T) {
	in := Installer{Prefix: t.TempDir()}
	if err := in.Forget(""); err != nil {
		t.Errorf("forgetting no checkpoint reported an error: %v", err)
	}
	dir := filepath.Join(t.TempDir(), ".previous-x")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := in.Forget(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("the checkpoint is still there")
	}
}
