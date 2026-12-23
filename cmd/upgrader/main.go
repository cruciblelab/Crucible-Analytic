// Command upgrader applies schema migrations the panel has asked for.
//
// # Why this is a sixth binary
//
// The other five each hold exactly the database rights their job needs,
// and none of them may run DDL. That is not an omission - B6 and H5
// established it, and release/sql/grants.sql contains no ALTER, no
// CREATE and no OWNER for any service role. An upgrade button that
// migrated the database from inside the panel would have to undo it.
//
// So the panel writes a row saying what it wants, and this reads the
// row, applies the schema, and writes back what happened. It is the only
// component in the deployment with the authority, it runs as its own
// user against its own configuration file, and the file it reads is the
// only one carrying a DSN that can change the shape of the database.
//
// # Why a timer and not a daemon
//
// Nothing to serve and nothing to keep warm. systemd runs it, it looks
// once, and it exits - so a machine at rest has no process holding a
// connection with DDL rights open, and a crash mid-migration is a unit
// that failed rather than a service in an unknown state. The stale-claim
// release in internal/applier is what recovers the row afterwards.
//
// Run with -once to do a single pass, which is what the timer uses, or
// with no flag to poll on the configured interval, which is what the
// Docker entry point uses where there is no timer. -restore does neither:
// it puts a backup file into the side database and exits.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/applier"
	"github.com/cruciblelab/crucible-analytic/internal/backup"
	"github.com/cruciblelab/crucible-analytic/internal/buildinfo"
	"github.com/cruciblelab/crucible-analytic/internal/logging"
	"github.com/cruciblelab/crucible-analytic/internal/logsink"
	"github.com/cruciblelab/crucible-analytic/internal/relupdate"
	"github.com/cruciblelab/crucible-analytic/internal/resources"
	"github.com/cruciblelab/crucible-analytic/internal/schemafiles"
	"github.com/cruciblelab/crucible-analytic/internal/schemaver"
	"github.com/cruciblelab/crucible-analytic/internal/upgrade"
)

// version is set at build time; see release/build.sh.
var version = ""

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(logger)

	configPath := flag.String("config", "upgrader.toml", "path to the TOML config file")
	once := flag.Bool("once", false, "check for a request, act on it, and exit")
	showVersion := flag.Bool("version", false, "print the build version and exit")
	schemaVersion := flag.Bool("schema-version", false,
		"print the schema version and fingerprint this build carries, then exit")
	applySchema := flag.Bool("apply-schema", false,
		"bring the database to the schema this build carries, backup first, then exit")
	restoreFile := flag.String("restore", "",
		"put this backup file into the empty database [backup] restore_dsn names, then exit")
	flag.Parse()

	if *showVersion {
		// buildinfo.Print, like the other five. This printed a bare
		// version string until it was measured against them: support's
		// first question is which process, and a line that answers only
		// "which build" is the defect G2 fixed for four binaries and
		// this one reintroduced as a sixth.
		buildinfo.Print(os.Stdout, "upgrader", version)
		return
	}
	if *schemaVersion {
		// The same two lines the panel prints, so an operator comparing a
		// panel and an upgrader that disagree can see it in one glance -
		// which is exactly the situation that makes the applier refuse.
		fmt.Printf("version %d\nfingerprint %s\n", schemaver.Version, schemaver.Fingerprint)
		return
	}

	cfg, err := applier.Load(*configPath)
	if err != nil {
		logger.Error("upgrader: config", "err", err)
		os.Exit(1)
	}

	treeLogger, logControls, closeLogs, err := logging.Setup("upgrader", cfg.Logging)
	if err != nil {
		logger.Error("upgrader: logging setup failed", "err", err)
		os.Exit(1)
	}
	defer closeLogs()
	logger = treeLogger
	slog.SetDefault(logger)

	// The memory ceiling this process lives under, handed to the
	// runtime before anything large is loaded - and after the log tree
	// exists, so the line saying what it found lands where the
	// operator reads, not only on stderr. See internal/resources.
	resources.Apply(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := resources.Open(ctx, cfg.SchemaAdminDSN)
	if err != nil {
		logger.Error("upgrader: database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		logger.Error("upgrader: database unreachable", "err", err,
			"hint", "schema_admin_dsn must name the fifth role; install.sh creates it")
		os.Exit(1)
	}

	// The panel's copy of this component's log lines. An upgrade is the
	// one operation a customer watches a page for, so the lines it
	// produces have to reach the page rather than only a file the
	// customer cannot read.
	// Monitoring writes through its own small pool, not the one the
	// work uses: under load the heartbeat and the panel's log copy
	// queued behind the work they report on and dropped. Deferred
	// before the log sink's Close, so the sink drains into an open
	// pool. See resources.OpenMonitor.
	monitor, err := resources.OpenMonitor(ctx, cfg.SchemaAdminDSN)
	if err != nil {
		logger.Error("upgrader: monitoring pool", "err", err)
		os.Exit(1)
	}
	defer monitor.Close()

	logger, panelLog := logsink.Attach(logger, monitor, logControls)
	defer panelLog.Close()
	slog.SetDefault(logger)

	name, err := os.Hostname()
	if err != nil || name == "" {
		name = "upgrader"
	}
	a := &applier.Applier{Pool: pool, Logger: logger, Name: name}

	// The "is there a newer version" check rides on the same loop.
	//
	// Same process rather than a second timer unit, because it is the
	// same question of authority: this is the only component holding the
	// public key, so it is the only one that can turn "the server said
	// v0.21.0" into something a panel may show. See
	// internal/relupdate/manifest.go.
	//
	// Its own cadence, though. The loop below runs every thirty seconds
	// so a queued request is picked up while somebody is still looking
	// at the page; the release check is due every six hours, and Due
	// reads that from the recorded row rather than from a timer here -
	// so restarting the service does not re-check, and a machine that
	// restarts twenty times during a deployment still asks once.
	source := relupdate.Source{
		BaseURL:   cfg.Release.BaseURL,
		PublicKey: cfg.Release.Key(),
	}
	checker := relupdate.Checker{Pool: pool, Logger: logger, Source: source}

	// And the thing that actually carries a queued request out.
	//
	// Missing until now, and that is the defect this wiring closes: V2
	// wrote the queue, V3 fetched, V4 installed, V5 put a button on the
	// page - and nothing called Claim. Pressing the button wrote a row
	// no process ever read, so the page said "Sırada" indefinitely.
	//
	// Restart is left nil, deliberately. Replacing the files does not
	// replace the running processes: Linux keeps the open inode, so the
	// services go on serving the old binaries until something restarts
	// them. Granting this process that power is a deployment decision
	// with a real blast radius - a process that can restart services is
	// a process that can stop them - so it is granted in a file an
	// operator writes, or not at all. See internal/relupdate.Installer.
	runner := relupdate.Runner{
		Pool:   pool,
		Source: source,
		Logger: logger,
		Name:   name,
		Install: relupdate.Installer{
			Prefix: cfg.Release.InstallPrefix(),
		},
		ConfigPath: *configPath,
		// The restarter, if one is installed.
		//
		// Zero value when it is not, and Configured() reports that by
		// looking for the directory the units create - so a deployment
		// that never installed them behaves exactly as before: the
		// binaries are replaced and the page says a restart is needed.
		//
		// The upgrader gains no permission from this. It can create one
		// file in one directory; what happens next is decided by a unit
		// whose command root wrote. See internal/relupdate/restart.go.
		Restart: relupdate.Doorbell{Pool: pool},
	}

	// The backup runner, which empties the third queue.
	//
	// Its directory comes from this config file and never from a
	// request. Empty means this deployment does not take backups; a
	// request queued there fails with that sentence on its row rather
	// than waiting for an upgrader that will never be able to serve it.
	// Validate already refused a recipient it could not parse, so this
	// error cannot be reached from a config file that got this far. It
	// is checked rather than discarded because "cannot be reached" is a
	// property of today's call order, and the value it produces on the
	// error path - a zero Recipient - seals nothing.
	recipient, err := cfg.Backup.Parsed()
	if err != nil {
		logger.Error("upgrader: config", "err", err)
		os.Exit(1)
	}

	// The side database, when one is configured.
	//
	// Opened here rather than inside the runner so that a DSN that
	// cannot be parsed stops this process at startup, in front of the
	// operator who just wrote it, rather than at the moment somebody
	// presses restore. Nil when nothing is configured, which is the
	// state every deployment starts in.
	//
	// Not connected to yet: pgxpool.New is lazy, and a side database
	// that is down must not stop the upgrader from applying schema
	// upgrades. The restore itself reports it.
	var restorePool *pgxpool.Pool
	if cfg.Backup.RestoreDSN != "" {
		restorePool, err = resources.Open(ctx, cfg.Backup.RestoreDSN)
		if err != nil {
			logger.Error("upgrader: [backup] restore_dsn", "err", err)
			os.Exit(1)
		}
		defer restorePool.Close()
	}

	// A file from another machine, for the machine that replaces it.
	//
	// A flag rather than a row in the queue: the row names a backup in
	// this machine's catalogue, and a new machine has none. It is the
	// shell's and stays the shell's - the panel cannot name a path.
	//
	// Same target and same refusals as the button. Whoever has a shell
	// can destroy the live database without this; what they must not be
	// able to do is destroy it by mistyping a DSN.
	if *restoreFile != "" {
		if err := restoreFromShell(ctx, pool, restorePool, *restoreFile, os.Stdout, logger); err != nil {
			logger.Error("upgrader: the restore did not finish", "err", err)
			os.Exit(1)
		}
		return
	}

	backups := backup.Runner{
		Pool: pool,
		Dir:  cfg.Backup.Dir,
		// The side database and the schema to build in it. Both nil on
		// a deployment that has not configured one, and a queued
		// restore then fails with that sentence on the row.
		RestorePool: restorePool,
		Schema:      schemaFiles(),
		// Where the configuration is read from, derived from where this
		// process was told its own configuration is.
		//
		// Not a setting. A [backup] conf_dir would be one more line to
		// point at the wrong directory, and it would be a line that
		// decides which files a customer's button copies into an
		// encrypted archive. The upgrader reads its own config from
		// somewhere; that somewhere is the configuration directory, by
		// definition rather than by agreement.
		ConfDir:       filepath.Dir(*configPath),
		Recipient:     recipient,
		Name:          name,
		BinaryVersion: buildinfo.Version(version),
		SchemaVersion: schemaver.Version,
		// The age limit, zero on every deployment that has not set one.
		KeepDays: cfg.Backup.KeepDays,
		Logger:   logger,
	}

	// The copy taken before a schema upgrade, wired here rather than
	// inside the applier so both halves are in one place: what is
	// copied, and what a failure means.
	//
	// # Only the panel set
	//
	// The panel tables are what a schema upgrade touches and the ones
	// that cannot be rebuilt from anywhere: accounts, memberships,
	// settings, the audit log, the queues. The traffic tables are
	// gigabytes and a migration does not rewrite them, so including them
	// would turn a thirty-second upgrade into a wait long enough that
	// somebody kills it - and a backup nobody lets finish is not a
	// backup.
	//
	// The customer can still take a full one from the page whenever they
	// want, which is the difference between what this does automatically
	// and what they choose.
	// Said at startup, not at the first press.
	//
	// ProtectSystem=strict leaves a directory's mode and owner alone and
	// remounts the filesystem read-only underneath, so nothing short of
	// writing can tell. The version of this file without a
	// ReadWritePaths line made every backup on every systemd install
	// fail in front of the customer - and, once the schema upgrade
	// started taking one first, stopped upgrades as well.
	//
	// A warning rather than a refusal to start. This binary's first job
	// is applying schema upgrades, and a deployment whose backup
	// directory is wrong still needs that done; refusing to run at all
	// would turn a misconfigured extra into an outage.
	if err := backups.Writable(); err != nil {
		logger.Error("upgrader: backups are configured and the directory cannot be "+
			"written; the button will fail and schema upgrades will stop",
			"dir", cfg.Backup.Dir, "err", err)
	}

	//
	// A copy of the runner with a decorated logger, so every line the
	// automatic backup writes says why it happened. Runner is a value,
	// so this is one statement and shares nothing with the queued one.
	beforeUpgrade := backups
	beforeUpgrade.Logger = logger.With("reason", "upgrade")
	a.BackupFirst = func(ctx context.Context) (*int64, error) {
		return beforeUpgrade.Take(ctx, []string{backup.SetPanel})
	}

	a.BackupOptional = backupOptional

	if *applySchema {
		// Ten minutes for the backup and the wait for busy tables, inside
		// the fifteen the upgrader that runs this allows (relupdate).
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		if err := a.ApplyOwn(ctx); err != nil {
			logger.Error("upgrader: the schema was not applied", "err", err)
			// And on stdout, which is what the upgrader that ran this
			// puts on the request's row.
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Printf("the database is at schema version %d\n", schemaver.Version)
		return
	}

	// The log tree's ages, from this process's own file (W4a): the pass
	// logging.Setup used to make at startup, made here instead. Under
	// the timer this is every run; the loop below keeps it hourly.
	logging.KeepFileOnce(logControls, logger)

	if *once {
		if err := runOnce(ctx, a, checker, runner, backups, logger); err != nil {
			os.Exit(1)
		}
		return
	}

	logger.Info("upgrader: watching for requests", "interval", cfg.Interval())
	// Running as a loop rather than under the timer, so this process may
	// live for months: its log tree is kept hourly with its own file's
	// numbers (W4a). Under the timer each run's startup pass does it.
	go logging.KeepFile(ctx, logControls, logger)
	ticker := time.NewTicker(cfg.Interval())
	defer ticker.Stop()
	_ = runOnce(ctx, a, checker, runner, backups, logger)
	for {
		select {
		case <-ctx.Done():
			logger.Info("upgrader: stopping")
			return
		case <-ticker.C:
			_ = runOnce(ctx, a, checker, runner, backups, logger)
		}
	}
}

// restoreFromShell is -restore: one file into the side database, and
// what came back on the screen of whoever ran it.
func restoreFromShell(ctx context.Context, live, target *pgxpool.Pool, path string,
	out io.Writer, logger *slog.Logger) error {

	report, err := backup.RestoreInto(ctx, live, target, path, schemaFiles(), logger)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "restored %d rows into %s in %s\n",
		report.Rows(), report.Database, report.Took.Round(time.Second))
	for _, t := range report.Tables {
		fmt.Fprintf(out, "  %-24s %d\n", t.Table, t.Rows)
	}
	fmt.Fprintf(out, "nothing reads %s yet; KURULUM.md, \"Yeni makineye taşıma\", has the swap\n",
		report.Database)
	return nil
}

// runOnce does one pass and reports whether it failed.
//
// "Nothing waiting" is not a failure and says nothing: it is what almost
// every run reports, and a line each time would bury the runs that
// matter under a log of runs that did not.
func runOnce(ctx context.Context, a *applier.Applier, checker relupdate.Checker,
	runner relupdate.Runner, backups backup.Runner, logger *slog.Logger) error {

	// The check first, and its failure does not stop the pass.
	//
	// They are independent jobs sharing a tick: a release host that is
	// down must not stop a queued schema upgrade from being applied,
	// and the upgrade is the one somebody is waiting on. RunOnce has
	// already recorded and logged whatever went wrong.
	_ = checker.RunOnce(ctx)

	// The release, before the schema queue. A package that needs a newer
	// schema applies it itself before its binaries go in
	// (relupdate.Runner), so this order decides nothing about which of
	// the two reaches the database first.
	//
	// Its failure does not stop the schema pass: they are independent
	// requests and somebody may be waiting on either.
	if _, relErr := runner.RunOnce(ctx); relErr != nil && !errors.Is(relErr, relupdate.ErrNothingToDo) {
		logger.Error("upgrader: the release update did not finish", "err", relErr)
	}

	// Backups, before the schema.
	//
	// Order matters here too, and it is the same argument one step
	// further on: a backup taken before a migration is a backup of the
	// state somebody would want to go back to. Taken after, it records
	// the change rather than what preceded it.
	//
	// Its failure does not stop the schema pass. They are independent
	// requests with independent people waiting, and a disk too full for
	// a backup is not a reason to refuse a migration that needs no room.
	if _, bErr := backups.RunOnce(ctx); bErr != nil && !errors.Is(bErr, backup.ErrNothingToDo) {
		logger.Error("upgrader: the backup did not finish", "err", bErr)
	}
	// And the catalogue is reconciled with the disk on every pass, so a
	// file an operator removed with a shell stops being offered as one
	// that exists.
	if marked, sErr := backups.Sweep(ctx); sErr != nil {
		logger.Warn("upgrader: could not check the backups on disk", "err", sErr)
	} else if marked > 0 {
		logger.Warn("upgrader: backups the catalogue named are no longer there",
			"count", marked)
	}
	// The age limit is recorded first, whether or not one is set.
	//
	// Written on every pass rather than at startup: the row is only as
	// true as the last process that wrote it, and it is what the panel's
	// backups section quotes to the customer. An operator who edits
	// upgrader.toml should see the page change without clearing
	// anything.
	//
	// Before the sweep rather than after, so a deployment whose sweep
	// fails still tells the page what the limit is. The two are separate
	// claims and the page is allowed to know one without the other.
	if err := backup.NotePolicy(ctx, backups.Pool, backups.KeepDays); err != nil {
		logger.Warn("upgrader: could not record the backup age limit", "err", err)
	}
	// Then the age limit, if this deployment set one.
	//
	// After Sweep rather than before: a file an operator removed by hand
	// should be reported as missing on the pass that finds it, not
	// silently forgotten because it was also old. The two answer
	// different questions and an operator reading the log needs both.
	//
	// INFO rather than WARN. Deleting a backup the configuration said to
	// delete is the feature working; a warning there would teach
	// somebody to ignore the ones that matter.
	if gone, eErr := backups.Expire(ctx); eErr != nil {
		logger.Warn("upgrader: could not apply the backup age limit", "err", eErr)
	} else if gone > 0 {
		logger.Info("upgrader: backups past the age limit were deleted",
			"count", gone, "keep_days", backups.KeepDays)
	}

	req, err := a.RunOnce(ctx)
	switch {
	case errors.Is(err, upgrade.ErrNothingToDo):
		return nil
	case err != nil:
		// Already recorded against the request row by RunOnce, and
		// already logged there with the request id. This line is for the
		// operator reading journalctl, who has no row in front of them.
		logger.Error("upgrader: the upgrade did not finish", "err", err)
		return err
	}
	logger.Info("upgrader: done", "request", req.ID, "state", req.State)
	return nil
}

// backupOptional is the one backup failure that lets a schema upgrade go
// ahead anyway.
//
// # The decision
//
// A deployment with no backup directory never had a backup and has not
// just lost one, so it upgrades exactly as it did before this existed.
// Every other failure - a full disk, a directory nobody can write -
// stops the upgrade, because a deployment that configured a backup
// directory has said it wants a copy before risky things, and a schema
// upgrade is the risky thing.
//
// The cost of getting this wrong runs both ways, which is why it is a
// named function with a test rather than a closure inside main. Too
// strict and every deployment that never configured backups stops
// upgrading - and L2 stops the services while the schema is behind, so
// that is not a deployment waiting, it is a deployment down. Too loose
// and the copy is skipped at the one moment it was worth taking.
//
// It was a closure, and a mutation walked straight through it: flipping
// it to "nothing is optional" changed nothing anywhere, because nothing
// called it but the applier and the applier's tests bring their own.
func backupOptional(err error) bool {
	return errors.Is(err, backup.ErrNotConfigured)
}

// schemaFiles is internal/schemafiles in the shape internal/backup can
// take.
//
// The conversion exists because internal/schemafiles embeds
// internal/backup's own schema.sql, so that package cannot import this
// one back. Rather than break the embedding, the list is carried across
// here - which is also the only place in the program where "the schema"
// and "the thing that rebuilds a database from it" are both in view.
//
// TestTheRestoreSchemaIsTheWholeSchema checks that nothing is dropped
// on the way: a restore into a database missing one table is a restore
// that fails on that table, in front of somebody rehearsing a disaster.
func schemaFiles() []backup.SchemaFile {
	out := make([]backup.SchemaFile, 0, len(schemafiles.InOrder))
	for _, f := range schemafiles.InOrder {
		out = append(out, backup.SchemaFile{Path: f.Path, SQL: f.SQL})
	}
	return out
}
