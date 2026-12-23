//go:build integration

// The chain, not the links.
//
// # Why this file exists
//
// Every piece of the update path had tests and worked. Claim had one,
// Fetch had one, Install had several. Nothing tested the sentence that
// joins them, so nothing noticed that the sentence had never been
// written: no process called Claim, and pressing the panel's button
// wrote a row that sat at "pending" forever.
//
// The failure had no error in it. It was not a crash, a refusal or a
// log line - it was waiting, indefinitely, which is the one outcome a
// customer cannot distinguish from "this is slow".
//
// *Her halkası test edilmiş bir zincir, test edilmiş bir zincir
// değildir.*

package relupdate

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/schemaver"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// runnerQueue opens the queue as both roles and takes its lock.
//
// Two pools, because the separation is the design: the panel's role
// asks and cannot answer, the upgrader's answers and cannot ask. A test
// that used one connection for both halves would run against a
// permission arrangement this project does not ship - and would go on
// passing if the policies were removed entirely.
//
// The first run of this file did exactly that, and the schema refused
// it. That refusal is the feature.
func runnerQueue(t *testing.T) (asks, answers *pgxpool.Pool) {
	t.Helper()
	answers = testdb.Pool(t, testdb.SchemaAdmin)
	asks = testdb.Pool(t, testdb.Panel)
	// Carrying a request out reads the schema version, and other suites
	// set that row to states their own tests need.
	testdb.Lock(t, answers, testdb.SchemaVersionLock)
	testdb.Lock(t, answers, testdb.ReleaseQueueLock)
	t.Cleanup(func() {
		// Swept by the role the DELETE policy names, which is the panel's.
		if _, err := asks.Exec(context.Background(),
			`DELETE FROM panel_release_requests`); err != nil {
			t.Errorf("sweeping the release queue: %v", err)
		}
	})
	return asks, answers
}

// TestAQueuedRequestIsActuallyCarriedOut is the headline, and the test
// whose absence was the defect.
//
// It asks the only question that matters about the whole path: press
// the button, and does anything happen. Everything below it is about
// what happens when something goes wrong; this one is about the
// ordinary case, which is the one that was broken.
func TestAQueuedRequestIsActuallyCarriedOut(t *testing.T) {
	asks, pool := runnerQueue(t)
	ctx := context.Background()

	src, version := servedPackage(t)
	// With its bin directory, as every machine the upgrader serves has
	// one: the services run from it. This fixture used to leave it out
	// and let Install create it, which is exactly how a wrong prefix
	// "succeeded" - see TestAWrongPrefixIsRefusedBeforeAnythingIsFetched.
	prefix := t.TempDir()
	if err := os.MkdirAll(filepath.Join(prefix, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := Ask(ctx, asks, Actor{Kind: "user", Label: "test"}, "", "v0.0.1", version); err != nil {
		t.Fatal(err)
	}

	runner := Runner{
		Pool:   pool,
		Source: src,
		Name:   "test-upgrader",
		Install: Installer{
			Prefix: prefix,
			// A verifier that accepts, because the package's binaries are
			// fixtures rather than real programs. What is under test here
			// is the chain; whether a binary runs is install_test.go's.
			Verify: func(context.Context, string) error { return nil },
		},
	}

	req, err := runner.RunOnce(ctx)
	if err != nil {
		t.Fatalf("the queued request was not carried out: %v", err)
	}
	if req == nil {
		t.Fatal("RunOnce reported nothing to do, with a request waiting in the queue. " +
			"That is the exact state this whole path was in before the runner existed")
	}

	// The row says it finished.
	latest, err := Latest(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if latest.State != StateSucceeded {
		t.Fatalf("the request ended in state %q: %s", latest.State, latest.ErrorChain)
	}
	if latest.InstalledVersion != version {
		t.Errorf("the row records %q as installed, want %q", latest.InstalledVersion, version)
	}

	// And the binaries are actually on disk, which is the half a row
	// cannot vouch for.
	if _, err := os.Stat(filepath.Join(prefix, "bin", "collector")); err != nil {
		t.Errorf("the request succeeded and no binary was installed: %v", err)
	}
}

// countedPackage serves a real, signed package and counts every request
// for it - the evidence that a refusal came before the download rather
// than after it.
func countedPackage(t *testing.T) (Source, string, *atomic.Int64) {
	t.Helper()
	priv, pub := keys(t)
	p := newPkg(t)
	p.signWith = priv
	body := p.build(t)
	var hits atomic.Int64
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return newSource(t, srv.URL, srv.Client(), pub), "v0.20.0", &hits
}

// TestAMachineThatCannotInstallRefusesBeforeAnythingIsFetched.
//
// The state of every systemd install where the operator has not opened
// the binary directory to the upgrader - which, until 2026-09-29, was
// every systemd install, because the step did not exist. Measured on a
// real systemd (nightly run 41): the request downloaded the package,
// verified it, and failed at the first write with "read-only file
// system", a sentence the customer at the page can do nothing with.
func TestAMachineThatCannotInstallRefusesBeforeAnythingIsFetched(t *testing.T) {
	asks, pool := runnerQueue(t)
	ctx := context.Background()

	src, version, hits := countedPackage(t)
	prefix := anInstallation(t, "the old one", "collector", "panel")
	bin := filepath.Join(prefix, "bin")
	readOnlyDir(t, bin)

	if _, err := Ask(ctx, asks, Actor{Kind: "user", Label: "test"}, "", "v0.0.1", version); err != nil {
		t.Fatal(err)
	}
	runner := Runner{Pool: pool, Source: src, Name: "test-upgrader",
		Install: Installer{Prefix: prefix, Verify: func(context.Context, string) error { return nil }}}
	_, err := runner.RunOnce(ctx)
	if !errors.Is(err, ErrNotEnabledHere) {
		t.Fatalf("a machine whose binary directory cannot be written ended with %v; "+
			"want ErrNotEnabledHere", err)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the package was requested %d time(s) before the refusal; the probe has "+
			"to come before the download, or every press of the button downloads a "+
			"package it can never install", n)
	}

	latest, err := Latest(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if latest.State != StateFailed || latest.RolledBack || latest.InstalledVersion != "" {
		t.Errorf("the row says state=%s rolled_back=%v installed=%q; want failed, false, nothing",
			latest.State, latest.RolledBack, latest.InstalledVersion)
	}
	// What the page shows, verbatim: the step, where it is written, and
	// that nothing happened.
	for _, want := range []string{"KURULUM.md", "13.5", "Nothing was downloaded or changed"} {
		if !strings.Contains(latest.ErrorChain, want) {
			t.Errorf("the row's reason does not say %q: %s", want, latest.ErrorChain)
		}
	}
	body, err := os.ReadFile(filepath.Join(bin, "collector"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "the old one") {
		t.Error("the binary changed on a machine that refused the install")
	}
}

// TestAWrongPrefixIsRefusedBeforeAnythingIsFetched.
//
// A prefix with no bin directory under it names a place nothing runs
// from. Install used to create the directory and succeed into it, and
// the page said the update was installed while every service went on
// running the old binaries somewhere else - the failure
// upgrader.example.toml warns about in words.
func TestAWrongPrefixIsRefusedBeforeAnythingIsFetched(t *testing.T) {
	asks, pool := runnerQueue(t)
	ctx := context.Background()

	src, version, hits := countedPackage(t)
	prefix := t.TempDir()

	if _, err := Ask(ctx, asks, Actor{Kind: "user", Label: "test"}, "", "v0.0.1", version); err != nil {
		t.Fatal(err)
	}
	runner := Runner{Pool: pool, Source: src, Name: "test-upgrader",
		Install: Installer{Prefix: prefix, Verify: func(context.Context, string) error { return nil }}}
	_, err := runner.RunOnce(ctx)
	if !errors.Is(err, ErrNoBinaryDirectory) {
		t.Fatalf("a prefix with no bin directory ended with %v; want ErrNoBinaryDirectory", err)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the package was requested %d time(s) for a prefix it could never be installed into", n)
	}
	if _, statErr := os.Stat(filepath.Join(prefix, "bin")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("the refused request still created the binary directory (%v)", statErr)
	}
}

// TestARequestOnADeploymentWithNoSourceFailsInsteadOfWaiting.
//
// The state that produced the original defect's symptom, and it has to
// end on the row rather than in silence: somebody is watching the page,
// and "nothing is configured" is the answer they need. A request left
// pending would additionally hold the one in-flight slot forever.
func TestARequestOnADeploymentWithNoSourceFailsInsteadOfWaiting(t *testing.T) {
	asks, pool := runnerQueue(t)
	ctx := context.Background()

	if _, err := Ask(ctx, asks, Actor{Kind: "user", Label: "test"}, "", "v0.0.1", "v9.9.9"); err != nil {
		t.Fatal(err)
	}

	runner := Runner{Pool: pool, Name: "test-upgrader"} // no source at all
	if _, err := runner.RunOnce(ctx); err == nil {
		t.Fatal("a request on a deployment with no release source reported success")
	}

	latest, err := Latest(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if latest.State != StateFailed {
		t.Errorf("the request is in state %q; it has to end failed, with a reason, or it "+
			"holds the one in-flight slot and every later request is refused as a "+
			"duplicate", latest.State)
	}
	if latest.ErrorChain == "" {
		t.Error("the row carries no reason, so the page has nothing to show")
	}
}

// TestAPackageThatDoesNotVerifyChangesNothingOnTheMachine.
//
// The claim the page makes in its own words - "çalışmazsa eskisi geri
// konur" - has a stronger version that holds earlier: a package that
// fails verification never reaches the install step at all, so there is
// nothing to put back.
func TestAPackageThatDoesNotVerifyChangesNothingOnTheMachine(t *testing.T) {
	asks, pool := runnerQueue(t)
	ctx := context.Background()

	src, version := servedPackage(t)
	// A different key: the package is real and signed, and this source
	// checks it against somebody else's public key.
	_, other := keys(t)
	src.PublicKey = other

	prefix := t.TempDir()
	if err := os.MkdirAll(filepath.Join(prefix, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(prefix, "bin", "collector")
	if err := os.WriteFile(existing, []byte("the one that was already here"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := Ask(ctx, asks, Actor{Kind: "user", Label: "test"}, "", "v0.0.1", version); err != nil {
		t.Fatal(err)
	}

	runner := Runner{Pool: pool, Source: src, Name: "test-upgrader",
		Install: Installer{Prefix: prefix, Verify: func(context.Context, string) error { return nil }}}
	if _, err := runner.RunOnce(ctx); err == nil {
		t.Fatal("a package signed by the wrong key was installed")
	}

	body, err := os.ReadFile(existing)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "the one that was already here" {
		t.Error("the binary on disk changed even though the package did not verify")
	}

	latest, err := Latest(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if latest.RolledBack {
		t.Error("the row says it rolled back. Nothing was replaced, so there was nothing " +
			"to roll back - and telling an operator otherwise sends them looking for " +
			"a restore that never happened")
	}
}

// TestAClaimNobodyFinishedIsTakenBack.
//
// One in-flight slot for the whole deployment means an upgrader that
// died mid-request blocks every later one, not just its own.
func TestAClaimNobodyFinishedIsTakenBack(t *testing.T) {
	asks, pool := runnerQueue(t)
	ctx := context.Background()

	src, version := servedPackage(t)
	if _, err := Ask(ctx, asks, Actor{Kind: "user", Label: "test"}, "", "v0.0.1", version); err != nil {
		t.Fatal(err)
	}
	// Claimed and then abandoned, older than the stale age.
	if _, err := Claim(ctx, pool, "an-upgrader-that-died"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE panel_release_requests SET claimed_at = now() - $1::interval WHERE state = 'running'`,
		"1 hour"); err != nil {
		t.Fatal(err)
	}

	runner := Runner{Pool: pool, Source: src, Name: "test-upgrader",
		Install: Installer{Prefix: t.TempDir(),
			Verify: func(context.Context, string) error { return nil }}}

	// The abandoned row is expired, so this pass finds nothing waiting -
	// which is correct: the request failed, and the customer presses the
	// button again rather than having an install start an hour later
	// without anybody watching.
	_, err := runner.RunOnce(ctx)
	if err != nil && !errors.Is(err, ErrNothingToDo) {
		t.Fatalf("the pass failed for an unexpected reason: %v", err)
	}

	latest, err := Latest(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if latest.State == StateRunning {
		t.Error("the abandoned claim is still running, so the one in-flight slot is held " +
			"and no later request can be queued")
	}

	// And a new request can now be made, which is the property that
	// actually matters to somebody at the page.
	if _, err := Ask(ctx, asks, Actor{Kind: "user", Label: "test"}, "", "v0.0.1", version); err != nil {
		t.Fatalf("a new request was refused after a stale claim was expired: %v", err)
	}
}

// TestAReleaseThatDoesNotComeBackIsPutBackAutomatically is the escape,
// end to end.
//
// The only test in this repository where the *desired* outcome is a
// failed update. Everything up to the restart works: the package is
// ours, the files copy, each binary runs. What is broken is the thing
// no verification before the restart can see - the services do not come
// back - and the machine has to notice that by itself and undo it.
func TestAReleaseThatDoesNotComeBackIsPutBackAutomatically(t *testing.T) {
	asks, pool := runnerQueue(t)
	ctx := context.Background()

	src, version := servedPackage(t)
	prefix := t.TempDir()
	binDir := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// The version that is running, so there is something to put back.
	for _, name := range []string{"collector", "beacon", "analytics-api", "panel"} {
		if err := os.WriteFile(filepath.Join(binDir, name), []byte("the old "+name), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := Ask(ctx, asks, Actor{Kind: "user", Label: "test"}, "", "v0.0.1", version); err != nil {
		t.Fatal(err)
	}

	// A restarter that is installed and does nothing: the doorbell rings
	// into an empty room. That is exactly what a service which restarts
	// and then dies looks like from here - no fresh heartbeat.
	bell, _ := doorbellIn(t, pool)
	// They were running until the restart.
	allBeat(t)
	// Nothing will report, so the whole window is spent waiting for rows
	// that never arrive. The answer cannot change by waiting longer.
	nothingIsComing(&bell)
	runner := Runner{
		Pool: pool, Source: src, Name: "test-upgrader", Restart: bell,
		Install: Installer{Prefix: prefix,
			Verify: func(context.Context, string) error { return nil }},
	}

	if _, err := runner.RunOnce(ctx); err == nil {
		t.Fatal("a release whose services never reported back was recorded as a success")
	}

	// The old binaries are back.
	body, err := os.ReadFile(filepath.Join(binDir, "collector"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "the old collector" {
		t.Errorf("the collector on disk is %q; the previous one was not put back", body)
	}

	// And the row says so, in those words, because the page shows it.
	latest, err := Latest(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if latest.State != StateFailed {
		t.Errorf("the request is in state %q", latest.State)
	}
	if !latest.RolledBack {
		t.Error("the row does not record that it rolled back, so the page cannot tell " +
			"somebody their machine is running the version it was running before")
	}
	if !strings.Contains(latest.ErrorChain, "collector") {
		t.Errorf("the reason does not name which service failed to come back: %q",
			latest.ErrorChain)
	}
}

// TestAReleaseThatComesBackKeepsRunningAndDropsTheCheckpoint.
//
// The positive half, and the one that makes the test above mean
// something: a runner that rolled back unconditionally would pass it.
//
// It also asserts the checkpoint is removed, which is the only place in
// this design where evidence is deliberately destroyed - and it happens
// exactly once the services have reported, never on the strength of
// "the install returned nil".
func TestAReleaseThatComesBackKeepsRunningAndDropsTheCheckpoint(t *testing.T) {
	asks, pool := runnerQueue(t)
	ctx := context.Background()

	src, version := servedPackage(t)
	prefix := t.TempDir()
	binDir := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "collector"), []byte("the old collector"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := Ask(ctx, asks, Actor{Kind: "user", Label: "test"}, "", "v0.0.1", version); err != nil {
		t.Fatal(err)
	}

	bell, _ := doorbellIn(t, pool)
	// This machine's clock, an hour ahead of the database's.
	//
	// It must not matter. beat_at is written by the database, so the
	// moment the restart was asked for has to be read from the same
	// clock; when it was read from this one, an upgrader whose host ran
	// fast rolled back every healthy release, and one whose host ran
	// slow kept every broken one. Neither would look like a clock
	// problem to whoever had to explain it.
	bell.Now = func() time.Time { return time.Now().Add(time.Hour) }
	// Every service reports back shortly after the doorbell rings, which
	// is what a healthy restart looks like: the heartbeat reporter writes
	// on start rather than after its first tick.
	go func() {
		time.Sleep(150 * time.Millisecond)
		allBeat(t)
	}()

	runner := Runner{
		Pool: pool, Source: src, Name: "test-upgrader", Restart: bell,
		Install: Installer{Prefix: prefix,
			Verify: func(context.Context, string) error { return nil }},
	}
	if _, err := runner.RunOnce(ctx); err != nil {
		t.Fatalf("a release whose services came back was reported as a failure: %v", err)
	}

	body, err := os.ReadFile(filepath.Join(binDir, "collector"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) == "the old collector" {
		t.Error("the previous binary was put back even though every service reported")
	}

	// The checkpoint is gone.
	entries, err := os.ReadDir(binDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".previous-") {
			t.Errorf("the checkpoint %s survived a successful update. Kept forever, one "+
				"accumulates per release", e.Name())
		}
	}
}

// servedPackage builds a signed package, serves it, and returns the
// source that reads it plus the version it carries.
//
// Built on fetch_test.go's fixtures rather than a second set: a helper
// that produced a package the real fetcher would not accept would make
// every test above pass against a shape this project never ships.
func servedPackage(t *testing.T) (Source, string) {
	t.Helper()
	priv, pub := keys(t)
	p := newPkg(t)
	p.signWith = priv
	base, client := serve(t, p.build(t))
	return newSource(t, base, client, pub), "v0.20.0"
}

// TestAPackageThatNeedsAnotherSchemaBringsItFirst is the update every
// release with a schema change is, and the one the button could not make:
// the new binaries refuse a database without their columns, so they were
// swapped in, did not come back, and were rolled back - or, with no
// restarter, stopped the services at the next restart.
//
// Two packages against one database: one carrying the schema the database
// already has, and one a version ahead.
func TestAPackageThatNeedsAnotherSchemaBringsItFirst(t *testing.T) {
	asks, pool := runnerQueue(t)
	ctx := context.Background()

	const needs = "f00d"
	for _, c := range []struct {
		name     string
		upgrader func(onApply string) string
		// applyExits is what the package's upgrader answers when it is
		// asked to apply its schema.
		applyExits int
		applies    bool
		installs   bool
		// panel is what the package's panel answers when it is run.
		panel int
	}{
		{"the schema it carries is the database's", func(do string) string {
			return upgraderCarrying(schemaver.Version, schemaver.Fingerprint, do)
		}, 0, false, true, 0},
		{"one version ahead", func(do string) string {
			return upgraderCarrying(schemaver.Version+1, needs, do)
		}, 0, true, true, 0},
		{"one version ahead, and the schema cannot be applied", func(do string) string {
			return upgraderCarrying(schemaver.Version+1, needs, do)
		}, 1, true, false, 0},
		{"one version ahead, and a binary that does not run here", func(do string) string {
			return upgraderCarrying(schemaver.Version+1, needs, do)
		}, 0, false, false, 1},
		// Going back: older binaries run on a newer schema, so there is
		// nothing to apply and nothing to refuse.
		{"one version behind", func(do string) string {
			return upgraderCarrying(schemaver.Version-1, needs, do)
		}, 0, false, true, 0},
		{"its upgrader does not say which schema it carries", func(string) string {
			return "#!/bin/sh\necho upgrader\n"
		}, 0, false, false, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			prefix := t.TempDir()
			installed := filepath.Join(prefix, "bin", "collector")
			writeBinary(t, filepath.Dir(installed), "collector", "old", 0)
			before := run(t, installed)

			// What the package's upgrader saw when it was asked: the
			// arguments, and the collector that was installed then.
			seen := filepath.Join(t.TempDir(), "seen")
			do := fmt.Sprintf(`echo "$@" > %[1]s; cat %[2]s >> %[1]s; echo "tables were busy"; (exit %[3]d)`,
				seen, installed, c.applyExits)

			priv, pub := keys(t)
			p := newPkg(t)
			p.signWith = priv
			p.files["bin/upgrader"] = c.upgrader(do)
			p.files["bin/panel"] = fmt.Sprintf("#!/bin/sh\nexit %d\n", c.panel)
			base, client := serve(t, p.build(t))

			if _, err := Ask(ctx, asks, Actor{Kind: "user", Label: "test"}, "", "v0.0.1", "v0.20.0"); err != nil {
				t.Fatal(err)
			}
			runner := Runner{
				Pool: pool, Source: newSource(t, base, client, pub), Name: "test-upgrader",
				Install: Installer{Prefix: prefix}, ConfigPath: "/etc/x/upgrader.toml",
				Restart: Doorbell{Dir: filepath.Join(t.TempDir(), "no-restarter")},
			}
			_, runErr := runner.RunOnce(ctx)

			call, err := os.ReadFile(seen)
			if applied := err == nil; applied != c.applies {
				t.Fatalf("the package's upgrader was asked to apply its schema: %v, want %v (%v)",
					applied, c.applies, runErr)
			}
			if c.applies {
				args, collector, _ := strings.Cut(string(call), "\n")
				if args != "-config /etc/x/upgrader.toml -apply-schema" {
					t.Errorf("the package's upgrader was run with %q", args)
				}
				if collector != before {
					t.Error("the binaries were replaced before the schema was applied: a service " +
						"restarted in between would have refused to start")
				}
			}

			if got := run(t, installed) != before; got != c.installs {
				t.Errorf("the collector was replaced: %v, want %v (%v)", got, c.installs, runErr)
			}
			if (runErr == nil) != c.installs {
				t.Errorf("the update ended with %v", runErr)
			}
			if c.installs {
				return
			}
			// The row is all the person at the page has, so it has to
			// say what happened, that nothing was replaced, and what to
			// do instead.
			latest, err := Latest(ctx, pool)
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"no binary was replaced", "KURULUM.md", "Elle kurulum: dört adım"}
			if c.applies {
				want = append(want, "tables were busy")
			}
			if c.panel != 0 {
				want = []string{"nothing was replaced", "panel (exit status 1)"}
			}
			for _, w := range want {
				if !strings.Contains(latest.ErrorChain, w) {
					t.Errorf("the row does not say %q: %s", w, latest.ErrorChain)
				}
			}
		})
	}
}
