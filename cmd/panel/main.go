// Command panel serves the management dashboard: the part of Crucible
// Analytic a customer logs into.
//
// It is its own process, with its own database role, and that role has
// no access at all to the analytics tables. The panel reads traffic
// numbers over HTTP from the read-only API, exactly as an external
// panel would. That keeps the component the whole internet can reach
// from also being the component with broad database rights.
//
// Everything the browser loads - the stylesheet, htmx, every template
// and every string - is compiled into this binary. There is no CDN, no
// npm and no build step: deploying the panel is copying one file and
// one config.
//
//	panel -config panel.toml
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/buildinfo"
	"github.com/cruciblelab/crucible-analytic/internal/configreport"
	"github.com/cruciblelab/crucible-analytic/internal/devgate"
	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
	"github.com/cruciblelab/crucible-analytic/internal/logging"
	"github.com/cruciblelab/crucible-analytic/internal/logsink"
	"github.com/cruciblelab/crucible-analytic/internal/panel"
	"github.com/cruciblelab/crucible-analytic/internal/panel/analytics"
	"github.com/cruciblelab/crucible-analytic/internal/panel/preflight"
	"github.com/cruciblelab/crucible-analytic/internal/panel/ui"
	"github.com/cruciblelab/crucible-analytic/internal/panel/web"
	"github.com/cruciblelab/crucible-analytic/internal/resources"
	"github.com/cruciblelab/crucible-analytic/internal/restartreq"
	"github.com/cruciblelab/crucible-analytic/internal/schemaver"
	"github.com/cruciblelab/crucible-analytic/internal/sealed"
	"github.com/cruciblelab/crucible-analytic/internal/settings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// version is stamped at build time:
//
//	go build -ldflags "-X main.version=$(git describe --tags --always)" ./cmd/panel
//
// Left empty when it was not: internal/buildinfo falls back to the commit
// Go embeds into every build made from a working tree, so an unstamped
// binary still answers "which build is this" with something true.
var version string

func main() {
	// Until the config is read there is nowhere to write but stderr -
	// the log tree is configured by the very file being loaded.
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(logger)

	configPath := flag.String("config", "panel.toml", "path to the TOML config file")
	showVersion := flag.Bool("version", false, "print the build version and exit")
	schemaVersion := flag.Bool("schema-version", false,
		"print the schema version and fingerprint this build expects, then exit")
	devLink := flag.Bool("dev-link", false,
		"mint a one-time developer access link, print it, and exit")
	ownerLink := flag.String("owner-link", "",
		"mint a one-time invitation for this email address, print it, and exit")
	recoverAccount := flag.String("recover-account", "",
		"print a one-time code that lets the owner of this email address back into their account, and exit")
	passwordStdin := flag.Bool("password-stdin", false,
		"read the developer password from standard input instead of asking for it (-recover-account, -owner-link)")
	devReason := flag.String("dev-reason", "kurulum",
		"why this developer link is being requested; recorded in the audit log")
	migrate := flag.String("migrate-settings", "",
		"copy the settings that have moved out of a service's config file into the "+
			"database, then exit; give it a service name ("+strings.Join(panel.MigratableServices(), ", ")+
			") and point -migrate-from at that service's file")
	migrateFrom := flag.String("migrate-from", "",
		"the config file -migrate-settings reads")
	baseURL := flag.String("base-url", "",
		"the address the panel is reached at, for the printed link (default http://<listen_addr>)")
	flag.Parse()

	// Before the config is read, and before anything can fail: this is the
	// question asked when a process will not start, so it must not need a
	// working installation to answer.
	if *showVersion {
		buildinfo.Print(os.Stdout, "panel", version)
		return
	}

	// What schema this build was compiled against, for install.sh to
	// record in the database.
	//
	// It has to come from a binary rather than from the SQL, because the
	// fingerprint is a hash *of* the schema files: a version literal
	// inside one of them would change the hash that the literal is
	// supposed to state, and no value would ever be correct. The Go
	// constant sits outside what is hashed, which is the only place it
	// can sit.
	//
	// Two fields, space-separated, one line, no decoration: this is read
	// by `read` in a shell script, and a pretty banner would be one more
	// thing that must never change.
	if *schemaVersion {
		fmt.Printf("%d %s\n", schemaver.Version, schemaver.Fingerprint)
		return
	}

	cfg, err := web.LoadConfig(*configPath)
	if err != nil {
		fatal(nil, "config error", err)
	}

	treeLogger, logControls, closeLogs, err := logging.Setup("panel", cfg.Logging)
	if err != nil {
		fatal(nil, "logging setup failed", err)
	}
	defer closeLogs()
	logger = treeLogger
	slog.SetDefault(logger)

	// The memory ceiling this process lives under, handed to the
	// runtime before anything large is loaded - and after the log tree
	// exists, so the line saying what it found lands where the
	// operator reads, not only on stderr. See internal/resources.
	resources.Apply(logger)

	// The rendering layer is built before anything else that can fail
	// slowly. A missing catalog key, an unparsable template or a
	// stylesheet that did not get embedded all stop the process here,
	// with a message naming the file - rather than at the first request
	// for a page nobody opens for a week.
	catalogs, err := ui.LoadCatalogs()
	if err != nil {
		fatal(logger, "language packs", err)
	}
	assets, err := ui.LoadAssets()
	if err != nil {
		fatal(logger, "static assets", err)
	}
	renderer, err := ui.New(catalogs, assets, logger)
	if err != nil {
		fatal(logger, "templates", err)
	}
	renderer.Version = version

	zone, err := cfg.Location()
	if err != nil {
		fatal(logger, "timezone", err)
	}
	renderer.SetZone(zone)

	// The key that seals what has to be read back: the outgoing SMTP
	// password and the accounts' authenticator secrets.
	//
	// Absent is a supported deployment - the mail page renders and says
	// no password can be stored, and Health says the secrets are in
	// clear - so ErrNoKey is not fatal here. A key
	// that is present and malformed already failed in LoadConfig, so by
	// this point any other error would be a bug rather than a
	// configuration mistake; logged rather than swallowed for that
	// reason.
	secretKey, err := cfg.Secrets()
	switch {
	case err == nil:
		logger.Info("panel: the mail password and the second-factor secrets are encrypted at rest")
	case errors.Is(err, sealed.ErrNoKey):
		logger.Warn("panel: no secret_key is configured; second-factor secrets are stored unencrypted " +
			"and an outgoing mail account with a password cannot be saved")
	default:
		fatal(logger, "secret_key", err)
	}

	// The configured language must actually exist, or the deployment
	// would silently run in Turkish while the config file named another.
	if cfg.Language != "" && catalogs.ByCode(cfg.Language) == nil {
		fatal(logger, "language", fmt.Errorf("panel: language = %q is not one of the packs in this build (%s)",
			cfg.Language, strings.Join(languageCodes(catalogs), ", ")))
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Everything below runs under ctx, which ends two ways: a signal, or
	// a restart request from the panel (internal/restartreq). Both take
	// the one path out SIGTERM has always taken, and the cause says which.
	// sigCtx is the parent of ctx and nothing else: a consumer watching
	// it directly would be a path only a signal reaches.
	// internal/invariants holds that.
	ctx, exit := context.WithCancelCause(sigCtx)
	defer exit(nil)

	// Connect now rather than on the first page that needs a row. A
	// panel that starts against an unreachable database looks healthy
	// until somebody logs in, and then reports a failure that has
	// nothing to do with what they were doing. NewStore pings; it never
	// runs DDL - the schema is applied once, separately, by whoever
	// installed the deployment.
	store, err := panel.NewStore(ctx, cfg.PanelDSN)
	if err != nil {
		fatal(logger, "panel database", err)
	}
	defer store.Close()
	// Which heartbeat rows are the collector's and the beacon's: the rows
	// carry the role a service connects as, and [roles] is where this
	// deployment names them (panel.ServiceRoles).
	store.SetServiceRoles(panel.ServiceRoles{Collector: cfg.Roles.Collector, Beacon: cfg.Roles.Beacon})

	// Minting a link is a one-shot command rather than a running
	// service, and it happens here rather than in a separate binary
	// because it needs this config's database and nothing else. The
	// person running it is at a shell on the server, which is precisely
	// the authority the link stands for.
	if *devLink {
		if err := printDevLink(ctx, store, cfg, *baseURL, *devReason); err != nil {
			fatal(logger, "developer link", err)
		}
		return
	}
	if *ownerLink != "" || *recoverAccount != "" {
		gate, err := devgate.New(cfg.DeveloperGate, devgate.Options{Logger: logger, Audit: store.GateAudit()})
		if err != nil {
			fatal(logger, "developer password", err)
		}
		shell := lastResort{store: store, gate: gate, baseURL: linkBase(*baseURL, cfg),
			ask: func() (string, error) { return askPassword(*passwordStdin) }}
		if *recoverAccount != "" {
			if err := shell.recoverAccount(ctx, *recoverAccount); err != nil {
				fatal(logger, "hesap kurtarma", err)
			}
			return
		}
		if err := shell.inviteOwner(ctx, *ownerLink); err != nil {
			fatal(logger, "sahip daveti", err)
		}
		return
	}
	if *migrate != "" {
		if err := migrateSettings(ctx, store, *migrate, *migrateFrom); err != nil {
			fatal(logger, "settings migration", err)
		}
		return
	}

	// The panel's own log lines land in the table the panel can show, so
	// a customer sees what happened without a shell. Attached after the
	// one-shot commands above, which exit before reaching here: minting
	// a link is somebody at a terminal, not a running service, and it
	// has no use for an asynchronous writer it would immediately close.
	// Monitoring writes through its own small pool, not the one the
	// work uses: under load the heartbeat and the panel's log copy
	// queued behind the work they report on and dropped. Deferred
	// before the log sink's Close, so the sink drains into an open
	// pool. See resources.OpenMonitor.
	monitor, err := resources.OpenMonitor(ctx, cfg.PanelDSN)
	if err != nil {
		fatal(logger, "monitoring pool", err)
	}
	defer monitor.Close()

	logger, panelLog := logsink.Attach(logger, monitor, logControls)
	defer panelLog.Close()
	slog.SetDefault(logger)

	// Housekeeping. Until this existed the panel had no periodic work at
	// all, which is why two purge functions written long before it had
	// never been called from anywhere - see internal/panel/housekeeping.go.
	//
	// Hourly, and once at startup so a panel that is restarted often
	// still sweeps. Nothing waits on it and a failure is logged rather
	// than fatal: a deployment whose tables cannot be trimmed should
	// keep serving pages and say so, not refuse to start.
	go runHousekeeping(ctx, store, logger)

	// The authenticator secrets stored before they were sealed.
	if secretKey.IsSet() {
		go keepSecondFactorsSealed(ctx, func(ctx context.Context) (int, error) {
			return store.SealTOTPSecrets(ctx, secretKey)
		}, logger)
	}

	// The panel's own log tree, under the same three ages the panel
	// offers for every service (W4a). The panel writes those settings and
	// never applied them to itself either.
	go keepLogs(ctx, store.Pool(), logControls, logger)

	// The read-only API this panel draws its numbers from. An unset
	// address yields a nil client, which every page renders as "the
	// numbers are not available" - the state a deployment configured
	// before group D existed is in, and one mid-installation too.
	analyticsClient, err := analytics.New(cfg.AnalyticsAPIURL, cfg.AnalyticsAPIToken)
	if err != nil {
		fatal(logger, "analytics api", err)
	}
	if analyticsClient == nil {
		logger.Warn("no analytics_api_url configured; the site pages will have no numbers to show")
	}

	gate, err := devgate.New(cfg.DeveloperGate, devgate.Options{
		Logger: logger,
		Audit:  store.GateAudit(),
	})
	if err != nil {
		fatal(logger, "developer password", err)
	}

	sessions := panel.NewSessions(store, cfg.SessionLifetime(), cfg.CookiesAreSecure(), secretKey)

	// Validated when the file was loaded; read again here because the
	// resolver is a value the config builds, not a field it holds.
	clientIP, err := cfg.ClientIPResolver()
	if err != nil {
		fatal(logger, "trusted_proxies", err)
	}

	srv := &web.Server{
		ListenAddr: cfg.ListenAddr,
		Renderer:   renderer,
		Logger:     logger,
		HSTS:       cfg.HSTS,
		SecretKey:  secretKey,
		Zone:       zone,
		// The file's value as written, which the welcome wizard's
		// timezone step shows beside the stored one, and the address
		// its snippet step prints. Both were parsed and never passed
		// on, so the snippet step said "ask whoever installed this" on
		// every deployment that had told it - found by the field
		// invariant H12 added (TestEveryPanelServerFieldIsFilled).
		ConfiguredTimezone: cfg.Timezone,
		BeaconURL:          cfg.BeaconURL,
		ClientIP:           clientIP,
		Language:           cfg.Language,
		Store:              store,
		Sessions:           sessions,
		Analytics:          analyticsClient,
		Gate:               gate,
		ConfigPath:         *configPath,
		// Derived from the config rather than listed here, so a
		// directory added to panel.toml is measured without anybody
		// remembering to come back to this call site. An invariant in
		// internal/panel/web holds the two together.
		StoragePaths:    cfg.StoragePaths(),
		DatabaseIsLocal: databaseIsLocal(cfg.PanelDSN),
		Preflight:       preflight.New(store.Pool()),
		PreflightConfig: preflight.Config{
			LogDir:      cfg.Logging.Dir,
			DataDir:     cfg.Logging.Dir,
			BotDataPath: cfg.BotDataPath,
			ServiceURLs: cfg.ServiceURLs,
			APIURL:      cfg.AnalyticsAPIURL,
			// Where the commands the wizard prints point (W4): this
			// binary's own directory, and the directory of the file it
			// was started with. install.sh puts the binaries and the
			// config files side by side, so both are facts about the
			// installation rather than guesses about it.
			BinDir:      executableDir(),
			ConfigDir:   absDir(*configPath),
			GuardedKeys: guardedKeyNames(),
			Roles: preflight.Roles{
				Collector: cfg.Roles.Collector,
				Beacon:    cfg.Roles.Beacon,
				API:       cfg.Roles.API,
				Panel:     cfg.Roles.Panel,
			},
		},
	}

	// The panel's heartbeat row, like every other service's.
	//
	// Not for the health page's sake - the page is served by this process
	// - but for the upgrader's: after a release it restarts all four
	// services and waits for each one's row, the panel's included
	// (relupdate.HealthServices). Without this the panel never wrote one,
	// and on a deployment with the restarter on every release was rolled
	// back: measured on the real binary, 75 seconds running and no row.
	// Built after srv because its counters are srv's; Run writes the
	// first row at once.
	beat := heartbeat.New(heartbeat.Options{
		Pool:     monitor,
		Version:  buildinfo.Version(version),
		Logger:   logger,
		Log:      panelLog,
		Counters: srv.Counters,
		// What this process loaded, for the setup wizard (PLAN §W4,
		// item 5): the non-secret keys internal/configreport lists.
		Config: func() configreport.Report {
			return configreport.Report{Program: configreport.Panel,
				Values: configreport.Values(configreport.Panel, cfg)}
		},
	})
	go beat.Run(ctx)

	// Restart requests (PLAN §4, #38) - this process's own included: the
	// panel writes the request, and the panel reads it back like any
	// other service. On the monitoring pool, against this reporter's
	// start, and out through exit, the path SIGTERM takes. The
	// supervisor starts the process again.
	restart := &restartreq.Watcher{
		Pool:    monitor,
		Started: beat.Started,
		Exit:    func() { exit(restartreq.ErrRequested) },
		Logger:  logger,
	}
	go restart.Run(ctx)
	stopped := restartreq.LogStopping(ctx, logger)

	serveErr := srv.ListenAndServe(ctx)
	// The line saying why, written when ctx ended, is in the log before
	// the line saying the shutdown is complete.
	stopped()
	if serveErr != nil {
		fatal(logger, "panel server error", serveErr)
	}
	logger.Info("shutdown complete")
}

// fatal reports a startup failure to both the log tree and stderr, then
// exits.
//
// Both, because the two readers are different people at different
// times. The log tree is for whoever looks afterwards; stderr is for the
// operator who just typed the command and is watching the terminal. Once
// logging.Setup has swapped the logger, everything goes to a file - so a
// panel that cannot reach its database would exit 1 having printed
// nothing at all, which is the single most confusing way for a service
// to refuse to start.
//
// A nil logger means the tree does not exist yet, which is the window
// before logging.Setup has run. In that window the bootstrap logger is
// stderr, so logging as well would print the same failure twice to the
// same terminal.
func fatal(logger *slog.Logger, what string, err error) {
	if logger != nil {
		logger.Error(what, "err", err)
	}
	fmt.Fprintf(os.Stderr, "panel: %s: %v\n", what, err)
	os.Exit(1)
}

// languageCodes lists what this build carries, for the error message
// that says a configured language is not one of them.
func languageCodes(cats *ui.Catalogs) []string {
	var codes []string
	for _, lang := range cats.Languages() {
		codes = append(codes, lang.Code)
	}
	return codes
}

// linkBase is what a printed link starts with.
func linkBase(baseURL string, cfg web.Config) string {
	if baseURL == "" {
		baseURL = "http://" + cfg.ListenAddr
	}
	return strings.TrimRight(baseURL, "/")
}

// printDevLink mints a one-time developer access link and writes it to
// stdout.
//
// Stdout and not the log tree: this is the one output of this program a
// person copies with their mouse, and burying it in a JSON line beside
// the day's requests would be hostile. The token is not recoverable
// afterwards - only its hash is stored - so it is printed once and
// never again.
func printDevLink(ctx context.Context, store *panel.Store, cfg web.Config, baseURL, reason string) error {
	token, req, err := store.RequestDevAccess(ctx, reason, 0, 0)
	if err != nil {
		return err
	}
	hasOwner, err := store.DeploymentHasOwner(ctx)
	if err != nil {
		return err
	}
	fromShell := false
	if cfg.DevAccess.ApproveFromShell && !hasOwner && req.Pending() {
		if err := store.ApproveDevAccessFromShell(ctx, req.ID); err != nil {
			return err
		}
		fromShell = true
	}
	fmt.Println(linkBase(baseURL, cfg) + web.DevAccessPathPrefix + token)
	fmt.Println()
	fmt.Printf("Tek kullanımlık. %s tarihine kadar geçerli.\n", req.RequestExpiresAt.Format("2006-01-02 15:04:05 MST"))
	switch {
	case fromShell:
		fmt.Println("Hiçbir hesap bütün sitelerin sahibi değil; panel.toml'daki [dev_access]")
		fmt.Println("approve_from_shell = true olduğu için bağlantı buradan onaylandı ve kaydedildi.")
	case req.AutoApproved:
		// Said out loud because it is the security property that
		// matters most here, and because it stops being true silently.
		fmt.Println("Bu kurulumda henüz hesap yok, bu yüzden bağlantı kendiliğinden onaylandı.")
		fmt.Println("İlk hesap oluşturulduğu anda bu otomatik onay biter; sonrasında sahibin onayı gerekir.")
	case req.DeniedAt != nil:
		fmt.Println("Kurulumun erişim politikası istekleri reddediyor: bu bağlantı çalışmayacak.")
	case req.ApprovedAt != nil:
		fmt.Println("Kurulumun erişim politikası şu an açık: bağlantı onaylı.")
	case !hasOwner:
		fmt.Println("Bu bağlantıyı onaylayabilecek kimse yok: hiçbir hesap bütün sitelerin sahibi")
		fmt.Println("değil. Ya bir hesabı her sitenin sahibi yapın ya da panel.toml'da [dev_access]")
		fmt.Println("approve_from_shell = true yazıp komutu yeniden çalıştırın (KURULUM §4.5).")
	default:
		fmt.Println("Bu kurulumun bir sahibi var, bu yüzden bağlantı onaylanana kadar çalışmaz.")
	}
	return nil
}

// guardedKeyNames is the list of settings the developer password
// protects, handed to the preflight checks so they can name them.
//
// It is assembled here rather than read inside the check because
// internal/panel/preflight deliberately does not import the panel: the
// checks inspect a deployment, and a deployment check that drags in the
// panel's store, sessions and auth is a check no other binary can run.
// Three lines at the wiring point is the price of that, and this is the
// wiring point.
func guardedKeyNames() []string {
	keys := panel.GuardedKeys()
	names := make([]string, 0, len(keys))
	for _, key := range keys {
		names = append(names, string(key))
	}
	return names
}

// migrateSettings copies a service's config-file values into the
// settings table and reports what it did.
//
// The report goes to stdout, line per key, because this is a command a
// person runs once and reads. It says what it skipped as loudly as what
// it wrote: "nothing happened" and "nothing needed to happen" look
// identical from a silent command, and only one of them is fine.
func migrateSettings(ctx context.Context, store *panel.Store, service, path string) error {
	if path == "" {
		return fmt.Errorf("-migrate-settings needs -migrate-from pointing at %s's config file", service)
	}

	outcomes, err := store.MigrateSettings(ctx, service, path)
	if err != nil {
		return err
	}

	written := 0
	for _, o := range outcomes {
		switch {
		case o.Written:
			written++
			fmt.Printf("  taşındı  %-45s %v  (%s içindeki %s)\n", o.Key, o.Value, path, o.From)
		default:
			fmt.Printf("  atlandı  %-45s %s\n", o.Key, o.Skipped)
		}
	}

	fmt.Println()
	if written == 0 {
		fmt.Println("Veritabanına yazılan yeni bir ayar yok.")
	} else {
		fmt.Printf("%d ayar veritabanına taşındı ve denetim kaydına yazıldı.\n", written)
	}
	// Said every time, including when nothing moved. The one thing an
	// operator is likely to assume is that the file no longer matters,
	// and the truth is the other way round: the file is still the
	// fallback, it has simply stopped being where the value is changed.
	fmt.Println()
	fmt.Println("Dosya silinmedi ve silinmemeli: veritabanı okunamadığında hâlâ geri düşülen")
	fmt.Println("değer odur. Değişiklikler artık panelden yapılır — dosyayı düzenlemek,")
	fmt.Println("veritabanında bir satır varken hiçbir şeyi değiştirmez.")
	return nil
}

// keepLogs keeps the panel's log tree inside the ages the settings name.
//
// Through a settings.Source on the panel's own pool rather than through
// the Store's typed getters, for one reason: a Store getter answers the
// registry's default when no row exists, and the default is not what
// this process should apply then - its own config file's [logging]
// section is. Source.Int answers "no row" as the fallback it is given,
// which is the file's number, the same as in the collector and the
// beacon. One reading rule in three processes is logging.LiveLifecycle.
//
// Refreshed on the settings package's interval, so a change made on the
// settings page reaches this process within the same minute it reaches
// the others - and the page's sentence about it is true for all three.
func keepLogs(ctx context.Context, pool *pgxpool.Pool, controls *logging.Controls, logger *slog.Logger) {
	live := settings.New(ctx, pool, settings.Config{Logger: logger})
	ticker := time.NewTicker(settings.DefaultInterval)
	defer ticker.Stop()
	for {
		logging.KeepLive(controls, live, logger, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := live.Refresh(ctx); err != nil {
				logger.Warn("settings: read failed, keeping the last known values",
					"err", err, "consecutive_failures", live.Failures())
			}
		}
	}
}

// runHousekeeping sweeps the panel's own tables until the context ends.
//
// Hourly rather than daily: the pass is a few bounded DELETEs against
// indexed columns, and an hourly cadence means a long-running panel
// never accumulates more than an hour of slack, while one restarted
// nightly behaves identically.
//
// A quiet pass says nothing. A log line every hour reporting that
// nothing was deleted is how a log stops being read, and this table is
// one a customer now sees.
func runHousekeeping(ctx context.Context, store *panel.Store, logger *slog.Logger) {
	const every = time.Hour

	sweep := func() {
		// Its own timeout. The pass is bounded work, and one that hung
		// would otherwise hold a connection until the process stopped.
		passCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()

		report, err := store.Housekeeping(passCtx)
		if err != nil {
			logger.Warn("panel: housekeeping did not finish",
				"err", err, logging.In(logging.CategoryError))
			return
		}
		if report.Total() > 0 {
			logger.Info("panel: housekeeping",
				"login_attempts", report.LoginAttempts,
				"dev_access", report.DevAccess,
				"logs", report.Logs,
				"operations", report.Operations,
				"range_refresh_requests", report.RangeRefreshRequests)
		}
	}

	sweep()

	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sweep()
		}
	}
}

// databaseIsLocal reports whether the DSN points at this machine.
//
// It changes nothing that is measured. The panel cannot see the
// database's disk either way - finding a data directory needs a
// privilege panel_user does not have and must not be given - and this
// only decides which of two true sentences the health page prints: that
// the database's files are probably on one of the filesystems shown, or
// that they are on a machine none of those numbers describe.
//
// A unix socket has no host at all, which pgx reports as a path
// beginning with "/". That is the most local a database can be.
func databaseIsLocal(dsn string) bool {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		// Unreachable in a running panel: the same DSN was already
		// parsed to open the pool. Answering "not local" rather than
		// guessing, because the sentence it selects is the one that
		// claims less.
		return false
	}
	host := cfg.ConnConfig.Host
	return strings.HasPrefix(host, "/") ||
		host == "localhost" || host == "127.0.0.1" || host == "::1" || host == ""
}

// executableDir is the directory this binary runs from, or "" when the
// system will not say - in which case the wizard falls back to install.sh's
// default and the command it prints is a default rather than a fact.
func executableDir() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return filepath.Dir(path)
}

// absDir is the absolute directory of path, or "" when it cannot be made
// absolute.
func absDir(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	return filepath.Dir(abs)
}

// sealAfter is how long the panel runs before it seals the authenticator
// secrets it finds in clear.
//
// A release whose services do not come back is put back by the upgrader
// within relupdate.HealthWindow, thirty seconds, and the panel put back may
// be one from before 2026-12-25: it takes a sealed secret for a plain one
// and answers every right code with "wrong". Ten minutes is far past the
// last moment that can happen.
const sealAfter = 10 * time.Minute

// keepSecondFactorsSealed seals the clear secrets sealAfter the start, and
// hourly from then on: a restored backup brings clear rows to a panel that
// has been up for weeks. A quiet pass says nothing.
func keepSecondFactorsSealed(ctx context.Context, seal func(context.Context) (int, error), logger *slog.Logger) {
	timer := time.NewTimer(sealAfter)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		passCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		n, err := seal(passCtx)
		cancel()
		if err != nil {
			logger.Warn("panel: sealing the second-factor secrets did not finish",
				"err", err, logging.In(logging.CategoryError))
		}
		if n > 0 {
			logger.Info("panel: second-factor secrets sealed", "count", n)
		}
		timer.Reset(time.Hour)
	}
}
