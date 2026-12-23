// Package settings lets a running service read the operational values
// the panel writes, without a restart and without a config file edit.
//
// It is the other half of internal/panel's settings table. The panel
// validates and writes; this reads, caches, and hands a service values
// it can swap in while serving. Between them they are what makes "fix it
// from the panel" mean something other than "edit a file over SSH".
//
// # Why a service may read this table at all
//
// Every service in this project runs with a database role scoped to what
// it does: the collector writes traffic_snapshots, the beacon inserts
// into beacon_events and nothing else, the read API cannot write at all.
// Reading settings needs one more grant:
//
//	GRANT SELECT ON panel_settings TO beacon_writer;
//
// That is a deliberate, minimal widening. It is one table, read-only,
// containing no personal data and no credentials - it does not let the
// beacon read analytics, users, sessions or tokens. The alternative
// designs are worse: fetching over HTTP would add an authentication
// surface to a process the whole internet can already reach, and having
// the panel write a snapshot file would add a synchronisation problem
// with no compensating benefit.
//
// # The failure mode, decided rather than discovered
//
// When the read fails, the last known values are kept. Not the defaults.
// A service that reset a customer's tuning to defaults during a database
// blip would be worse than one running on a stale value, and far harder
// to notice - the numbers would simply start being different, with
// nothing in the logs to say why.
package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DefaultInterval is how often a service re-reads. A minute is short
// enough that a support call does not wait on it and long enough that
// four services polling cost nothing measurable.
const DefaultInterval = time.Minute

// Config configures a Source.
type Config struct {
	// Interval between reads. Zero means DefaultInterval.
	Interval time.Duration
	// Logger receives the one line a failed read produces. Nil uses the
	// default logger.
	Logger *slog.Logger
	// Now supplies the clock, for tests.
	Now func() time.Time
}

// Source is a service's cached view of the settings table.
//
// Safe for concurrent use: a request handler reads it while the
// refresher writes it, which is the whole point.
type Source struct {
	pool     *pgxpool.Pool
	interval time.Duration
	logger   *slog.Logger
	now      func() time.Time

	mu sync.RWMutex
	// values is keyed by "key\x00site". The separator is a NUL because
	// neither a key nor a site id can contain one - keys come from a
	// closed registry and site ids are validated against a character
	// set - so no two different pairs can collide into one entry.
	values map[string]json.RawMessage
	// updated is keyed the same way and holds panel_settings.updated_at
	// for each row.
	//
	// # Why a service needs the time a setting was written
	//
	// Because one of these settings changes what is collected about a
	// stranger. privacy.ip_storage moving from masked to full means more
	// personal data from the next request on, and the disclosure the
	// beacon serves derives from the mode in force - so it changes
	// underneath a visitor who read it yesterday, silently, with nothing
	// on the page saying the sentences are new.
	//
	// The column was always there and this query never read it. Reading
	// it lets the disclosure carry "in force since", which is what makes
	// a change detectable by the person it is about and by a customer's
	// own page polling the JSON endpoint.
	//
	// A key with no row has no entry here: absent is the honest answer,
	// because the value then comes from the service's config file and
	// this table never carried a date for it. Inventing one - install
	// time, process start - would be a date about something else.
	updated map[string]time.Time
	// loadedAt is when the cache last succeeded, so a service can say
	// how stale it is rather than pretending it is current.
	loadedAt time.Time
	// failures counts consecutive failed reads, so the log line can say
	// "still failing" instead of repeating itself identically.
	failures int
}

// New builds a Source and performs the first read.
//
// The first read is not fatal if it fails: a service that refuses to
// start because the settings table was briefly unreachable has turned a
// configuration convenience into an availability risk. It starts on the
// callers' defaults and picks the real values up on the next tick.
func New(ctx context.Context, pool *pgxpool.Pool, cfg Config) *Source {
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultInterval
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	s := &Source{
		pool:     pool,
		interval: cfg.Interval,
		logger:   cfg.Logger,
		now:      cfg.Now,
		values:   map[string]json.RawMessage{},
	}
	if err := s.Refresh(ctx); err != nil {
		s.logger.Warn("settings: first read failed, starting on defaults", "err", err)
	}
	return s
}

// Run refreshes on the interval until ctx is cancelled.
func (s *Source) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.Refresh(ctx); err != nil {
				// One line per failure rather than one per setting, and
				// it says how long the cache has been stale so the
				// reader can judge whether to care.
				s.logger.Warn("settings: read failed, keeping the last known values",
					"err", err, "consecutive_failures", s.Failures(), "stale_for", s.Age().Truncate(time.Second))
			}
		}
	}
}

// Refresh reads the table once.
//
// The cache is replaced only on success. A partial read - a query that
// failed halfway - must not leave a service with some settings current
// and some stale, because the combination is a state nobody designed.
func (s *Source) Refresh(ctx context.Context) error {
	rows, err := s.pool.Query(ctx,
		`SELECT key, site_id, value, updated_at FROM panel_settings`)
	if err != nil {
		s.recordFailure()
		return fmt.Errorf("settings: query: %w", err)
	}
	defer rows.Close()

	fresh := map[string]json.RawMessage{}
	freshUpdated := map[string]time.Time{}
	for rows.Next() {
		var key, site string
		var raw []byte
		var updatedAt time.Time
		if err := rows.Scan(&key, &site, &raw, &updatedAt); err != nil {
			s.recordFailure()
			return fmt.Errorf("settings: scan: %w", err)
		}
		fresh[cacheKey(key, site)] = json.RawMessage(raw)
		freshUpdated[cacheKey(key, site)] = updatedAt
	}
	if err := rows.Err(); err != nil {
		s.recordFailure()
		return fmt.Errorf("settings: read: %w", err)
	}

	// Replaced, never merged, and never guarded by a count. A successful
	// read that came back with fewer rows - or none - is an answer: the
	// panel deletes the row rather than storing a value that means
	// "default", so a setting that has gone away has to go away here
	// too. Merging would mean a customer could lower a limit and never
	// raise it again; skipping an empty result would mean the same for
	// the last setting a deployment clears, which is the ordinary shape
	// of changing one's mind.
	//
	// This is not the same question as a refresh that failed. That one
	// returns above without touching the cache, and the test named for
	// it says why.
	s.mu.Lock()
	s.values = fresh
	s.updated = freshUpdated
	s.loadedAt = s.now()
	s.failures = 0
	s.mu.Unlock()
	return nil
}

// UpdatedAt is when this key's row was last written, and whether there
// is one.
//
// Falls back the way every other reader does - the site's own row first,
// then the deployment-wide one - so the time belongs to the value the
// service would actually read. Returning the global row's time beside a
// site's own value would be a date about a different setting.
func (s *Source) UpdatedAt(key, site string) (time.Time, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if site != "" {
		if at, ok := s.updated[cacheKey(key, site)]; ok {
			return at, true
		}
	}
	at, ok := s.updated[cacheKey(key, "")]
	return at, ok
}

func (s *Source) recordFailure() {
	s.mu.Lock()
	s.failures++
	s.mu.Unlock()
}

// Failures is how many consecutive reads have failed.
func (s *Source) Failures() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.failures
}

// Age is how long since the cache last loaded successfully. For the
// health page: a service running on hour-old settings should say so.
func (s *Source) Age() time.Duration {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.loadedAt.IsZero() {
		return 0
	}
	return s.now().Sub(s.loadedAt)
}

// Loaded reports whether any read has ever succeeded. False means every
// accessor is returning the caller's default.
func (s *Source) Loaded() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return !s.loadedAt.IsZero()
}

func cacheKey(key, site string) string { return key + "\x00" + site }

// raw resolves a key for a site, falling back to the deployment-wide
// row, mirroring panel.Store.GetSetting exactly. The two must agree, or
// the panel would show one value and the service would use another.
func (s *Source) raw(key, site string) (json.RawMessage, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if site != "" {
		if value, ok := s.values[cacheKey(key, site)]; ok {
			return value, true
		}
	}
	value, ok := s.values[cacheKey(key, "")]
	return value, ok
}

// Int returns a bounded integer setting, or fallback.
//
// The bounds are checked here as well as when the panel writes. A row
// written by an older build, or edited in the database by hand, must not
// be able to hand a running service a value outside what it was written
// against - the same reasoning that bounds argon2 cost parameters when
// reading back a stored hash.
func (s *Source) Int(key, site string, fallback, min, max int) int {
	raw, ok := s.raw(key, site)
	if !ok {
		return fallback
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return fallback
	}
	if n < min || n > max {
		return fallback
	}
	return n
}

// Limit returns one admission limit: the number stored in the panel, or
// the configuration file's where there is none.
//
// A stored 0 is "there is none". The settings page draws 0 for a limit
// nobody has set and says the file's value applies, while the limiter
// reads 0 as no limit at all - so saving that page as it stood used to
// take away the limit the file had put there. Whoever does want no limit
// writes 0 in the file.
func (s *Source) Limit(key string, fromFile, max int) int {
	if n := s.Int(key, "", 0, 0, max); n > 0 {
		return n
	}
	return fromFile
}

// String returns a string setting bounded to one of admissible, or
// fallback. Passing a nil admissible set accepts any string up to a
// sane length.
func (s *Source) String(key, site, fallback string, admissible []string) string {
	raw, ok := s.raw(key, site)
	if !ok {
		return fallback
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return fallback
	}
	if len(value) > 1024 {
		return fallback
	}
	if admissible == nil {
		return value
	}
	for _, allowed := range admissible {
		if value == allowed {
			return value
		}
	}
	return fallback
}

// Bool returns a boolean setting, or fallback.
func (s *Source) Bool(key, site string, fallback bool) bool {
	raw, ok := s.raw(key, site)
	if !ok {
		return fallback
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return fallback
	}
	return value
}

// Until returns the end of a temporary state for a site - the moment an
// "until" setting stores - or the zero time when nothing is stored, the
// value is empty, or it does not parse.
//
// Unparseable is not in effect, and that is the direction that fails
// safe here: the panel only ever stores RFC3339 (see panel.KindUntil),
// so a value that does not parse was written by hand, and a service
// that read it as "paused forever" would stop recording on a typo.
func (s *Source) Until(key, site string) time.Time {
	text := s.String(key, site, "", nil)
	if text == "" {
		return time.Time{}
	}
	end, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}
	}
	return end
}

// Strings returns a list setting, or fallback.
//
// The returned slice is a copy: a caller that sorted or appended to the
// cached one in place would corrupt every later read, and the bug would
// look like the settings table changing on its own.
func (s *Source) Strings(key, site string, fallback []string) []string {
	value, _ := s.StringsFrom(key, site, fallback)
	return value
}

// StringsFrom is Strings, and whether the value came from the settings
// table - false when it is the fallback, whether because there is no row
// or because the row could not be used.
//
// The beacon reports which of the two its site list is (PLAN §W4, item
// 6): the setup wizard read only the table, and said "no sites yet" while
// the beacon accepted two from its file. The answer comes from the same
// call that picks the value, so it cannot describe a different decision.
func (s *Source) StringsFrom(key, site string, fallback []string) ([]string, bool) {
	raw, ok := s.raw(key, site)
	if !ok {
		return fallback, false
	}
	var value []string
	if err := json.Unmarshal(raw, &value); err != nil {
		return fallback, false
	}
	if len(value) > 1000 {
		return fallback, false
	}
	out := make([]string, len(value))
	copy(out, value)
	return out, true
}

// DefaultTimezone is the zone a panel cuts days in when neither the
// panel.timezone setting nor panel.toml names one. Here and not in the
// panel because the beacon has to arrive at the same day.
const DefaultTimezone = "Europe/Istanbul"

// Setting keys a service reads. These mirror internal/panel's registry,
// which is the writer; duplicating the names here rather than importing
// that package keeps the dependency pointing one way - a beacon that
// imported the panel would drag the panel's whole data layer into the
// one process the entire internet can reach.
//
// The two lists must agree. A key here that the panel does not define is
// a setting nobody can change; a key the panel defines that no service
// reads is a setting that does nothing. Both are caught by the test in
// internal/panel that walks the registry.
const (
	KeyBeaconSites = "beacon.sites"
	// KeyCollectionPausedUntil stops recording one site until a moment
	// (PLAN §4, #3). Read per site by both writers.
	KeyCollectionPausedUntil = "collection.paused_until"
	KeyCampaignDropParams    = "campaign.drop_params"
	KeyCampaignExtraParams   = "campaign.extra_params"
	KeyCampaignStoreClickID  = "campaign.store_click_ids"
	KeyLogLevel              = "logs.level"
	KeyLogVerboseUntil       = "logs.verbose_until"

	// W4a: the log tree's three ages. Offered by the panel since the
	// day panel_settings was added, read by no service until W4a - see
	// internal/logging/keep.go. internal/logging.LiveLifecycle is the
	// one reader.
	KeyLogArchiveAfterDays       = "logs.archive_after_days"
	KeyLogRetentionDays          = "logs.retention_days"
	KeyLogImportantRetentionDays = "logs.important_retention_days"
	KeyPrivacyIPStorage          = "privacy.ip_storage"

	// KeyPanelTimezone is the zone the panel cuts days in. The beacon
	// reads it because a visitor is counted once per such day.
	KeyPanelTimezone = "panel.timezone"

	// P3: the visitor-facing surface. The switch decides whether the
	// beacon serves the disclosure at all; the two addresses are what
	// the page can carry that only the operator knows.
	KeyPrivacyVisitorSurface = "privacy.visitor_surface"
	KeyPrivacyPolicyURL      = "privacy.policy_url"
	KeyPrivacyContact        = "privacy.contact"

	// analytics.retention_days was here until it moved to the services'
	// config files. It is the one setting in this project with legal
	// rather than operational weight, and it now takes reaching the
	// server to change - see internal/beacon.Config.RetentionPolicy.

	// A5.1 moved these out of the config files. The panel's registry
	// explains why these first: they are the repair catalogue's own top
	// entries.
	//
	// The limits are per service. One shared family would be a number
	// that cannot mean what it says - the collector sees every
	// connection to the site, the beacon only the visitors whose browser
	// ran the snippet.
	KeyTrustedProxies = "beacon.trusted_proxies"

	// The IP range dataset choices. See internal/ipsources for the
	// library these name, and internal/panel for the definitions.
	KeySourceCountry  = "sources.country"
	KeySourceASN      = "sources.asn"
	KeySourceFallback = "sources.fallback_order"

	KeyCollectorMaxConcurrent  = "collector.limits.max_concurrent"
	KeyCollectorMaxPerSecond   = "collector.limits.max_requests_per_second"
	KeyCollectorOverloadPolicy = "collector.limits.overload_policy"
	KeyCollectorThrottleQueue  = "collector.limits.throttle_queue_size"

	KeyBeaconMaxConcurrent  = "beacon.limits.max_concurrent"
	KeyBeaconMaxPerSecond   = "beacon.limits.max_requests_per_second"
	KeyBeaconOverloadPolicy = "beacon.limits.overload_policy"
	KeyBeaconThrottleQueue  = "beacon.limits.throttle_queue_size"

	// A5.2: the settings that stop an attack. All four are pure data
	// consulted per connection or per flush, which is what makes them
	// honestly live - the rest of [asn_lookup] is not, and stays in the
	// file.
	KeyBlockedCountries  = "collector.blocked_countries"
	KeyBlockedASNs       = "collector.blocked_asns"
	KeyKnownBotASNs      = "collector.known_bot_asns"
	KeyApplyASNToScoring = "collector.apply_asn_to_scoring"
)

// The highest admission limits that mean anything, for the panel that
// stores them and the two services that apply them. One set, because a
// service ignores a number above its own ceiling and keeps the file's:
// a panel that allowed more would save a limit nobody applies.
const (
	MaxConcurrentLimit    = 100_000
	MaxPerSecondLimit     = 1_000_000
	MaxThrottleQueueLimit = 10_000
)
