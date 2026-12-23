// Command collector runs the bot-aware analytics collector. It supports
// two operating modes (see internal/collector): "passthrough" (default), a
// content-blind TCP/TLS proxy that never terminates TLS, and "full", a
// TLS-terminating HTTP reverse proxy with real per-request visibility.
// Both fingerprint connections via JA4, track per-IP request rate in
// memory, score it, and periodically flush summaries to TimescaleDB.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/asnlookup"
	"github.com/cruciblelab/crucible-analytic/internal/botdata"
	"github.com/cruciblelab/crucible-analytic/internal/buildinfo"
	"github.com/cruciblelab/crucible-analytic/internal/collector"
	"github.com/cruciblelab/crucible-analytic/internal/configreport"
	"github.com/cruciblelab/crucible-analytic/internal/fullproxy"
	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
	"github.com/cruciblelab/crucible-analytic/internal/limiter"
	"github.com/cruciblelab/crucible-analytic/internal/logging"
	"github.com/cruciblelab/crucible-analytic/internal/logsink"
	"github.com/cruciblelab/crucible-analytic/internal/proxy"
	"github.com/cruciblelab/crucible-analytic/internal/ratestore"
	"github.com/cruciblelab/crucible-analytic/internal/resources"
	"github.com/cruciblelab/crucible-analytic/internal/restartreq"
	"github.com/cruciblelab/crucible-analytic/internal/retention"
	"github.com/cruciblelab/crucible-analytic/internal/scoring"
	"github.com/cruciblelab/crucible-analytic/internal/settings"
	"github.com/cruciblelab/crucible-analytic/internal/storage"
	beaconverdict "github.com/cruciblelab/crucible-analytic/internal/verdict"
)

// proxyServer is implemented by both proxy.Server (passthrough) and
// fullproxy.Server (full mode), letting main dispatch on cfg.Mode without
// either package knowing about the other.
type proxyServer interface {
	ListenAndServe(ctx context.Context) error
}

// settingsFirstRead bounds the read of the panel's settings that happens
// before the listener opens. A database on the same machine answers in
// milliseconds; one that is down refuses at once; this is for the host
// that drops packets and answers nothing.
const settingsFirstRead = 2 * time.Second

// version is stamped at build time:
//
//	go build -ldflags "-X main.version=$(git describe --tags --always)" ./cmd/collector
//
// Left empty when it was not: internal/buildinfo falls back to the commit
// Go embeds into every build made from a working tree, so an unstamped
// binary still answers "which build is this" with something true.
var version string

func main() {
	// Until the config is read, there is nowhere to write but stderr -
	// the file tree is configured by the very file being loaded.
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(logger)

	configPath := flag.String("config", "collector.toml", "path to the TOML config file")
	showVersion := flag.Bool("version", false, "print the build version and exit")
	updateBotData := flag.Bool("update-bot-data", false,
		"fetch the known-bot fingerprint set into bot_data.path and exit (put this in cron)")
	flag.Parse()

	// Before the config is read, and before anything can fail: this is the
	// question asked when a process will not start, so it must not need a
	// working installation to answer.
	if *showVersion {
		buildinfo.Print(os.Stdout, "collector", version)
		return
	}

	cfg, err := collector.Load(*configPath)
	if err != nil {
		logger.Error("config error", "err", err)
		os.Exit(1)
	}

	// Now that the config is known, swap the bootstrap logger for the
	// structured tree. Everything after this point is filed by
	// category and by day; anything before it went to stderr.
	treeLogger, logControls, closeLogs, err := logging.Setup("collector", cfg.Logging)
	if err != nil {
		logger.Error("logging setup failed", "err", err)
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

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Everything below runs under ctx, which ends two ways: a signal, or
	// a restart request from the panel (internal/restartreq). Both take
	// the one path out SIGTERM has always taken - here the proxy's drain,
	// then the flusher's last write - and the cause says which. sigCtx is
	// the parent of ctx and nothing else: a consumer watching it directly
	// would be a path only a signal reaches. internal/invariants holds
	// that.
	ctx, exit := context.WithCancelCause(sigCtx)
	defer exit(nil)

	// Updating the fingerprint set is a one-shot command, not part of
	// starting the collector. It is here rather than in a separate
	// binary because it needs this config's paths and nothing else, and
	// because the deployment schedules it however it likes - cron, by
	// hand, or from somewhere else entirely.
	if *updateBotData {
		if err := runBotDataUpdate(ctx, cfg, logger); err != nil {
			logger.Error("bot data update failed", "err", err)
			fmt.Fprintf(os.Stderr, "collector: bot data update failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// What this configuration costs, against what this machine will
	// give it.
	//
	// First of everything that can refuse, and deliberately so. It needs
	// no database, no dataset and no network, so it is the cheapest
	// answer available - and the failure it prevents is one the kernel
	// delivers without an error, by killing the process during a refresh
	// hours later. A check that can only be right is worth running
	// before the checks that need a working world.
	if !checkMemoryBudget(cfg, logger) {
		os.Exit(1)
	}

	// Loaded before anything starts listening. A deployment that has
	// never fetched gets the empty set and a line saying so: the
	// known-bot signal is absent, every other signal still works, and
	// nobody has to discover that from a dashboard six weeks later.
	knownBots, botMeta := loadBotData(cfg, logger)
	_ = botMeta

	store := ratestore.NewMemoryRateStore(cfg.Cache.WindowSize(), cfg.Cache.TTL(), cfg.Cache.CleanupInterval())

	// Opened, not asked. This process is the front door of the customer's
	// website, so a database that is away costs the measurements and not
	// the site: the only failure here is a DSN that cannot be read, which
	// is a mistake in the file. Whether the database can be used is found
	// out beside the traffic, below (collector.AwaitStorage).
	writer, err := storage.OpenWriter(ctx, cfg.Storage.TimescaleDSN)
	if err != nil {
		logger.Error("config error", "err", err)
		store.Close()
		os.Exit(1)
	}

	// The health channel.
	//
	// The collector has no HTTP server and should not get one - it is
	// the process that touches attacker bytes. So it says how it is by
	// writing a row, which also answers the question a liveness endpoint
	// cannot: not "am I up" but "did my last write succeed". See
	// internal/heartbeat.
	//
	// Started in its own goroutine and never waited on. Nothing about
	// monitoring may delay or stop the thing being monitored.
	// The panel's copy of this service's log lines. The tree on disk stays
	// the operator's record; this is the subset a customer with no shell
	// can read, and it writes WARN and above unless the verbose switch is
	// on. See internal/logsink.
	// Monitoring writes through its own small pool, not the one the
	// work uses: under load the heartbeat and the panel's log copy
	// queued behind the work they report on and dropped. Deferred
	// before the log sink's Close, so the sink drains into an open
	// pool. See resources.OpenMonitor.
	monitor, err := resources.OpenMonitor(ctx, cfg.Storage.TimescaleDSN)
	if err != nil {
		logger.Error("failed to open the monitoring pool", "err", err)
		writer.Close()
		store.Close()
		os.Exit(1)
	}
	defer monitor.Close()

	logger, panelLog := logsink.Attach(logger, monitor, logControls)
	defer panelLog.Close()
	slog.SetDefault(logger)

	// This site's recording pause (PLAN §4, #3), made before the heartbeat
	// that reports it and the flusher that applies it - see storage.Pause
	// for why it is its own value.
	pause := &storage.Pause{}

	// Always a real blocklist, empty or not, because the lists can be
	// replaced from the panel while this process runs (A5.2). Only wired
	// into a server below when lookup is also non-nil, since a blocklist
	// is meaningless without a resolver to check it against - and the
	// servers ask Active() per connection, so an empty one costs an
	// atomic load rather than a geography lookup.
	//
	// Built before the heartbeat, which reports what it has refused
	// (heartbeat.CounterGeoBlocked).
	geoBlocklist := limiter.NewGeoBlocklist(cfg.ASNLookup.BlockedCountries, cfg.ASNLookup.BlockedASNs)

	beat := heartbeat.New(heartbeat.Options{
		Pool:    monitor,
		Version: buildinfo.Version(version),
		// One row per collector process (W3): a host running a collector
		// per site wrote them all into one row, and the health page said
		// "a moment ago" about a stopped collector because its sibling
		// had just written.
		Instance: cfg.SiteID,
		// The row's last error and its log-loss count, from the same
		// copy of the log the panel's table gets. See heartbeat.LogReport.
		Log: panelLog,
		// What this process actually loaded, not what a file says. The
		// panel has no way to read collector.toml and must not gain one
		// - that file holds this service's database password - so the
		// running process is the only honest source, and it is also the
		// more useful one: a file edited without a restart is a file
		// that describes nothing yet.
		Profile: collectorProfileID(cfg),
		// And whether this process could tokenise an address if the
		// panel switched it to full mode (5b).
		//
		// From the key this process loaded, through the same rule
		// TokenIP applies - so the answer the panel gates on cannot be
		// laxer than the answer the writer would actually give. The
		// panel's role cannot read this file, deliberately, so the
		// running process is the only place the question can be asked.
		IPTokenKey: heartbeat.TokenKeyStateOf(cfg.Privacy.HashKey()),
		Logger:     logger,
		// What this process loaded, for the setup wizard (PLAN §W4,
		// item 5): the non-secret keys internal/configreport lists.
		Config: func() configreport.Report { return report(cfg) },
		Counters: func() map[string]int64 {
			written, failed := writer.Counters()
			return map[string]int64{
				heartbeat.CounterWritten: heartbeat.Count(written),
				heartbeat.CounterDropped: heartbeat.Count(failed),
				// Always, zero included: its presence is how the panel
				// knows this build honours a pause.
				heartbeat.CounterPaused: heartbeat.Count(pause.Held()),
				// Always too, for the same reason: the panel says how
				// many a rule in force turned away, zero included (B3f).
				heartbeat.CounterGeoBlocked: heartbeat.Count(geoBlocklist.Refused()),
			}
		},
	})

	// Restart requests from the panel (PLAN §4, #38). On the monitoring
	// pool, because a service whose work pool is exhausted is one a
	// restart is for; against this reporter's start, which is in the
	// database's clock; and out through exit, the path SIGTERM takes - the
	// drain included. The supervisor starts the process again.
	restart := &restartreq.Watcher{
		Pool:    monitor,
		Started: beat.Started,
		// Its own row's name, so the panel can restart this collector
		// alone on a host that runs one per site (W3b).
		Instance: beat.Instance(),
		Exit:     func() { exit(restartreq.ErrRequested) },
		Logger:   logger,
	}
	stopped := restartreq.LogStopping(ctx, logger)

	// storageReady closes when rows can be written and the settings that
	// decide what is in them have been read (collector.ReadyToRecord).
	// Everything that needs the database waits for that, and nothing the
	// site needs does.
	//
	// The heartbeat waits too. Its row is what the health page and an
	// upgrade's rollback read as "this collector works" (relupdate), and a
	// collector that is recording nothing must not say so.
	storageReady := make(chan struct{})

	// ASN/country lookup is entirely optional and additive: a failure to
	// set it up here doesn't take down the collector's core purpose
	// (proxying, fingerprinting, scoring, storage all work fine without
	// it), so it's logged and skipped rather than fatal. Built before the
	// flusher below so it can be wired in as the flusher's row-enrichment
	// source (see the nil check right before constructing flusher).
	var lookup *asnlookup.Resolver
	if cfg.ASNLookup.Enabled {
		lookup, err = asnlookup.NewResolver(ctx, cfg.Storage.TimescaleDSN, asnlookup.CacheConfig{
			MaxEntries: cfg.ASNLookup.CacheMaxEntries,
			TTL:        cfg.ASNLookup.CacheTTL(),
		}, cfg.ASNLookup.LocalCSVPath, logger)
		if err != nil {
			logger.Error("failed to set up ASN/country lookup, continuing without it", "err", err)
			lookup = nil
		} else {
			lookup.CountryOnly = cfg.ASNLookup.CountryOnly
		}
	}
	lookupDone := make(chan struct{})
	if lookup != nil {
		go func() {
			defer close(lookupDone)
			lookup.Run(ctx, cfg.ASNLookup.RefreshInterval())
		}()
	} else {
		close(lookupDone)
	}

	// nil unless apply_to_scoring is explicitly on and at least one ASN
	// is configured - map lookups against a nil map are safe and always
	// miss, so scoring.Score doesn't need its own separate on/off switch
	// for this beyond the map being nil or not.
	knownBotASNs := cfg.ASNLookup.LiveKnownBotASNs(nil)

	flusher := &storage.Flusher{
		Store:     store,
		SiteID:    cfg.SiteID,
		Writer:    writer,
		KnownBots: knownBots,
		Interval:  cfg.Storage.FlushInterval(),
		Logger:    logger,
		IPMode:    cfg.Privacy.IPMode(),
		IPHashKey: cfg.Privacy.HashKey(),
		Pause:     pause,

		StoreKeeps: cfg.Cache.TTL(),
	}
	// Said out loud at startup, because it decides what personal data
	// this process writes and it is the one setting nobody will
	// remember choosing. An operator reading the first ten lines of the
	// log should be able to answer "does this store whole addresses".
	logger.Info("ip storage mode", "mode", flusher.IPMode.String())
	if lookup != nil {
		// Deliberately guarded rather than an unconditional
		// `flusher.Resolver = lookup`: assigning a nil *asnlookup.Resolver
		// into the storage.GeoResolver interface field would produce a
		// non-nil interface holding a nil pointer, so BuildRows's own
		// `resolver != nil` check would pass and it would call Resolve on
		// a nil receiver - this guard is what keeps flusher.Resolver a
		// true nil interface when lookup is disabled or failed to start.
		flusher.Resolver = lookup
		// knownBotASNs is only meaningful alongside a real resolver (no
		// resolver means every row's ASN is 0, which scoring.Score never
		// matches anyway - see its own zero-value guard), so it's wired
		// here too rather than unconditionally.
		//
		// The live setter below (applySettings) does call
		// SetKnownBotASNs unconditionally, which looks like a
		// disagreement and is not: 0 cannot be a key by either route -
		// collector.Load rejects a non-positive entry in the file and
		// the settings validator rejects one in the panel - so a list
		// applied without a resolver matches nothing, exactly as this
		// guard arranges by omission.
		flusher.KnownBotASNs = knownBotASNs
	}
	// Retention, on its own slow schedule. A failure is logged rather
	// than fatal: without a policy the table grows, which is a problem
	// measured in weeks, while refusing to start is a problem measured
	// in seconds - and this process is in the traffic path.
	retentionDone := make(chan struct{})
	go func() {
		defer close(retentionDone)
		select {
		case <-storageReady:
		case <-ctx.Done():
			return
		}

		manager, err := retention.NewManager(writer.Pool(), retention.TableTrafficSnapshots)
		if err != nil {
			logger.Error("retention: not configured", "err", err)
			return
		}
		// The rollup rides this cycle rather than one of its own.
		//
		// Same schedule, same failure policy, and one number configures
		// both. What it costs is bounded and small: the read path takes
		// everything the rollup has not claimed from the raw table, so
		// between two cycles a query reaches at most one interval plus
		// the settle margin further back into the unrolled table - about
		// two hours by default, against a range measured in months.
		//
		// The other reason is the honest one. A second ticker is a second
		// thing to notice has stopped, and this one runs inside the
		// process on the traffic path.
		rollup := storage.NewRollup(writer.Pool())
		// And the visitor sketches (O3) ride the same cycle, for the
		// same three reasons: one schedule, one failure policy, one
		// number configuring both. A separate ticker would be a second
		// thing to notice has stopped, inside a process on the traffic
		// path.
		//
		// Its own type rather than a step inside Rollup: the two keep
		// different tables, and one of them may not exist on this
		// deployment at all.
		sketch := storage.NewSketch(writer.Pool())
		apply := func() {
			report, err := applyRetention(ctx, manager, writer.Pool(), cfg.SiteID, cfg.Retention.Resolved())
			if err != nil {
				logger.Warn("retention: could not apply", "err", err, logging.In(logging.CategoryError))
				return
			}
			if report.PolicyChanged {
				// The two differ when another site on this database keeps
				// its visits longer.
				logger.Info("retention policy changed", "table", string(report.Table),
					"from_days", report.PreviousDays, "to_days", report.PolicyDays,
					"this_site_days", cfg.Retention.Resolved())
			}
			if rows := report.Rows(); rows > 0 {
				logger.Info("retention: trimmed sites keeping less than the table",
					"rows", rows, "sites", len(report.SiteRows))
			}
			if days, wanted := cfg.Retention.CompressionWanted(); wanted {
				manager.LogApply(ctx, logger, days, cfg.Retention.Resolved())
			}
			// This collector's own site and no other. One collector
			// writes one site_id - it is stamped onto every row it
			// produces - so rolling up anything else would be this
			// process maintaining numbers for a site it knows nothing
			// about, on a schedule that site's own collector already has.
			rollup.LogRefresh(ctx, logger, cfg.SiteID, cfg.Retention.Resolved())
			sketch.LogRefresh(ctx, logger, cfg.SiteID, cfg.Retention.Resolved())
		}
		apply()

		ticker := time.NewTicker(cfg.Retention.Interval())
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				apply()
			}
		}
	}()

	// recordable closes when the settings read with storageReady have been
	// applied, the pause and the address mode among them: the first row
	// after an outage obeys the panel, not the file.
	recordable := make(chan struct{})
	flusherDone := make(chan struct{})
	go func() {
		defer close(flusherDone)
		select {
		case <-recordable:
		case <-ctx.Done():
			return
		}
		flusher.Run(ctx)
	}()

	// Live settings. New in A5.1: until then this process read its config
	// file and nothing else, so the panel could offer a setting the
	// collector would never see - and the two tables this system writes
	// were configured from two different places.
	//
	// Optional, exactly as in the beacon: a deployment that never runs
	// GRANT SELECT ON panel_settings keeps working from its file, which
	// is why a failure here is logged rather than fatal.
	//
	// Read once before the listener opens, so that a limit or a blocked
	// country set in the panel holds from the first connection - and for
	// no longer than settingsFirstRead, because the site is waiting. A
	// database that cannot answer by then leaves the file's values in
	// force until it can.
	settingsCtx, stopSettings := context.WithCancel(context.Background())
	firstRead, firstReadDone := context.WithTimeout(settingsCtx, settingsFirstRead)
	live := settings.New(firstRead, writer.Pool(), settings.Config{
		Interval: cfg.Settings.Interval(),
		Logger:   logger,
	})
	firstReadDone()

	lim := limiter.New(cfg.Limits.LiveLimits(nil))

	// Seeded from the file so the first apply reports what the process is
	// starting on rather than a change from nothing.
	lastLimits := cfg.Limits.LiveLimits(nil)
	lastCountries, lastASNs := cfg.ASNLookup.LiveBlocklist(nil)
	lastCountrySrc, lastASNSrc, lastFallbacks := cfg.ASNLookup.LiveSources(nil)
	lastBotASNs := knownBotASNs
	lastIPMode := cfg.Privacy.IPMode()
	var lastPause time.Time
	lastPaused := false
	pauseHeard := false

	// # Every setting below is applied on every poll, and compared only
	// to decide whether to say so
	//
	// The obvious shape is the other way round - compare, and apply only
	// on a change - and that is how this was written. It put the
	// correctness of a live setting behind the accuracy of its own
	// change detector, and the known-bot ASN list got that detector
	// wrong: it compared lengths, on the reasoning that diffing a map
	// every poll was not worth a log line. True about the log line, and
	// wrong about everything else, because swapping one ASN for another
	// keeps the length. The new list would have sat in the database,
	// shown in the panel as the current value, and never reached
	// scoring.
	//
	// Applying unconditionally costs one atomic store per setting per
	// poll (SetConfig, Set and SetKnownBotASNs are all a single store
	// over freshly built values - none of them touches a counter, a
	// semaphore or a queue, so re-applying an unchanged value is not
	// observable to traffic in flight). A comparison that is now only
	// ever wrong about whether to log is a comparison that cannot break
	// a security setting.
	applySettings := func() {
		limits := cfg.Limits.LiveLimits(live)
		lim.SetConfig(limits)
		if limits != lastLimits {
			// Logged at Info with both policies. This is the one setting
			// here that can stop traffic reaching the customer's site,
			// and somebody reading the log afterwards should find the
			// moment it changed without having to infer it.
			logger.Info("limits changed",
				"policy_from", string(lastLimits.Policy), "policy_to", string(limits.Policy),
				"max_concurrent", limits.MaxConcurrentConnections,
				"max_per_second", limits.MaxRequestsPerSecond,
				"throttle_queue", limits.ThrottleQueueSize)
			lastLimits = limits
		}

		// How much of each address is written.
		//
		// Applied here since P5a and read only from the file before
		// that, which made privacy.ip_storage the one live setting that
		// reached one writer of the crossover join and not the other -
		// see collector.PrivacyConfig.Live for what that cost and for
		// the direction of it that reaches a visitor.
		//
		// Logged on change rather than every poll, the beacon's wording
		// and the beacon's reason: this decides what personal data the
		// process writes, so a silent switch would be the one change
		// nobody could account for afterwards. The startup line above
		// reports the file's mode; this one reports the move away from
		// it, including the move that happens on the first poll.
		if mode := cfg.Privacy.Live(live); mode != lastIPMode {
			logger.Info("ip storage mode changed",
				"from", lastIPMode.String(), "to", mode.String())
			lastIPMode = mode
		}
		flusher.SetIPMode(lastIPMode)

		// Recording for this site (PLAN §4, #3).
		//
		// In force before any row: the flusher starts after a read of
		// these settings (recordable), so a collector restarted during a
		// pause records nothing it should not.
		//
		// Logged on both edges, the end included when the time simply
		// runs out. A stretch of missing rows is the first thing somebody
		// asks about afterwards, and the answer belongs in the log beside
		// the rows that are missing.
		now := time.Now()
		until := live.Until(settings.KeyCollectionPausedUntil, cfg.SiteID)
		paused := until.After(now)
		switch {
		case paused && !until.Equal(lastPause):
			logger.Info("recording paused", "site", cfg.SiteID, "until", until.UTC().Format(time.RFC3339))
		case !paused && lastPaused:
			logger.Info("recording resumed", "site", cfg.SiteID)
		}
		lastPause, lastPaused = until, paused
		switch {
		case !live.Loaded():
			// Nothing has been heard yet, a pause or its absence.
		case !pauseHeard:
			pauseHeard = true
			pause.StartedInto(until)
		default:
			pause.SetUntil(until, now)
		}

		// The blocklist. Logged at Info for the same reason as the
		// limits and more so: this one refuses traffic outright, and
		// "when did we start blocking that country" is a question
		// somebody asks days later.
		countries, blockedASNs := cfg.ASNLookup.LiveBlocklist(live)
		geoBlocklist.Set(countries, blockedASNs)
		if !slices.Equal(countries, lastCountries) || !slices.Equal(blockedASNs, lastASNs) {
			logger.Info("geo blocklist changed",
				"countries", len(countries), "asns", len(blockedASNs),
				"was_countries", len(lastCountries), "was_asns", len(lastASNs))
			lastCountries, lastASNs = countries, blockedASNs
		}

		// Which range datasets the next refresh fetches.
		//
		// Only when there is a resolver: with asn_lookup disabled there
		// is nothing to tell, and calling a method on a nil *Resolver
		// here would be the same nil-in-interface trap flusher.Resolver
		// guards against above.
		if lookup != nil {
			country, asnSrc, fallbacks := cfg.ASNLookup.LiveSources(live)
			lookup.SetSources(country, asnSrc, fallbacks)
			if country != lastCountrySrc || asnSrc != lastASNSrc ||
				!slices.Equal(fallbacks, lastFallbacks) {
				// Info, like the blocklist, and for the same reason:
				// "when did we start using a different country dataset"
				// is a question somebody asks after the numbers move,
				// and the answer should be in the log rather than
				// inferred from a settings table's mtime.
				logger.Info("range dataset choice changed",
					"country", country, "asn", asnSrc, "fallbacks", fallbacks)
				lastCountrySrc, lastASNSrc, lastFallbacks = country, asnSrc, fallbacks
			}
		}

		// The scoring signal.
		botASNs := cfg.ASNLookup.LiveKnownBotASNs(live)
		flusher.SetKnownBotASNs(botASNs)
		if !maps.Equal(botASNs, lastBotASNs) {
			logger.Info("known-bot ASN list changed", "asns", len(botASNs), "was", len(lastBotASNs))
			lastBotASNs = botASNs
		}

		// The log level, and any temporary raise to debug. Live in the
		// beacon since A6 and discarded here until A5.2 - the collector
		// built its Controls and threw them away, so the one process a
		// support call most often needs verbose was the one that could
		// not be turned up without a restart.
		configured, err := logging.ParseLevel(
			live.String(settings.KeyLogLevel, "", cfg.Logging.Level,
				[]string{"debug", "info", "warn", "error"}))
		if err != nil {
			configured = logControls.Base()
		}
		before := logControls.Level()
		after := logControls.Apply(configured, live.String(settings.KeyLogVerboseUntil, "", "", nil), time.Now())
		if after != before {
			logger.Info("logging level changed", "from", before.String(), "to", after.String())
		}

		// The log tree's ages (W4a): the panel's values when it has
		// any, a pass when they change and hourly otherwise. Before W4a
		// this process maintained its tree once, at startup, with the
		// config file's numbers, and the panel's three settings went
		// nowhere. See internal/logging/keep.go.
		logging.KeepLive(logControls, live, logger, time.Now())
	}
	applySettings()

	go func() {
		if !collector.AwaitStorage(ctx, collector.ReadyToRecord(writer.Check, live.Refresh), logger) {
			return
		}
		go beat.Run(ctx)
		go restart.Run(ctx)
		close(storageReady)
	}()

	settingsDone := make(chan struct{})
	go func() {
		defer close(settingsDone)
		ticker := time.NewTicker(cfg.Settings.Interval())
		defer ticker.Stop()
		ready := storageReady
		for {
			select {
			case <-settingsCtx.Done():
				return
			case <-ready:
				ready = nil
				applySettings()
				close(recordable)
			case <-ticker.C:
				if err := live.Refresh(settingsCtx); err != nil {
					// The last known values stay in force. Resetting to
					// defaults during a database blip would silently undo
					// a customer's tuning, which is worse than running on
					// a stale value and much harder to notice.
					logger.Warn("settings: read failed, keeping the last known values",
						"err", err, "consecutive_failures", live.Failures())
					continue
				}
				applySettings()
			}
		}
	}()

	var server proxyServer
	switch cfg.Mode {
	case collector.ModeFull:
		srv := &fullproxy.Server{
			ListenAddr:  cfg.Network.ListenAddr,
			BackendAddr: cfg.Network.BackendAddr,
			CertFile:    cfg.TLS.CertFile,
			KeyFile:     cfg.TLS.KeyFile,
			Store:       store,
			Limiter:     lim,
			DialTimeout: cfg.Network.DialTimeout(),
			Logger:      logger,
			// Full mode refuses to start without a key CanTokenise
			// accepts, so this is never nil here; the beacon behind the
			// site checks with the same key (W2, internal/verdict).
			VerdictKey:    beaconverdict.Key(cfg.Privacy.HashKey()),
			IdentityScore: flusher.IdentityScore,
		}
		if lookup != nil {
			// Same nil-pointer-in-interface guard as flusher.Resolver
			// above: only assign Resolver when lookup is a real,
			// non-nil *asnlookup.Resolver.
			srv.GeoBlocklist = geoBlocklist
			srv.Resolver = lookup
		}
		server = srv
	default: // collector.ModePassthrough, and validated by collector.Load otherwise
		srv := &proxy.Server{
			ListenAddr:       cfg.Network.ListenAddr,
			BackendAddr:      cfg.Network.BackendAddr,
			Store:            store,
			Limiter:          lim,
			HandshakeTimeout: cfg.Network.HandshakeTimeout(),
			DialTimeout:      cfg.Network.DialTimeout(),
			Logger:           logger,
		}
		if lookup != nil {
			srv.GeoBlocklist = geoBlocklist
			srv.Resolver = lookup
		}
		server = srv
	}
	logger.Info("starting collector", "mode", cfg.Mode)

	serveErr := server.ListenAndServe(ctx)
	if serveErr != nil {
		// Said now, and ended now by the same path a signal takes.
		// Everything waited for below ends with ctx and with nothing else:
		// without this line a taken port left a process that served
		// nobody, wrote a healthy heartbeat, and was never restarted -
		// and the reason reached the log when somebody killed it.
		logger.Error("proxy server error", "err", serveErr)
		exit(serveErr)
	}
	// The line saying why, written when ctx ended, is in the log before
	// anything below says the shutdown is complete.
	stopped()

	// Wait for the flusher's own ctx-triggered shutdown flush before
	// closing the writer/store under it, so the last partial interval's
	// activity isn't lost or written to an already-closed pool.
	stopSettings()
	<-settingsDone
	<-flusherDone
	<-retentionDone
	<-lookupDone
	if lookup != nil {
		lookup.Close()
	}
	writer.Close()
	store.Close()

	if serveErr != nil {
		os.Exit(1)
	}
	logger.Info("shutdown complete")
}

// runBotDataUpdate fetches the known-bot fingerprint set and writes it
// to the configured path.
//
// This project ships no copy of that dataset: it belongs to somebody
// else, and a permissively licensed repository carrying third-party data
// under unstated terms hands that uncertainty to everyone who clones it.
// The deployment retrieves it here, onto its own machine, under the
// source's own terms.
func runBotDataUpdate(ctx context.Context, cfg *collector.Config, logger *slog.Logger) error {
	if cfg.BotData.Path == "" {
		return fmt.Errorf("bot_data.path is not set; there is nowhere to write the file")
	}
	fetchCtx, cancel := context.WithTimeout(ctx, botdata.FetchTimeout)
	defer cancel()

	set, err := botdata.Update(fetchCtx, nil, cfg.BotData.SourceURL, cfg.BotData.Path)
	if err != nil {
		return err
	}
	logger.Info("bot data updated",
		"path", cfg.BotData.Path, "source", set.Source,
		"fingerprints", set.Len(), "dropped", set.Dropped)
	// Also to stdout: whoever ran this is at a shell or reading cron
	// mail, and a line in the log tree is not where they are looking.
	fmt.Printf("%d fingerprints written to %s (source: %s, %d entries filtered out)\n",
		set.Len(), cfg.BotData.Path, set.Source, set.Dropped)
	return nil
}

// loadBotData reads the fingerprint set at startup.
//
// A missing file is not a failure - it is a deployment that has not run
// the update yet, which is an ordinary state. What would be a failure is
// letting that pass unremarked, so the absence is logged as plainly as
// the presence.
func loadBotData(cfg *collector.Config, logger *slog.Logger) (scoring.KnownBots, botdata.Set) {
	set, err := botdata.Load(cfg.BotData.Path)
	if err != nil {
		// A file that exists and cannot be read is different from no
		// file, and is worth a warning rather than a silent empty set.
		logger.Warn("bot data could not be read; continuing without the known-bot signal",
			"path", cfg.BotData.Path, "err", err)
		return nil, botdata.Empty()
	}
	switch {
	case cfg.BotData.Path == "":
		logger.Info("bot data not configured; the known-bot signal is off",
			"how", "set bot_data.path and run: collector -update-bot-data")
	case !set.Fetched():
		// Two different situations wear the same face here, and telling
		// them apart is the whole point of asking.
		//
		// "Never fetched" is ordinary: a new deployment, one command
		// away from fixed. "Cannot be written here" is a
		// misconfiguration that the same command will not fix, and that
		// silently leaves the known-bot signal off forever - the
		// operator runs the update, it fails, and the next restart says
		// "never fetched" again.
		//
		// The measured case is a systemd install whose unit has
		// ProtectSystem=strict with the state directory spelled one way
		// and bot_data.path spelled the other. Nothing about the
		// directory looks wrong; the mount underneath it is read-only.
		if err := botdata.Writable(cfg.BotData.Path); err != nil {
			logger.Warn("bot data cannot be written to this path; the known-bot signal is off "+
				"and running the update will not turn it on",
				"path", cfg.BotData.Path, "err", err,
				"how", "point bot_data.path somewhere this service may write, "+
					"or give it write access there (systemd: ReadWritePaths)")
			break
		}
		logger.Info("bot data has never been fetched; the known-bot signal is off",
			"path", cfg.BotData.Path,
			"how", "run: collector -config <file> -update-bot-data")
	default:
		logger.Info("bot data loaded",
			"path", cfg.BotData.Path, "fingerprints", set.Len(),
			"fetched_at", set.FetchedAt.Format(time.RFC3339), "source", set.Source)
	}
	return scoring.KnownBots(set.Labels), set
}
