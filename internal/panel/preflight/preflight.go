package preflight

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/backup"
	"github.com/cruciblelab/crucible-analytic/internal/botdata"
	"github.com/cruciblelab/crucible-analytic/internal/devgate"
	"github.com/cruciblelab/crucible-analytic/internal/diskspace"
	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
	"github.com/cruciblelab/crucible-analytic/internal/tokenkey"
)

// Preflight is the list of things that cannot be done from the panel,
// and the machinery that checks whether they were done.
//
// It closes the setup wizard. Everything before it is a form somebody
// fills in; this is the part that says "these need a shell on the
// server", lists them, and then - the part that matters - actually
// verifies each one rather than asking the installer to confirm they
// remember doing it.
//
// A checklist nobody verifies is a checklist everybody ticks. The whole
// value here is that pressing the button runs real queries, stats real
// directories and makes real requests, so "kuruldu" is an observation
// rather than a claim.
//
// Two of the checks are deliberately *negative*: they assert the panel
// role cannot read the analytics tables and the API role cannot write.
// Those are the isolation the entire design rests on, and a deployment
// where somebody granted a bit too much would otherwise look perfectly
// healthy right up until it mattered.

// CheckStatus is the outcome of one check.
type CheckStatus string

const (
	// CheckPass means the check ran and the deployment is correct.
	CheckPass CheckStatus = "pass"
	// CheckFail means the check ran and found something wrong.
	CheckFail CheckStatus = "fail"
	// CheckWarn means something worth knowing that does not block
	// handover.
	CheckWarn CheckStatus = "warn"
	// CheckSkip means the check could not run at all - usually because
	// it was not configured. Deliberately distinct from pass: "we looked
	// and it was fine" and "we did not look" are different facts, the
	// same distinction this project keeps everywhere else.
	CheckSkip CheckStatus = "skip"
)

// CheckSeverity says whether a failure blocks completing the wizard.
type CheckSeverity string

const (
	// SeverityRequired blocks handover. The deployment does not work, or
	// does not work safely, without it.
	SeverityRequired CheckSeverity = "required"
	// SeverityRecommended is shown and does not block. Someone may have
	// a good reason.
	SeverityRecommended CheckSeverity = "recommended"
)

// CheckResult is one line of the final list.
type CheckResult struct {
	ID       string        `json:"id"`
	Label    string        `json:"label"`
	Severity CheckSeverity `json:"severity"`
	Status   CheckStatus   `json:"status"`
	// Detail says what was actually found, in Turkish. Never just
	// "failed": the installer is standing at a terminal and needs to know
	// what to look at.
	Detail string `json:"detail"`
	// Fix is the exact command to run on the server. Copy-pasteable, or
	// it is documentation rather than help.
	Fix string `json:"fix,omitempty"`
}

// Checker runs the checks. It holds the one thing they need and nothing
// else: a database pool.
//
// It takes a pool rather than the panel's Store deliberately. Preflight
// asks questions no other part of the panel asks - what a *different*
// role may do, which tables exist in a schema the panel cannot read -
// and expressing those as Store methods would have grown the panel's
// data API by a dozen functions that only ever serve one page. A narrow
// type with its own pool keeps them where they belong, and keeps this
// package from importing the panel at all.
type Checker struct {
	pool *pgxpool.Pool
}

// New returns a Checker.
//
// # What used to be a second argument, and why it is gone
//
// It took ipTokenKeyConfigured, a boolean the caller was supposed to
// know. The comment beside it explained the shape well - the key lives
// in the collector's configuration and the panel must never be in a
// position to read it - and the explanation was the trap: nothing in
// production ever passed true, because nothing could. cmd/panel read it
// from a store field that no production code set.
//
// So this check reported "no key configured" on every installation there
// has ever been, including the ones that had one. The question is now
// put to the services themselves through internal/tokenkey; see that
// package for the whole of it.
func New(pool *pgxpool.Pool) *Checker {
	return &Checker{pool: pool}
}

// Config tells the checks where to look.
//
// Everything is optional: an unset field turns its checks into CheckSkip
// rather than CheckFail, because "the installer did not tell us where
// the logs are" is not the same as "the logs are broken".
type Config struct {
	// LogDir is the root of the log tree.
	LogDir string
	// DataDir is any path on the volume the database writes to, for the
	// free-space check.
	DataDir string
	// BotDataPath is the known-bot fingerprint file the collector reads.
	// Empty turns its check into a skip rather than a failure - see the
	// rule at the top of this struct.
	BotDataPath string
	// ServiceURLs maps a service name to its /healthz.
	ServiceURLs map[string]string
	// APIURL is where the panel reads its numbers from, so that a panel
	// nobody gave service addresses to can still name the right one.
	APIURL string
	// SkipServices leaves the service questions out of the run, for a
	// caller that answers them another way (the Health page reads the
	// heartbeats). Clearing ServiceURLs instead said the addresses were
	// missing on a deployment that had them.
	SkipServices bool
	// Roles names the database roles to check grants for.
	Roles Roles
	// MinFreeBytes is the free space below which the disk check fails.
	// Zero takes DefaultMinFreeBytes.
	MinFreeBytes uint64
	// HTTPClient makes the health requests. Nil uses a client with a
	// short timeout - a wizard must not hang because a service is
	// wedged rather than merely down.
	HTTPClient *http.Client
	// DeveloperGate is the gate guarding the settings with legal weight.
	// Nil skips its check rather than reporting it missing: "the wizard
	// was not told" and "there is no developer password" are different
	// facts and must not print the same line.
	DeveloperGate *devgate.Gate
	// GuardedKeys names the settings the developer password protects, so
	// the check can say which ones are frozen when there is no password.
	//
	// Passed in rather than read from the settings package on purpose.
	// This package's whole job is inspecting a deployment, and a
	// deployment check that imports the panel drags the panel's store,
	// sessions and auth into every binary that wants to run one. The
	// list is three lines to supply at the call site and keeps this
	// package a leaf.
	GuardedKeys []string
	// SecondFactors answers how the authenticator secrets are stored.
	// A function rather than a query here for GuardedKeys' reason: the
	// secrets, and the key that opens them, are the panel's.
	SecondFactors func(context.Context) (SecondFactors, error)
	// Now supplies the clock, for tests.
	Now func() time.Time

	// BinDir is the directory this deployment's binaries are in, so a
	// command the wizard prints names the binary the installer has.
	// cmd/panel fills it from its own executable's directory: install.sh
	// puts all of them in one place. Empty uses install.sh's default.
	//
	// Before W4 the commands said "go run ./cmd/devpass" - a source tree
	// the customer does not have, a Go toolchain they need not have.
	BinDir string
	// ConfigDir is the directory the services' configuration files are
	// in, filled from the panel's own -config path for the same reason:
	// install.sh puts all five side by side. Empty uses its default.
	ConfigDir string
}

// The release package's install script, as the wizard names it.
//
// The schema, the roles and the grants are applied by it, from the
// unpacked package: none of the three is installed onto the machine, and
// the commands the wizard printed before W4 named files that only exist
// in this repository (internal/*/schema.sql, README's CREATE ROLE blocks,
// deploy/systemd). Re-running it is safe - its header says what it keeps.
const packageInstall = "Paketin açıldığı dizinde: sudo ./release/install.sh"

// The defaults install.sh uses, for a Config that was not told.
const (
	defaultBinDir    = "/opt/crucible-analytic/bin"
	defaultConfigDir = "/etc/crucible-analytic"
)

func (cfg Config) binary(name string) string {
	dir := cfg.BinDir
	if dir == "" {
		dir = defaultBinDir
	}
	return filepath.Join(dir, name)
}

func (cfg Config) configFile(name string) string {
	dir := cfg.ConfigDir
	if dir == "" {
		dir = defaultConfigDir
	}
	return filepath.Join(dir, name)
}

// The three commands the wizard prints in two places each - a check's
// fix and a manual step - written once.

func devpassCommand(cfg Config) string {
	return cfg.binary("devpass") + "  →  çıktıyı " + cfg.configFile("panel.toml") +
		" içinde [developer_gate] password_hash alanına yazın"
}

func ipKeyCommand(cfg Config) string {
	return cfg.binary("devpass") + " -ipkey  →  aynı değeri " + cfg.configFile("collector.toml") +
		" ve " + cfg.configFile("beacon.toml") + " içinde [privacy] ip_hash_key alanına yazın"
}

func logDirCommand(cfg Config) string {
	dir := cfg.LogDir
	if dir == "" {
		dir = "/var/log/crucible-analytic"
	}
	return fmt.Sprintf("mkdir -p %s && chown crucible: %s && chmod 700 %s", dir, dir, dir)
}

func botDataCommand(cfg Config) string {
	return cfg.binary("collector") + " -config " + cfg.configFile("collector.toml") +
		" -update-bot-data   (cron'a bağlayın)"
}

// Roles are the database roles a full deployment has.
type Roles struct {
	Collector string
	Beacon    string
	API       string
	Panel     string
}

// DefaultMinFreeBytes is the free-space floor. Two gigabytes is not
// generous; it is the point at which a full disk stops being
// hypothetical, and a full disk stops the collector - an analytics
// feature taking down the traffic path.
const DefaultMinFreeBytes = 2 << 30

// Run runs every check and returns the results, worst first so
// the thing needing attention is at the top of the list.
func (c *Checker) Run(ctx context.Context, cfg Config) []CheckResult {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 5 * time.Second}
	}
	if cfg.MinFreeBytes == 0 {
		cfg.MinFreeBytes = DefaultMinFreeBytes
	}

	// A nil Checker is treated as one that was told nothing, so a caller
	// that forgot to build one gets a page full of honest skips instead
	// of a panic on the last step of the setup wizard.
	if c == nil {
		c = &Checker{}
	}

	results := []CheckResult{
		c.checkPanelSchema(ctx),
		c.checkAnalyticsSchema(ctx),
		c.checkSelfMigratingColumns(ctx),
		c.checkSettingsGrant(ctx, cfg.Roles),
		c.checkPanelIsolation(ctx, cfg.Roles),
		c.checkAPIIsReadOnly(ctx, cfg.Roles),
		c.checkConnectionEncryption(ctx),
		c.checkNoBackgroundJobs(ctx),
		c.checkRetentionPolicies(ctx),
		c.checkConfiguredRolesExist(ctx, cfg.Roles),
		checkDeveloperPassword(cfg.DeveloperGate, cfg.GuardedKeys, cfg),
		c.checkIPTokenKey(ctx, cfg),
		checkBotData(cfg.BotDataPath, cfg.Now, cfg),
		checkLogDir(cfg.LogDir),
		checkFreeSpace(map[string]string{"veri": cfg.DataDir, "kayıt": cfg.LogDir}, cfg.MinFreeBytes),
		c.checkBackups(ctx, cfg.Now),
		checkSecondFactors(ctx, cfg),
	}
	if len(cfg.ServiceURLs) == 0 && !cfg.SkipServices {
		results = append(results, noServiceURLs(cfg.APIURL))
	}
	for _, name := range sortedKeys(cfg.ServiceURLs) {
		if cfg.SkipServices {
			break
		}
		results = append(results, checkService(ctx, cfg.HTTPClient, name, cfg.ServiceURLs[name]))
	}

	// Worst first: fail, then warn, then skip, then pass. An installer
	// reading top-down should meet the problem before the reassurance.
	rank := map[CheckStatus]int{CheckFail: 0, CheckWarn: 1, CheckSkip: 2, CheckPass: 3}
	sort.SliceStable(results, func(i, j int) bool { return rank[results[i].Status] < rank[results[j].Status] })
	return results
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Complete reports whether handover may proceed.
//
// Two rules, and the second was written down long before anything acted
// on it:
//
//   - **A recommended check never blocks**, whatever it found. Somebody
//     may have a reason, and a wizard that cannot be finished is a
//     wizard people work around.
//   - **A required check blocks when it failed or could not run.** A
//     warning does not. CheckWarn's own definition is "worth knowing
//     and does not block handover", and for a while this function said
//     otherwise - which nobody noticed until handover became the first
//     thing to consult it, and a log directory at 0755 made an
//     installation unhandoverable over a permission bit.
//
// Skip still blocks, and that is the distinction the whole package is
// built on: "we looked and it is imperfect" and "we could not look" are
// different facts, and only the second is a reason to stop.
func Complete(results []CheckResult) (bool, []CheckResult) {
	blocking := []CheckResult{}
	for _, r := range results {
		if r.Severity != SeverityRequired {
			continue
		}
		if r.Status == CheckFail || r.Status == CheckSkip {
			blocking = append(blocking, r)
		}
	}
	return len(blocking) == 0, blocking
}

// noDatabase is what a database check returns when the Checker was built
// without a pool.
//
// Skip and not fail: no connection means nothing was examined, and the
// deployment may be perfectly correct. Handover is still blocked,
// because these are required checks and Complete blocks on a required
// check that did not pass - which is exactly right for a wizard that
// could not look.
//
// It takes the half-built result rather than returning a fresh one so
// each check's ID, label and severity stay written down in exactly one
// place. A second list of database check IDs would be a mirror, and
// mirrors here drift.
func noDatabase(result CheckResult) CheckResult {
	result.Status = CheckSkip
	result.Detail = "Veritabanı bağlantısı olmadan çalıştırıldı; hiçbir şey incelenmedi."
	return result
}

// --- database checks ---

// panelTables is every table internal/panel/schema.sql creates.
//
// Package level so a test can read it. That test parses the schema file
// and refuses a mismatch, which is the only thing that keeps this list
// true: it was written with eight names and the schema had ten by the
// time anybody looked. A check reporting "all eight present" while two
// are missing is worse than no check - the wizard passes, handover or
// recovery then fails at runtime, and the page meant to catch it said
// everything was fine.
var panelTables = []string{
	"panel_users", "panel_sessions", "panel_site_members", "panel_audit_log",
	"panel_api_tokens", "panel_dev_access", "panel_login_attempts", "panel_settings",
	"panel_owner_claims", "panel_member_invites", "panel_recovery_codes", "panel_smtp",
	// B2. panel_logs is deliberately absent: it lives in
	// internal/logsink/schema.sql because four roles write it, and this
	// list is what internal/panel/schema.sql creates.
	"panel_operations",
}

func (c *Checker) checkPanelSchema(ctx context.Context) CheckResult {
	result := CheckResult{
		ID: "schema.panel", Severity: SeverityRequired,
		Label: "Panel tabloları uygulandı mı",
		Fix:   packageInstall + " (şemayı uygular; var olan veriye dokunmaz)",
	}
	if c.pool == nil {
		return noDatabase(result)
	}
	missing, err := c.missingTables(ctx, panelTables)
	if err != nil {
		result.Status, result.Detail = CheckFail, "Tablolar sorgulanamadı: "+err.Error()
		return result
	}
	if len(missing) > 0 {
		result.Status = CheckFail
		result.Detail = "Eksik tablo: " + strings.Join(missing, ", ")
		return result
	}
	result.Status, result.Detail = CheckPass,
		fmt.Sprintf("%d tablonun hepsi yerinde.", len(panelTables))
	return result
}

func (c *Checker) checkAnalyticsSchema(ctx context.Context) CheckResult {
	result := CheckResult{
		ID: "schema.analytics", Severity: SeverityRequired,
		Label: "Analitik tabloları ve hypertable'lar",
		Fix:   packageInstall + " (şemayı uygular; var olan veriye dokunmaz)",
	}
	if c.pool == nil {
		return noDatabase(result)
	}
	missing, err := c.missingTables(ctx, []string{"traffic_snapshots", "beacon_events"})
	if err != nil {
		result.Status, result.Detail = CheckFail, "Tablolar sorgulanamadı: "+err.Error()
		return result
	}
	if len(missing) > 0 {
		result.Status, result.Detail = CheckFail, "Eksik tablo: "+strings.Join(missing, ", ")
		return result
	}

	// A plain table where a hypertable was expected still accepts writes
	// and silently loses every reason TimescaleDB is here: chunk-level
	// retention, compression, and time-ordered scans.
	var hypertables int
	err = c.pool.QueryRow(ctx, `
		SELECT count(*) FROM timescaledb_information.hypertables
		WHERE hypertable_name IN ('traffic_snapshots', 'beacon_events')`).Scan(&hypertables)
	if err != nil {
		result.Status, result.Detail = CheckWarn, "TimescaleDB bilgisi okunamadı: "+err.Error()
		return result
	}
	if hypertables < 2 {
		result.Status = CheckFail
		result.Detail = fmt.Sprintf("Tablolar var ama %d/2 tanesi hypertable. Saklama ve sıkıştırma çalışmaz.", hypertables)
		return result
	}
	result.Status, result.Detail = CheckPass, "İki tablo da hypertable."
	return result
}

// selfMigratingColumns are the columns schema.columns asks for, by table:
// ones a schema file adds to a table that already existed.
var selfMigratingColumns = map[string][]string{
	"beacon_events": {"utm_source", "utm_medium", "utm_campaign", "click_source", "click_id"},
	"panel_users":   {"totp_last_step"},
}

// checkSelfMigratingColumns catches the failure this project has already
// had once: CREATE TABLE IF NOT EXISTS does nothing to a table that
// already exists, so a column added to a schema file reaches an existing
// deployment only if somebody re-ran the file.
func (c *Checker) checkSelfMigratingColumns(ctx context.Context) CheckResult {
	result := CheckResult{
		ID: "schema.columns", Severity: SeverityRequired,
		Label: "Şema dosyaları yeniden uygulandı mı (yeni sütunlar)",
		Fix:   packageInstall + " — kurulu sistemde: Sağlık → Şema yükseltmesi",
	}
	if c.pool == nil {
		return noDatabase(result)
	}
	var missing []string
	for table, columns := range selfMigratingColumns {
		for _, column := range columns {
			var exists bool
			// pg_catalog for the same reason as missingTables:
			// information_schema.columns is filtered by the current
			// user's privileges, and the panel deliberately has none on
			// beacon_events. Asked through information_schema, every
			// column of that table was missing on every real install.
			err := c.pool.QueryRow(ctx, `
				SELECT EXISTS (
					SELECT 1 FROM pg_catalog.pg_attribute a
					JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
					JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
					WHERE n.nspname = 'public' AND c.relname = $1
					  AND a.attname = $2 AND a.attnum > 0 AND NOT a.attisdropped)`,
				table, column).Scan(&exists)
			if err != nil {
				result.Status, result.Detail = CheckFail, "Sütunlar sorgulanamadı: "+err.Error()
				return result
			}
			if !exists {
				missing = append(missing, table+"."+column)
			}
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		result.Status = CheckFail
		result.Detail = "Eksik sütun: " + strings.Join(missing, ", ") +
			". Şema dosyaları kendi kendine göç eder; yeniden uygulamak yeterli."
		return result
	}
	result.Status, result.Detail = CheckPass, "Beklenen bütün sütunlar mevcut."
	return result
}

func (c *Checker) checkSettingsGrant(ctx context.Context, roles Roles) CheckResult {
	result := CheckResult{
		ID: "grants.live_settings", Severity: SeverityRecommended,
		Label: "Servisler ayarları okuyabiliyor mu",
	}
	if c.pool == nil {
		return noDatabase(result)
	}
	targets := map[string]string{"collector": roles.Collector, "beacon": roles.Beacon}

	var without []string
	var fixes []string
	checked := 0
	for _, name := range []string{"beacon", "collector"} {
		role := targets[name]
		if role == "" {
			continue
		}
		// A role that does not exist means this deployment never split
		// its roles - the check does not apply rather than failing. Saying
		// "beacon_writer cannot read settings" about a role nobody created
		// would send an installer looking for a grant on nothing.
		exists, err := c.roleExists(ctx, role)
		if err != nil {
			result.Status, result.Detail = CheckSkip, "Roller sorgulanamadı: "+err.Error()
			return result
		}
		if !exists {
			continue
		}
		checked++
		ok, err := c.roleHasPrivilege(ctx, role, "panel_settings", "SELECT")
		if err != nil {
			result.Status, result.Detail = CheckSkip, "Yetkiler sorgulanamadı: "+err.Error()
			return result
		}
		if !ok {
			without = append(without, role)
			fixes = append(fixes, fmt.Sprintf("GRANT SELECT ON panel_settings TO %s;", role))
		}
	}
	if checked == 0 {
		result.Status = CheckSkip
		result.Detail = "Ayrı servis rolleri bulunamadı; bu kurulum rolleri ayırmamış olabilir."
		return result
	}
	if len(without) > 0 {
		result.Status = CheckWarn
		result.Detail = strings.Join(without, ", ") + " ayarları okuyamıyor. Kurulum çalışır, " +
			"ama panelden yapılan ayar değişiklikleri bu servislere ulaşmaz — her değişiklik SSH ister."
		result.Fix = strings.Join(fixes, "\n")
		return result
	}
	result.Status, result.Detail = CheckPass, "Servisler panel_settings tablosunu okuyabiliyor."
	return result
}

// checkConnectionEncryption asks the database whether this connection is
// encrypted, and whether it needed to be.
//
// Asked of the server rather than read out of the DSN, because the DSN
// does not answer it. libpq's default sslmode is `prefer`, which tries
// TLS and *silently continues without it* when the server does not offer
// it - so a connection string with no sslmode at all produces an
// encrypted link to one server and a plaintext one to another, with
// nothing in the configuration to tell them apart and no error either
// way. pg_stat_ssl is the only place the truth is written down.
//
// Loopback and unix sockets pass unencrypted, and that is not laziness:
// those bytes never reach a network interface. inet_server_addr()
// returns NULL for a unix socket, which is the strongest form of local
// there is.
//
// Recommended rather than required. A deployment on one machine - which
// is what KURULUM.md describes and what most installations will be - is
// correct without TLS, and making this block handover would teach people
// that a red check is something to ignore.
func (c *Checker) checkConnectionEncryption(ctx context.Context) CheckResult {
	result := CheckResult{
		ID: "db.connection_encrypted", Severity: SeverityRecommended,
		Label: "Veritabanı bağlantısı şifreli (uzak sunucu için)",
	}
	if c.pool == nil {
		return noDatabase(result)
	}

	var encrypted bool
	var serverAddr *string
	err := c.pool.QueryRow(ctx, `
		SELECT coalesce((SELECT ssl FROM pg_stat_ssl WHERE pid = pg_backend_pid()), false),
		       -- host() rather than a cast. inet_server_addr() is an
		       -- inet, and ::text keeps the netmask: "127.0.0.1/32",
		       -- which no address parser accepts. The first version of
		       -- this check therefore called every loopback connection
		       -- remote and warned about it - a false alarm on the most
		       -- common deployment there is, which is precisely how a
		       -- check teaches people to ignore checks.
		       host(inet_server_addr())`).Scan(&encrypted, &serverAddr)
	if err != nil {
		result.Status, result.Detail = CheckSkip, "Bağlantı durumu sorgulanamadı: "+err.Error()
		return result
	}

	result.Status, result.Detail, result.Fix = encryptionVerdict(encrypted, serverAddr)
	return result
}

// encryptionVerdict maps the two facts to the three answers.
//
// Pulled out of the check because one of its three branches was
// unreachable on any developer machine: reaching it needs a database on
// another host, which a laptop with a local PostgreSQL does not have.
// The branch was therefore only ever exercised on CI - where it was
// correct, and where the *test* asserting the local branch had been
// failing for it, unnoticed, as one of two reasons the merge gate was
// red.
//
// A pure function needs neither a remote database nor a laptop's luck,
// so all three answers are covered on every run.
func encryptionVerdict(encrypted bool, serverAddr *string) (CheckStatus, string, string) {
	local := serverAddr == nil
	if !local {
		addr, parseErr := netip.ParseAddr(*serverAddr)
		local = parseErr == nil && (addr.IsLoopback() || addr.IsUnspecified())
	}

	switch {
	case encrypted:
		return CheckPass, "Bağlantı TLS ile şifreli.", ""
	case local:
		return CheckPass,
			"Veritabanı bu makinede; bağlantı ağ arayüzüne hiç çıkmıyor, şifreleme gerekmiyor.", ""
	default:
		return CheckWarn,
			"Veritabanı uzak bir sunucuda (" + *serverAddr + ") ve bağlantı şifresiz. " +
				"libpq'nun varsayılanı sslmode=prefer'dir: TLS'i dener, sunucu sunmuyorsa " +
				"sessizce şifresiz devam eder — yani yapılandırmada bunu gösteren hiçbir şey olmaz. " +
				"Veritabanı parolası ve her analitik satır ağdan açık geçiyor.",
			"DSN'lere sslmode=require ekleyin (sertifikayı da doğrulamak için verify-full), " +
				"ve sunucuda ssl = on olduğundan emin olun."
	}
}

// checkNoBackgroundJobs is the audit finding that surprised this project
// most, kept as a check because closing it once is not the same as it
// staying closed.
//
// TimescaleDB grants EXECUTE on add_job() to PUBLIC. Measured here on a
// real installation: panel_user - a role with no rights outside the
// panel_* tables, no CREATE anywhere and no superuser anything - called
// it and got a job back, owned by itself, on a schedule. A job outlives
// the session that made it, the connection pool, and a restart of the
// application. It is not privilege escalation, since it runs as its
// owner; it is persistence, which is what a back door is regardless of
// what privileges it carries.
//
// harden.sql revokes it. This asks whether one is there anyway - planted
// before the hardening existed, or by an upgrade that reinstalled the
// extension and put the default grants back.
func (c *Checker) checkNoBackgroundJobs(ctx context.Context) CheckResult {
	result := CheckResult{
		ID: "db.no_background_jobs", Severity: SeverityRequired,
		Label: "Hiçbir servis rolünün arka plan işi yok",
	}
	if c.pool == nil {
		return noDatabase(result)
	}

	var planted []string
	rows, err := c.pool.Query(ctx, `
		SELECT job_id::text || ' (' || proc_name || ', ' || owner::text || ')'
		FROM timescaledb_information.jobs
		WHERE owner::text IN ('collector','beacon_writer','analytics_reader','panel_user')
		ORDER BY job_id`)
	if err != nil {
		// A database without TimescaleDB has no such view, and that is a
		// different fact from "we looked and found none".
		result.Status, result.Detail = CheckSkip, "Arka plan işleri sorgulanamadı: "+err.Error()
		return result
	}
	defer rows.Close()
	for rows.Next() {
		var line string
		if scanErr := rows.Scan(&line); scanErr != nil {
			result.Status, result.Detail = CheckSkip, "Arka plan işleri okunamadı: "+scanErr.Error()
			return result
		}
		planted = append(planted, line)
	}
	if rows.Err() != nil {
		result.Status, result.Detail = CheckSkip, "Arka plan işleri okunamadı: "+rows.Err().Error()
		return result
	}

	if len(planted) > 0 {
		result.Status = CheckFail
		result.Detail = "Bir servis rolüne ait arka plan işi var: " + strings.Join(planted, ", ") +
			". Bu ürün hiçbir iş zamanlamaz; buradaki bir iş ya yanlışlıkla ya da kasten bırakılmıştır " +
			"ve süreç yeniden başlatılsa da çalışmaya devam eder."
		result.Fix = "SELECT delete_job(<job_id>); sonra " + packageInstall + " (release/sql/harden.sql'i yeniden uygular)"
		return result
	}
	result.Status, result.Detail = CheckPass, "Servis rollerine ait arka plan işi yok."
	return result
}

// checkPanelIsolation is a negative check, and one of the two most
// important lines in this list.
//
// The panel reads analytics through the read-only HTTP API precisely so
// that the component a customer logs into has no direct route to the
// traffic data. A deployment where somebody granted a little too much
// looks completely healthy until the day it matters.
func (c *Checker) checkPanelIsolation(ctx context.Context, roles Roles) CheckResult {
	result := CheckResult{
		ID: "grants.panel_isolation", Severity: SeverityRequired,
		Label: "Panel rolü analitik tablolara erişemiyor",
	}
	if c.pool == nil {
		return noDatabase(result)
	}
	if roles.Panel == "" {
		result.Status, result.Detail = CheckSkip, "Panel rol adı verilmedi."
		return result
	}

	var leaked []string
	for _, table := range []string{"traffic_snapshots", "beacon_events"} {
		for _, privilege := range []string{"SELECT", "INSERT", "UPDATE", "DELETE"} {
			ok, err := c.roleHasPrivilege(ctx, roles.Panel, table, privilege)
			if err != nil {
				result.Status, result.Detail = CheckSkip, "Yetkiler sorgulanamadı: "+err.Error()
				return result
			}
			if ok {
				leaked = append(leaked, fmt.Sprintf("%s ON %s", privilege, table))
			}
		}
	}
	if len(leaked) > 0 {
		result.Status = CheckFail
		result.Detail = roles.Panel + " rolünün olmaması gereken yetkileri var: " + strings.Join(leaked, ", ") +
			". Panel analitiği salt okunur HTTP API üzerinden okur; doğrudan erişim bu ayrımı ortadan kaldırır."
		result.Fix = fmt.Sprintf("REVOKE ALL ON traffic_snapshots, beacon_events FROM %s;", roles.Panel)
		return result
	}
	result.Status, result.Detail = CheckPass, "Panel rolü analitik tablolara erişemiyor."
	return result
}

// checkAPIIsReadOnly is the other negative check. The read API's
// read-only guarantee is a property of its database role, not of its
// code - and it is what makes a support token safe to hand out.
func (c *Checker) checkAPIIsReadOnly(ctx context.Context, roles Roles) CheckResult {
	result := CheckResult{
		ID: "grants.api_read_only", Severity: SeverityRequired,
		Label: "Okuma API'si gerçekten yazamıyor",
	}
	if c.pool == nil {
		return noDatabase(result)
	}
	if roles.API == "" {
		result.Status, result.Detail = CheckSkip, "API rol adı verilmedi."
		return result
	}

	var writable []string
	for _, table := range []string{"traffic_snapshots", "beacon_events", "panel_users", "panel_settings"} {
		for _, privilege := range []string{"INSERT", "UPDATE", "DELETE", "TRUNCATE"} {
			ok, err := c.roleHasPrivilege(ctx, roles.API, table, privilege)
			if err != nil {
				result.Status, result.Detail = CheckSkip, "Yetkiler sorgulanamadı: "+err.Error()
				return result
			}
			if ok {
				writable = append(writable, fmt.Sprintf("%s ON %s", privilege, table))
			}
		}
	}
	if len(writable) > 0 {
		result.Status = CheckFail
		result.Detail = roles.API + " rolü yazabiliyor: " + strings.Join(writable, ", ") +
			". Destek erişim token'ının güvenliği bu rolün yazamamasına dayanıyor."
		result.Fix = fmt.Sprintf("REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON ALL TABLES IN SCHEMA public FROM %s;", roles.API)
		return result
	}
	result.Status, result.Detail = CheckPass, "API rolü hiçbir tabloya yazamıyor."
	return result
}

func (c *Checker) checkRetentionPolicies(ctx context.Context) CheckResult {
	result := CheckResult{
		ID: "retention.configured", Severity: SeverityRecommended,
		Label: "Saklama süresi politikaları kurulu mu",
		// The services install the policy at startup and every hour after,
		// so a missing one is a service that has not run, or one whose
		// file keeps everything.
		Fix: "Collector ve beacon politikayı açılışta kendileri kurar: ikisini de başlatın. " +
			"Süre yapılandırma dosyalarındaki [retention] days değeridir, panelden değişmez.",
	}
	if c.pool == nil {
		return noDatabase(result)
	}
	var jobs int
	err := c.pool.QueryRow(ctx, `
		SELECT count(*) FROM timescaledb_information.jobs
		WHERE proc_name = 'policy_retention'
		  AND hypertable_name IN ('traffic_snapshots', 'beacon_events')`).Scan(&jobs)
	if err != nil {
		result.Status, result.Detail = CheckSkip, "TimescaleDB iş listesi okunamadı: "+err.Error()
		return result
	}
	if jobs == 0 {
		result.Status = CheckWarn
		result.Detail = "Hiçbir tabloda saklama politikası yok. İki analitik tablosu da sınırsız büyür; " +
			"dolan disk collector'ı durdurur ve ilk belirti sitenin yavaşlaması olur."
		return result
	}
	result.Status, result.Detail = CheckPass, fmt.Sprintf("%d saklama politikası kurulu.", jobs)
	return result
}

// missingTables returns which of want do not exist.
//
// pg_catalog, not information_schema, and the reason is the same one
// written out under roleHasPrivilege below - which was already there,
// two functions away, while this query did the exact thing it warns
// about.
//
// information_schema.tables lists only tables the current user holds
// some privilege on. The panel connects as panel_user, which by design
// holds none at all on traffic_snapshots or beacon_events: that
// isolation is the property the whole product rests on. So on every
// correctly installed deployment this check reported the two analytics
// tables as *missing*, the wizard's database step failed, and a failed
// required check blocks handover - meaning the developer could never
// give the deployment to its owner.
//
// It passed in development because the database there had been created
// by the role the tests connect as, so that role owned everything and
// information_schema showed it everything. The check was measuring the
// fixture.
//
// pg_class answers "does this table exist" for anybody who can connect,
// which is the question actually being asked. Whether the panel may
// *read* those tables is a different question, asked elsewhere with
// has_table_privilege, and the answer there is supposed to be no.
func (c *Checker) missingTables(ctx context.Context, want []string) ([]string, error) {
	rows, err := c.pool.Query(ctx, `
		SELECT c.relname FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
		  AND c.relname = ANY($1)`, want)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	found := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		found[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var missing []string
	for _, name := range want {
		if !found[name] {
			missing = append(missing, name)
		}
	}
	return missing, nil
}

// roleHasPrivilege asks PostgreSQL directly rather than reading
// information_schema.
//
// has_table_privilege answers for any role, where information_schema
// shows only grants the current user is party to - so the panel could
// not otherwise see what the beacon's role may do. A role that does not
// exist is reported as "no privilege" rather than as an error: a
// deployment that never created a separate collector role is a
// deployment where the check simply does not apply.
func (c *Checker) roleHasPrivilege(ctx context.Context, role, table, privilege string) (bool, error) {
	exists, err := c.roleExists(ctx, role)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}
	var has bool
	// Both arguments are bound parameters, not interpolated: the role
	// name reaches this from configuration, and configuration is input
	// like any other.
	if err := c.pool.QueryRow(ctx,
		`SELECT has_table_privilege($1, $2, $3)`, role, table, privilege).Scan(&has); err != nil {
		return false, err
	}
	return has, nil
}

// checkDeveloperPassword reports whether the settings with legal weight
// can be changed from the panel at all.
//
// Not required, and that is a considered choice rather than leniency.
// Without a developer password those settings stay at their defaults,
// and the defaults are the privacy-preserving values - masked addresses,
// ninety days, no raw click identifiers. A deployment that wants them
// frozen there has made a defensible decision, and a wizard that refused
// to finish would be pushing the installer to weaken it. What the check
// must not do is stay quiet: somebody will eventually try to change one
// of these and needs to know why they cannot.
func checkDeveloperPassword(gate *devgate.Gate, guarded []string, paths Config) CheckResult {
	result := CheckResult{
		ID: "config.developer_password", Label: "Geliştirici şifresi (hukuki ağırlıklı ayarlar)",
		Severity: SeverityRecommended,
	}
	if gate == nil {
		result.Status, result.Detail = CheckSkip, "Geliştirici kapısı bu kontrole verilmedi."
		return result
	}
	// An empty list is a skip, not a pass. It means the caller did not
	// tell us which settings the gate covers, and a line reading "0 ayar
	// şifre soruyor" would be a confident answer to a question nobody
	// asked.
	if len(guarded) == 0 {
		result.Status, result.Detail = CheckSkip,
			"Kapının koruduğu ayarların listesi bu kontrole verilmedi."
		return result
	}

	if !gate.Configured() {
		result.Status = CheckWarn
		result.Detail = fmt.Sprintf(
			"Tanımlı değil. Şu %d ayar varsayılanında donmuş durumda ve panelden değiştirilemez: %s",
			len(guarded), strings.Join(guarded, ", "))
		result.Fix = devpassCommand(paths)
		return result
	}
	if gate.HashIsShort() {
		result.Status = CheckWarn
		result.Detail = "Tanımlı ama hash, devpass'in ürettiğinden kısa. Dosyaya kopyalanırken sonu " +
			"kesildiyse doğru şifre de kabul edilmez. Yeniden üretip satırın tamamını yazın."
		result.Fix = devpassCommand(paths)
		return result
	}
	result.Status = CheckPass
	result.Detail = fmt.Sprintf("Tanımlı. %d ayar her değişiklikte şifre soruyor.", len(guarded))
	return result
}

// botDataStaleAfter is when a fetched fingerprint set starts being worth
// mentioning. Not an expiry: last month's fingerprints are far better
// than none, so this warns and never fails.
const botDataStaleAfter = 30 * 24 * time.Hour

// checkBotData reports the known-bot fingerprint set.
//
// This project ships no copy of that dataset - see internal/botdata for
// why - which makes "never fetched" an ordinary state and makes saying
// so the whole job of this check. A deployment that quietly has no
// known-bot signal is the failure mode; a deployment that knows it does
// not is fine.
//
// Recommended rather than required: the collector works without it, and
// blocking an installation over a third party's data would be the wrong
// trade.
func checkBotData(path string, now func() time.Time, paths Config) CheckResult {
	result := CheckResult{
		ID: "data.bot_fingerprints", Severity: SeverityRecommended,
		Label: "Bilinen bot parmak izleri getirildi mi",
		Fix:   botDataCommand(paths),
	}
	if path == "" {
		result.Status = CheckSkip
		result.Detail = "Panele bildirilmemiş: panel.toml'da bot_data_path yok. collector.toml'daki " +
			"[bot_data] path ile aynı dosyayı yazın; install.sh bunu kendisi yapar."
		return result
	}
	set, err := botdata.Load(path)
	if err != nil {
		result.Status = CheckFail
		result.Detail = "Dosya var ama okunamıyor: " + err.Error()
		return result
	}
	if !set.Fetched() {
		result.Status = CheckWarn
		result.Detail = "Hiç getirilmedi. Bu proje bu veri kümesini dağıtmıyor — kurulum " +
			"kendi makinesine, kaynağın kendi şartlarıyla indirir. Getirilene kadar " +
			"bilinen-bot sinyali yok; diğer sinyaller çalışmaya devam eder."
		return result
	}
	if now == nil {
		now = time.Now
	}
	age := now().Sub(set.FetchedAt)
	if age > botDataStaleAfter {
		result.Status = CheckWarn
		result.Detail = fmt.Sprintf("%d parmak izi var ama %d gün önce getirilmiş. "+
			"Eski liste yoktan iyidir; yine de tazelenmesi gerekir.",
			set.Len(), int(age.Hours()/24))
		return result
	}
	result.Status = CheckPass
	result.Detail = fmt.Sprintf("%d parmak izi, %d gün önce getirildi (kaynak: %s).",
		set.Len(), int(age.Hours()/24), set.Source)
	return result
}

// checkIPTokenKey asks the services, not a boolean somebody passed in.
//
// The whole of why is in internal/tokenkey: the answer used to come
// from a field no production code ever set, so this check skipped on
// every install and the panel refused full mode on every deployment.
//
// A service that has never run does not appear here at all, which is
// correct and is the case the old version could not express: a
// collector-only installation is ordinary, and demanding a key from a
// beacon nobody deployed would be demanding it forever.
func (c *Checker) checkIPTokenKey(ctx context.Context, paths Config) CheckResult {
	result := CheckResult{
		ID: "config.ip_token_key", Label: "IP jeton anahtarı (yalnız full mod için)",
		Severity: SeverityRecommended,
	}
	if c.pool == nil {
		return noDatabase(result)
	}
	fix := ipKeyCommand(paths) + ", sonra servisleri yeniden başlatın"

	reports, err := tokenkey.Reports(ctx, c.pool)
	if err != nil {
		result.Status = CheckWarn
		result.Detail = "Servislere sorulamadı: " + err.Error()
		result.Fix = fix
		return result
	}
	if len(reports) == 0 {
		// Not a failure: on a fresh install nothing has started yet, and
		// this check runs *during* that install. Saying "no key" here
		// would be reporting a missing configuration when the only
		// missing thing is a running service.
		result.Status = CheckSkip
		result.Detail = "Adres yazan hiçbir servis henüz kendini bildirmedi, yani " +
			"anahtarı olup olmadığı bilinmiyor. Collector (ve varsa beacon) bir kez " +
			"çalıştıktan sonra bu satır gerçek cevabı verir."
		result.Fix = fix
		return result
	}
	if missing := tokenkey.Missing(reports); len(missing) > 0 {
		// Skip rather than fail, because masked mode is a correct
		// deployment and this key is only needed to leave it. What
		// changed is that the sentence now names the services and says
		// which of the two things is wrong with each.
		result.Status = CheckSkip
		result.Detail = "Tanımlı değil: " + missingDetail(missing) +
			". Kurulum maskeli modda çalışır ve bu sorun değildir — anahtar yalnızca " +
			"full moda geçilmek istenirse gerekir."
		result.Fix = fix
		return result
	}
	result.Status = CheckPass
	result.Detail = readyDetail(reports) +
		" IP saklama biçimi full'e alınabilir; ham adres yine saklanmaz."
	return result
}

// missingDetail names each service and what it said.
//
// Two states with two different fixes: a service that reports no key
// needs one in its config file, and a service that reports nothing needs
// a newer build. A sentence that collapsed them would send half its
// readers to edit a file that is already correct.
func missingDetail(missing []tokenkey.Report) string {
	parts := make([]string, 0, len(missing))
	for _, r := range missing {
		switch r.State {
		case heartbeat.TokenKeyAbsent:
			parts = append(parts, r.Service+" anahtar bildirmiyor")
		default:
			parts = append(parts, r.Service+" bu bilgiyi hiç bildirmiyor (eski sürüm olabilir)")
		}
	}
	return strings.Join(parts, ", ")
}

// readyDetail names the services that did report one.
func readyDetail(reports []tokenkey.Report) string {
	names := make([]string, 0, len(reports))
	for _, r := range reports {
		names = append(names, r.Service)
	}
	return "Tanımlı (" + strings.Join(names, ", ") + ")."
}

// checkConfiguredRolesExist catches a typo in a role name.
//
// Without it, a misspelled role makes the two isolation checks silently
// inapplicable: has_table_privilege reports no privileges for a role
// nobody created, so "cannot read analytics" passes for a role that does
// not exist. The isolation would look verified when nothing was
// verified, which is the one outcome worse than an unverified check.
func (c *Checker) checkConfiguredRolesExist(ctx context.Context, roles Roles) CheckResult {
	result := CheckResult{
		ID: "grants.roles_exist", Severity: SeverityRecommended,
		Label: "Yapılandırılan roller veritabanında var mı",
	}
	if c.pool == nil {
		return noDatabase(result)
	}
	configured := map[string]string{
		"collector": roles.Collector, "beacon": roles.Beacon,
		"api": roles.API, "panel": roles.Panel,
	}

	var missing []string
	var named int
	for _, which := range []string{"collector", "beacon", "api", "panel"} {
		role := configured[which]
		if role == "" {
			continue
		}
		named++
		exists, err := c.roleExists(ctx, role)
		if err != nil {
			result.Status, result.Detail = CheckSkip, "Roller sorgulanamadı: "+err.Error()
			return result
		}
		if !exists {
			missing = append(missing, fmt.Sprintf("%s (%s)", role, which))
		}
	}
	if named == 0 {
		result.Status, result.Detail = CheckSkip, "Rol adı verilmedi."
		return result
	}
	if len(missing) > 0 {
		result.Status = CheckWarn
		result.Detail = "Yapılandırmada adı geçip veritabanında bulunmayan rol: " + strings.Join(missing, ", ") +
			". Yazım hatasıysa, o role bakan yetki kontrolleri hiçbir şeyi doğrulamadan geçer."
		result.Fix = `psql "$DSN" -c "\du"  # gerçek rol adlarını listeler`
		return result
	}
	result.Status, result.Detail = CheckPass, fmt.Sprintf("Adı geçen %d rolün hepsi mevcut.", named)
	return result
}

// roleExists reports whether a database role is defined.
func (c *Checker) roleExists(ctx context.Context, role string) (bool, error) {
	var exists bool
	err := c.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)`, role).Scan(&exists)
	return exists, err
}

// --- filesystem and service checks ---

func checkLogDir(dir string) CheckResult {
	result := CheckResult{
		ID: "logs.writable", Severity: SeverityRequired,
		Label: "Günlük kaydı dizini yazılabilir mi",
	}
	if dir == "" {
		result.Status = CheckSkip
		result.Detail = "Günlük dizini yapılandırılmamış; kayıtlar yalnızca stderr'e gidiyor."
		result.Fix = `beacon.toml → [logging] dir = "/var/log/crucible-analytic"`
		return result
	}

	info, err := os.Stat(dir)
	if err != nil {
		result.Status, result.Detail = CheckFail, dir+" okunamadı: "+err.Error()
		result.Fix = fmt.Sprintf("mkdir -p %s && chown crucible: %s && chmod 700 %s", dir, dir, dir)
		return result
	}
	if !info.IsDir() {
		result.Status, result.Detail = CheckFail, dir+" bir dizin değil."
		return result
	}

	// Actually write, rather than reading the mode and inferring. The
	// mode can look right while the filesystem is mounted read-only or
	// the process runs as another user.
	probe := filepath.Join(dir, ".crucible-preflight")
	if err := os.WriteFile(probe, []byte("ok"), 0o600); err != nil {
		result.Status, result.Detail = CheckFail, dir+" yazılabilir değil: "+err.Error()
		result.Fix = fmt.Sprintf("chown -R crucible: %s && chmod 700 %s", dir, dir)
		return result
	}
	_ = os.Remove(probe)

	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		result.Status = CheckWarn
		result.Detail = fmt.Sprintf("%s izinleri %o. Log satırları IP ve tarayıcı bilgisi taşır, yani kişisel veridir.", dir, perm)
		result.Fix = fmt.Sprintf("chmod 700 %s", dir)
		return result
	}
	result.Status, result.Detail = CheckPass, dir+" yazılabilir ve yalnızca sahibine açık."
	return result
}

// checkFreeSpace measures the volumes the deployment writes to.
//
// Both are checked, not one: the logs and the database are routinely on
// different volumes, and a check that looked only at the data directory
// would report plenty of room while the log volume filled - which is the
// one that fills first.
func checkFreeSpace(paths map[string]string, minFree uint64) CheckResult {
	result := CheckResult{
		ID: "disk.free", Severity: SeverityRecommended,
		Label: "Disk boş alanı",
	}
	if len(paths) == 0 {
		result.Status, result.Detail = CheckSkip, "Ölçülecek dizin verilmedi."
		return result
	}

	var reports []string
	var low []string
	var measured int
	for _, name := range sortedKeys(paths) {
		free, err := availableBytes(paths[name])
		if err != nil {
			reports = append(reports, fmt.Sprintf("%s: ölçülemedi (%v)", name, err))
			continue
		}
		measured++
		reports = append(reports, fmt.Sprintf("%s: %s boş", name, humanBytes(free)))
		if free < minFree {
			low = append(low, name)
		}
	}
	if measured == 0 {
		result.Status, result.Detail = CheckSkip, strings.Join(reports, "; ")
		return result
	}
	if len(low) > 0 {
		result.Status = CheckFail
		result.Detail = strings.Join(reports, "; ") +
			fmt.Sprintf(". %s birimi %s altında; dolan disk collector'ı durdurur.",
				strings.Join(low, ", "), humanBytes(minFree))
		result.Fix = "Saklama sürelerini kısaltın veya diski büyütün."
		return result
	}
	result.Status, result.Detail = CheckPass, strings.Join(reports, "; ")
	return result
}

// noServiceURLs is what the wizard says when nobody told it where the
// services are.
//
// It exists because the alternative was silence. checkService was
// written and tested, and cmd/panel never passed an address, so the
// loop above produced no results at all - fourteen checks about the
// database, the disk and the logs, and not one request to a service.
// Nothing in the list said a question was missing, which is the only
// kind of gap a checklist cannot show by itself.
//
// Recommended and a warning, not required and a skip, and the
// difference is the owner's own rule: do not block on something that
// is not doing real harm - warn, and leave it. A deployment whose
// services are all running is not broken because panel.toml does not
// list their addresses, and a wizard that could not be finished is one
// people work around. The other unset-configuration checks (the roles)
// block because what they leave unverified is the isolation the design
// rests on; an unasked health question leaves the deployment exactly as
// healthy as it was.
//
// The example names the address this panel already reads its numbers from.
// In a container 127.0.0.1 is the panel itself: the fixed example was right
// on a server, and on a stack pasting it turned this warning into a failure
// that stops the handover.
func noServiceURLs(apiURL string) CheckResult {
	// The example line in one literal, so release/ports_test.go can
	// check its port against the API's (H13: it said the beacon's).
	example := "api = \"http://127.0.0.1:8082/healthz\""
	if apiURL != "" {
		example = fmt.Sprintf("api = %q", strings.TrimSuffix(apiURL, "/")+"/healthz")
	}
	return CheckResult{
		ID: "service.configured", Severity: SeverityRecommended, Status: CheckWarn,
		Label: "Servislerin ayakta olup olmadığı",
		Detail: "Servislerin adresleri verilmedi, o yüzden hiçbirine istek yapılmadı. " +
			"Bu liste collector, beacon ve API hakkında hiçbir şey söylemiyor.",
		Fix: "panel.toml'a [service_urls] bölümünü ekleyin, örn: " + example,
	}
}

func checkService(ctx context.Context, client *http.Client, name, url string) CheckResult {
	// The operator's name for the service, and the unit it stands for:
	// "api" is what panel.example.toml calls the read API.
	unit := "crucible-" + name
	if name == "api" {
		unit = "crucible-analytics-api"
	}
	result := CheckResult{
		ID: "service." + name, Severity: SeverityRequired,
		Label: name + " servisi çalışıyor mu",
		// Not "status && start": status fails for a stopped unit, so the
		// start never ran.
		Fix: fmt.Sprintf("systemctl start %s; systemctl status %s", unit, unit),
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		result.Status, result.Detail = CheckSkip, "Geçersiz adres: "+err.Error()
		return result
	}
	resp, err := client.Do(req)
	if err != nil {
		result.Status, result.Detail = CheckFail, url+" adresine ulaşılamadı: "+err.Error()
		return result
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		result.Status, result.Detail = CheckFail, fmt.Sprintf("%s HTTP %d döndü.", url, resp.StatusCode)
		return result
	}
	result.Status, result.Detail = CheckPass, url+" yanıt veriyor."
	return result
}

// checkBackups asks the backup feature what it has done.
//
// # What it said before
//
// "Bu sistem yedek almaz ve alınıp alınmadığını kontrol edemez", on every
// deployment. It was true when it was written: nothing in the system took
// backups. Then F1 built them - a queue the panel writes, the upgrader
// that takes them, a catalogue - and this check went on saying the
// feature did not exist, to an installer standing next to a backup taken
// the day before (W4, item 2).
//
// # What it asks
//
// The catalogue first: the newest file still on the disk, and what its
// last check found. Then the queue: whether the newest attempt to take
// one failed after it, and whether it failed because no directory is
// configured - the one cause with a fix in a file the panel cannot read.
// Then the upgrader's policy row, which says whether an upgrader has run
// at all. A deployment with none of the three has asked for nothing yet,
// and the check says how to.
//
// A warning, never a failure, whatever it finds. Somebody may back the
// database up with their own tooling, and handover is not this check's
// to block.
//
// Dates and nothing else. No size: the check is on every site owner's
// health page, and the deployment's backup size is the other customers'
// volume as well (W1c withheld it for the same reason).
func (c *Checker) checkBackups(ctx context.Context, now func() time.Time) CheckResult {
	result := CheckResult{
		ID: "backup.configured", Severity: SeverityRecommended,
		Label: "Yedekleme",
		Fix:   "Panelden: Sağlık → Yedekler → Yedek al",
	}
	if c.pool == nil {
		return noDatabase(result)
	}
	if now == nil {
		now = time.Now
	}
	day := func(t time.Time) string { return t.UTC().Format("2006-01-02") }

	list, err := backup.List(ctx, c.pool)
	if err != nil {
		result.Status, result.Detail = CheckSkip, "Yedek kataloğu okunamadı: "+err.Error()
		return result
	}
	take, err := backup.LatestTake(ctx, c.pool)
	if err != nil {
		result.Status, result.Detail = CheckSkip, "Yedek istekleri okunamadı: "+err.Error()
		return result
	}

	var newest *backup.Backup
	missing := 0
	for i := range list {
		switch {
		case list[i].State != "present":
			missing++
		case newest == nil:
			// List is newest first.
			newest = &list[i]
		}
	}

	failedSince := func(t time.Time) bool {
		return take != nil && take.State == backup.StateFailed && take.RequestedAt.After(t)
	}

	if newest != nil {
		taken := day(newest.TakenAt)
		switch {
		case newest.VerifyProblems != "":
			result.Status = CheckWarn
			result.Detail = "En yeni yedek (" + taken + ") doğrulamada sorun buldu; ne bulduğu " +
				"Sağlık → Yedekler'de yazıyor."
			result.Fix = "Yeni bir yedek alıp doğrulayın: Sağlık → Yedekler"
		case failedSince(newest.TakenAt):
			result.Status = CheckWarn
			result.Detail = "En yeni yedek " + taken + " tarihli; ondan sonraki yedek isteği " +
				"başarısız oldu. Sebebi Sağlık → Yedekler'de yazıyor."
			result.Fix = "Sağlık → Yedekler'deki hatayı giderip yeniden yedek alın"
		case newest.VerifiedAt == nil:
			result.Status = CheckPass
			result.Detail = "En yeni yedek " + taken + " tarihli; hiç doğrulanmadı " +
				"(Sağlık → Yedekler → Doğrula)."
		default:
			result.Status = CheckPass
			result.Detail = "En yeni yedek " + taken + " tarihli ve " +
				day(*newest.VerifiedAt) + " tarihinde doğrulandı."
		}
		return result
	}

	result.Status = CheckWarn
	switch {
	case missing > 0:
		result.Detail = fmt.Sprintf("Katalogdaki %d yedeğin hiçbirinin dosyası artık diskte değil. "+
			"Analitik geçmişi şu anda tek kopya.", missing)
	case take.NotConfigured():
		result.Detail = "Yedek istendi, ama yükselticide yedek dizini yapılandırılmamış; " +
			"istek bu sebeple bitti."
		result.Fix = "upgrader.toml'da [backup] dir yazın (systemd altında " +
			"/var/lib/crucible-analytic altında), sonra Sağlık → Yedekler → Yedek al"
	case take != nil && take.State == backup.StateFailed:
		result.Detail = "Henüz yedek yok; son yedek isteği başarısız oldu. Sebebi " +
			"Sağlık → Yedekler'de yazıyor."
		result.Fix = "Sağlık → Yedekler'deki hatayı giderip yeniden yedek alın"
	case !c.upgraderHasRun(ctx):
		result.Detail = "Henüz yedek yok, ve yedekleri alan yükseltici bu sürüm " +
			"kurulduğundan beri hiç çalışmamış."
		result.Fix = "systemctl enable --now crucible-upgrader.timer"
	default:
		result.Detail = "Henüz yedek alınmamış. Bu sistem yedek alabilir: Sağlık → Yedekler'den " +
			"istenir, yükseltici upgrader.toml'daki [backup] dir dizinine yazar."
	}
	return result
}

// upgraderHasRun reports whether an upgrader has ever written its policy
// row. A row it cannot read counts as run: the sentence for "never ran"
// sends somebody to start a timer, and that is the wrong errand to send
// them on for a read error.
func (c *Checker) upgraderHasRun(ctx context.Context) bool {
	policy, err := backup.ReadPolicy(ctx, c.pool)
	return err != nil || policy.Known()
}

func humanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for size := n / unit; size >= unit; size /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// bootstrapKeys are the collector.toml keys the database cannot hold,
// named the way the file spells them. Held against collector.Config's
// own toml tags by TestTheBootstrapKeysAreTheCollectorsKeys: the step
// used to say "sekiz anahtar", list six, and name a file called
// crucible.toml that no installation has.
//
// Written as table.key, the way the file nests them: the old list named
// listen_addr and timescale_dsn as if they were top-level, and they live
// under [network] and [storage].
var bootstrapKeys = []string{"site_id", "mode", "network.listen_addr", "network.backend_addr",
	"tls", "storage.timescale_dsn"}

func bootstrapKeysText() string {
	parts := make([]string, len(bootstrapKeys))
	for i, key := range bootstrapKeys {
		parts[i] = bootstrapKeyText(key)
	}
	return strings.Join(parts, ", ")
}

// bootstrapKeyText is one of bootstrapKeys the way a reader finds it in
// the file: "[network] listen_addr", "[tls]", "site_id".
func bootstrapKeyText(key string) string {
	table, name, nested := strings.Cut(key, ".")
	switch {
	case nested:
		return "[" + table + "] " + name
	case key == "tls":
		return "[tls]"
	default:
		return key
	}
}

// ManualStep is something the panel can never do, listed at the end of
// the wizard so the installer knows what is still theirs.
//
// Separate from CheckResult because these are not pass or fail - they
// are the boundary of what a web page can reach. A panel cannot renew a
// TLS certificate, cannot write a systemd unit, and cannot restore a
// backup, and pretending otherwise in a checklist would be the same
// dishonesty as a progress bar that fills on a timer.
type ManualStep struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Why says what makes it impossible from the panel, in one sentence.
	// Without it the list reads as an arbitrary set of chores.
	Why string `json:"why"`
	// Command is what to run on the server, where there is one.
	Command string `json:"command,omitempty"`
	// CheckedBy names the automatic check that verifies this step, when
	// one exists. A step with no checker has to be confirmed by hand,
	// and the wizard says which is which rather than blurring them.
	CheckedBy string `json:"checked_by,omitempty"`
}

// ManualSteps is the list shown at the end of the setup wizard.
//
// Ordered as the work is actually done, not by importance: an installer
// reads this standing at a terminal, and a list they can work straight
// down is worth more than one sorted by severity.
func ManualSteps(cfg Config) []ManualStep {
	return []ManualStep{
		{
			ID: "db.install", Label: "PostgreSQL ve TimescaleDB kurulumu",
			Why:     "Panel, üzerinde çalıştığı veritabanını kuramaz.",
			Command: "apt install postgresql timescaledb-2-postgresql-16",
		},
		{
			ID: "db.roles", Label: "Veritabanı rolleri ve yetkileri",
			Why: "Rol ayrımı bu sistemin güvenlik temelinin yarısı, ve bir rol kendine " +
				"yetki veremez - verebilseydi ayrımın bir anlamı kalmazdı.",
			Command:   packageInstall + " (rolleri, var olanın parolasına dokunmadan, ve yetkileri kurar)",
			CheckedBy: "grants.panel_isolation, grants.api_read_only, grants.live_settings",
		},
		{
			ID: "db.schema", Label: "Şema dosyalarının uygulanması",
			Why: "Hiçbir servis DDL çalıştırmaz. Bu bilinçli: şema değişikliği, " +
				"çalışan bir sürecin kendi kendine yapabileceği bir şey olmamalı.",
			Command:   packageInstall + " (şemayı uygular; kurulu sistemde Sağlık → Şema yükseltmesi)",
			CheckedBy: "schema.panel, schema.analytics, schema.columns",
		},
		{
			ID: "data.bot_fingerprints", Label: "Bilinen bot parmak izlerinin getirilmesi",
			Why: "Bu veri kümesi bize ait değil ve bu proje onu dağıtmıyor - kurulum kendi " +
				"makinesine, kaynağın kendi şartlarıyla indirir. Ne zaman ve nasıl " +
				"tazeleneceği de kurulumun kararı; panel bir başkasının sunucusuna sizin " +
				"adınıza istek atmaz.",
			Command:   botDataCommand(cfg),
			CheckedBy: "data.bot_fingerprints",
		},
		{
			ID: "config.bootstrap", Label: "Collector'ın dosyadaki bağlantı anahtarları",
			Why: "Veritabanına nasıl ulaşılacağını veritabanına soramazsınız. DSN, dinleme " +
				"adresleri, TLS yolları ve site kimliği bu yüzden dosyada kalır.",
			Command: cfg.configFile("collector.toml") + ": " + bootstrapKeysText(),
		},
		{
			ID: "config.developer_password", Label: "Geliştirici şifresi hash'i",
			Why: "Hukuki ağırlığı olan ayarlar (IP saklama biçimi, saklama süreleri, " +
				"kampanya parametreleri) her değişiklikte ayrı bir şifre ister. O şifre " +
				"veritabanında değil yapılandırma dosyasında durur - kasıtlı olarak: " +
				"paneli ele geçiren bir şeyin erişemeyeceği tek yer orası. Düz metin " +
				"değil, hash yazılır.",
			Command:   devpassCommand(cfg),
			CheckedBy: "config.developer_password",
		},
		{
			ID: "config.ip_token_key", Label: "IP jeton anahtarı",
			Why: "Hiçbir modda ham IP adresi saklanmaz. Maskeli modda yalnız ağ " +
				"(IPv4 /24) yazılır ve anahtar gerekmez. full modda aynı maskeli ağın " +
				"yanına tam adresten türetilmiş anahtarlı bir jeton yazılır — aynı /24 " +
				"içindeki iki ziyaretçi ayrılabilir, adres yine diske inmez. Bu anahtar " +
				"iki serviste de birebir aynı olmalıdır; farklı olursa kesişim birleşimi " +
				"hatasız biçimde boş döner.",
			Command:   ipKeyCommand(cfg),
			CheckedBy: "config.ip_token_key",
		},
		{
			ID: "logs.dir", Label: "Günlük dizini ve izinleri",
			Why:       "Panel, kendi yazacağı dizini oluşturamaz - henüz çalışmıyor olabilir.",
			Command:   logDirCommand(cfg),
			CheckedBy: "logs.writable",
		},
		{
			ID: "systemd", Label: "systemd unit dosyaları",
			Why: "Panelin süreç başlatma yetkisi yoktur ve olmamalıdır - yalnızca temiz " +
				"çıkabilir, systemd yeniden başlatır. Başlatabilen bir onarım yüzeyi, " +
				"rastgele bir şey başlatan bir yüzeye çevrilebilirdi.",
			Command: packageInstall + " (birim dosyalarını paketin systemd/ dizininden kurar)",
			// service.configured and not the three per-service IDs.
			//
			// Those exist only for the services somebody named in
			// panel.toml, under whatever names they chose - so this
			// column used to promise "service.collector,
			// service.beacon, service.api" and a deployment could
			// produce none of them. The only reason the promise looked
			// kept is that the test asserting it passed all three names
			// in its own fixture: the test and the page agreed with
			// each other and neither agreed with a deployment.
			//
			// service.configured is the line that is always there. It
			// either says nobody was asked, or it is absent because the
			// per-service lines took its place.
			CheckedBy: "service.configured",
		},
		{
			ID: "tls", Label: "TLS sertifikası ve yenilemesi",
			Why:     "Sertifika dosya sistemindedir ve yenilemesi kök yetkisi ister.",
			Command: "certbot certonly --standalone -d example.com",
		},
		{
			ID: "proxy", Label: "Web sunucusunda /_ca/ yönlendirmesi",
			Why: "Beacon'ın sitenin kendi kaynağından sunulması gerekir; bunu yapan " +
				"yapılandırma sitenin web sunucusunda, bizde değil.",
			// The header line is the visitor: without it every one of
			// them is the web server, one address and one visitor.
			Command: "nginx: location /_ca/ { proxy_pass http://127.0.0.1:8081; " +
				"proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for; }",
		},
		{
			ID: "backup", Label: "Yedek dizini",
			Why: "Yedekleri yükseltici alır ve dosyaları upgrader.toml'daki dizine yazar; " +
				"panel o dosyayı okuyamaz. Dizin yazılmadan Sağlık → Yedekler'deki istek " +
				"\"yedek dizini yapılandırılmamış\" diye biter.",
			Command:   `upgrader.toml: [backup] dir = "/var/lib/crucible-analytic/yedek"`,
			CheckedBy: "backup.configured",
		},
		{
			ID: "disk", Label: "Disk alanı planlaması",
			Why:       "Dolan disk collector'ı durdurur, yani analitik özelliği trafik yolunu düşürür.",
			CheckedBy: "disk.free",
		},
	}
}

// UncheckedSteps returns the manual steps no automatic check covers.
//
// These are the ones the installer has to confirm by hand, and the
// wizard must show them as exactly that. A checklist that presents a
// verified item and an unverified one identically teaches the reader to
// trust neither.
func UncheckedSteps(cfg Config) []ManualStep {
	var out []ManualStep
	for _, step := range ManualSteps(cfg) {
		if step.CheckedBy == "" {
			out = append(out, step)
		}
	}
	return out
}

// errNoPath is what availableBytes returns for an empty path.
var errNoPath = errors.New("dizin verilmedi")

// availableBytes is the free-space measurement, now taken from
// internal/diskspace rather than from this package's own Statfs.
//
// # Why the local copy is gone
//
// This package used to carry disk_linux.go and disk_other.go: a Statfs
// reading f_bavail, correctly, with a non-Linux fallback that said so.
// Nothing was wrong with it. What was wrong was that F1 needed the same
// syscall with three more answers attached - total, used, and whether
// the path is its own mount point - and writing that beside this one
// would have left two Statfs calls in one repository.
//
// Two copies of a measurement drift, and they drift in one direction:
// the one somebody is looking at gets fixed, and the other goes on
// telling a different operator something else. The same argument this
// project already made about the GRANT block living in one file.
//
// The wrapper stays because this check's shape is its own: it wants one
// number and an error, and it reports "could not measure" rather than a
// zero, which is a distinction the caller below is built around.
func availableBytes(path string) (uint64, error) {
	if path == "" {
		return 0, errNoPath
	}
	s, err := diskspace.Read(path)
	if err != nil {
		return 0, err
	}
	if s.AvailBytes < 0 {
		return 0, errors.New("ölçüm negatif çıktı")
	}
	return uint64(s.AvailBytes), nil
}

// SecondFactors is how the accounts' authenticator secrets are stored.
type SecondFactors struct {
	// KeySet reports that the panel has a secret_key.
	KeySet bool
	// Enrolled is how many accounts have a second factor; Clear, how many
	// of those secrets are not encrypted; Unreadable, how many the
	// panel's key does not open.
	Enrolled, Clear, Unreadable int
}

// checkSecondFactors says whether a copy of the database would hand over
// the accounts' authenticator secrets, and whether the panel can read them.
//
// No counts: this is on every site owner's health page, and how many
// accounts the deployment has is the other customers' business (W1c).
//
// Recommended, never required. A deployment with no secret_key works, and
// its owner may leave it that way.
func checkSecondFactors(ctx context.Context, cfg Config) CheckResult {
	result := CheckResult{
		ID: "totp.sealed", Severity: SeverityRecommended,
		Label: "İki faktör anahtarları",
	}
	if cfg.SecondFactors == nil {
		result.Status, result.Detail = CheckSkip, "Bakılamadı: panel bu kontrole veritabanını vermedi."
		return result
	}
	st, err := cfg.SecondFactors(ctx)
	switch {
	case err != nil:
		result.Status, result.Detail = CheckSkip, "Hesaplar okunamadı: "+err.Error()
	case st.Unreadable > 0:
		result.Status = CheckFail
		result.Detail = "Bazı hesapların iki faktör anahtarı açılamıyor: " + cfg.configFile("panel.toml") +
			" içindeki secret_key, anahtarlar şifrelendiğindekinden farklı. Bu hesaplara telefondaki kodla girilemez."
		result.Fix = "Eski secret_key'i geri yazıp paneli yeniden başlatın (sırlar yedeğinde durur). Eskisi yoksa " +
			"bu kişiler bir kurtarma koduyla girip iki faktörü yeniden açar"
	case !st.KeySet && st.Enrolled > 0:
		result.Status = CheckWarn
		result.Detail = "secret_key tanımlı değil; iki faktör anahtarları veritabanında şifresiz duruyor. " +
			"Veritabanının bir kopyasını ele geçiren, bu kodları üretebilir."
		result.Fix = packageInstall + "  →  eksik anahtarı üretir; sonra paneli yeniden başlatın"
	case !st.KeySet:
		result.Status = CheckWarn
		result.Detail = "secret_key tanımlı değil. İki faktörü açan olursa anahtarı veritabanına şifresiz yazılır, " +
			"ve posta parolası kaydedilemez."
		result.Fix = packageInstall + "  →  eksik anahtarı üretir; sonra paneli yeniden başlatın"
	case st.Clear > 0:
		result.Status = CheckWarn
		result.Detail = "Bazı hesapların iki faktör anahtarı henüz şifresiz. Panel bunları açılışından kısa süre sonra, " +
			"sonra da saatte bir kendiliğinden şifreler; bir şey yapmanız gerekmez."
	default:
		result.Status = CheckPass
		result.Detail = "İki faktör anahtarları veritabanında şifreli; anahtarı yalnız " + cfg.configFile("panel.toml") + " içinde."
	}
	return result
}
