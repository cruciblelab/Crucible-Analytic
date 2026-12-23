package beacon

import (
	"fmt"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/cruciblelab/crucible-analytic/internal/limiter"
	"github.com/cruciblelab/crucible-analytic/internal/logging"
	"github.com/cruciblelab/crucible-analytic/internal/privacy"
	"github.com/cruciblelab/crucible-analytic/internal/retention"
	"github.com/cruciblelab/crucible-analytic/internal/settings"
	"github.com/cruciblelab/crucible-analytic/internal/siteid"
)

// paramNamePattern bounds a configured extra query parameter name.
// Narrow on purpose: the name is compared against what a browser sent,
// never interpolated anywhere, and keeping it to an obvious character
// set means a typo in the config is an error at startup rather than a
// parameter that silently never matches.
var paramNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// Config is the beacon's own TOML config, separate from both the
// collector's and the read API's because all three are separate
// processes with different database privileges: the collector writes
// traffic_snapshots, the API reads, and this writes beacon_events. Its
// DSN should name a role that can INSERT into beacon_events and nothing
// else.
type Config struct {
	ListenAddr string `toml:"listen_addr"`
	// PathPrefix is where /ca.js and /event mount. Empty means
	// DefaultPathPrefix.
	PathPrefix   string `toml:"path_prefix"`
	TimescaleDSN string `toml:"timescale_dsn"`
	// Sites is the allowlist of site_ids this beacon accepts. Required:
	// the snippet is public, so without it anyone could write rows under
	// any site name they liked.
	Sites []string `toml:"sites"`
	// TrustedProxies lists the CIDRs (or bare addresses) whose
	// X-Forwarded-For / X-Real-IP headers are believed. Set this to the
	// reverse proxy in front of the beacon and nothing else - see
	// ClientIPResolver for what goes wrong if it is set too broadly.
	TrustedProxies []string `toml:"trusted_proxies"`
	// AllowedOrigins narrows CORS; empty allows every origin, which is
	// safe for this endpoint - see Server.AllowedOrigins.
	AllowedOrigins []string        `toml:"allowed_origins"`
	Buffer         BufferConfig    `toml:"buffer"`
	Limits         LimitsConfig    `toml:"limits"`
	EventRate      EventRateConfig `toml:"event_rate"`
	ASNLookup      ASNLookupConfig `toml:"asn_lookup"`
	Campaign       CampaignConfig  `toml:"campaign"`
	Privacy        PrivacyConfig   `toml:"privacy"`
	Retention      RetentionConfig `toml:"retention"`
	Settings       SettingsConfig  `toml:"settings"`
	Logging        logging.Config  `toml:"logging"`
}

// PrivacyConfig decides what personal data reaches the disk. It mirrors
// the collector's section of the same name, and it has to: the two write
// the columns the crossover join compares, so a deployment that masked
// one and not the other would produce a join that finds nothing.
type PrivacyConfig struct {
	// IPStorage is "masked" (the default) or "full". Empty means masked
	// - a config file written before this setting existed stores less
	// rather than more.
	//
	// It said `"masked", "full" or "hashed"` until 2026-09-02, and
	// "hashed" had not been a mode for a long time before that. The
	// stale word was not harmless: an operator who wrote it got a
	// collector that refused to start, naming the two legal values, and
	// a beacon that started, quietly fell back to masked, and said
	// nothing. internal/invariants keeps the two in step now.
	IPStorage string `toml:"ip_storage"`
	// IPHashKey keys the token stored in full mode.
	//
	// Both writers must carry the same key or the crossover join finds
	// nothing, and the failure is silent - which is why the key lives in
	// a file an operator copies between the two rather than being
	// generated per process.
	IPHashKey string `toml:"ip_hash_key"`
}

// HashKey returns the configured key as bytes.
func (p PrivacyConfig) HashKey() []byte { return []byte(p.IPHashKey) }

// IPMode resolves the configured value, defaulting to masked.
func (p PrivacyConfig) IPMode() privacy.IPMode { return privacy.ParseIPMode(p.IPStorage) }

// Live resolves the mode in force, preferring the panel's setting over
// the config file and falling back to the file when nothing is stored.
func (p PrivacyConfig) Live(source *settings.Source) privacy.IPMode {
	if source == nil {
		return p.IPMode()
	}
	return privacy.ParseIPMode(source.String(
		settings.KeyPrivacyIPStorage, "", string(p.IPMode()),
		[]string{string(privacy.IPFull), string(privacy.IPMasked)}))
}

// LiveDisclosure resolves the visitor-facing surface's three settings.
//
// No config-file fallback, and that is deliberate rather than an
// oversight: this is a customer's decision about their own page, taken
// in the panel, and a value in a service's config file would be a
// second place to look for an answer that changes on a Tuesday
// afternoon. A deployment with no settings source serves the surface,
// which is the documented default.
func (p PrivacyConfig) LiveDisclosure(source *settings.Source) Disclosure {
	if source == nil {
		return Disclosure{Enabled: true}
	}
	// The mode's own row time, not this struct's other keys'.
	//
	// The disclosure's date is about privacy.ip_storage and nothing
	// else: that is the key whose value decides what is collected. A
	// date taken from the visitor-surface switch or the policy URL would
	// move when the customer edited a link, and a visitor would read
	// "this setting has been in force since" about a setting that had
	// not changed.
	//
	// Dropped when absent rather than defaulted - see
	// Disclosure.ModeEffectiveSince for why a zero value here is an
	// answer.
	since, _ := source.UpdatedAt(settings.KeyPrivacyIPStorage, "")
	return Disclosure{
		Enabled:            source.Bool(settings.KeyPrivacyVisitorSurface, "", true),
		PolicyURL:          source.String(settings.KeyPrivacyPolicyURL, "", "", nil),
		Contact:            source.String(settings.KeyPrivacyContact, "", "", nil),
		ModeEffectiveSince: since,
	}
}

// CampaignConfig tunes which query parameters reach the database.
//
// It is configuration rather than a constant because the answer is a
// legal question as much as a technical one, and legal answers differ
// per deployment and change after the fact. See CampaignPolicy.
type CampaignConfig struct {
	// DropParams removes standard parameters this deployment refuses.
	//
	// utm_term is the usual candidate: it normally holds the keyword an
	// advertiser bid on, but an ad platform can be configured to
	// substitute the visitor's actual search text instead - so whether
	// it may be stored depends on how the customer advertises and what
	// their counsel says about it.
	DropParams []string `toml:"drop_params"`
	// ExtraParams keeps additional, non-standard parameters. They appear
	// in the stored query string but get no column of their own, so they
	// are visible rather than groupable.
	//
	// Every addition here is a decision to store something this project
	// has no control over the contents of. Add a name only after
	// checking what the site actually puts in it.
	ExtraParams []string `toml:"extra_params"`
	// StoreClickIDs keeps the raw gclid/fbclid/msclkid value rather than
	// only which network it came from. False by default - see the
	// click_id column comment in schema.sql.
	StoreClickIDs bool `toml:"store_click_ids"`
}

// Policy turns the config into the runtime policy.
func (c CampaignConfig) Policy() CampaignPolicy {
	return NewCampaignPolicy(c.DropParams, c.ExtraParams, c.StoreClickIDs)
}

// BufferConfig sizes the in-memory write buffer. Zero values take
// WriterConfig's defaults.
type BufferConfig struct {
	Size                 int `toml:"size"`
	BatchSize            int `toml:"batch_size"`
	FlushIntervalSeconds int `toml:"flush_interval_seconds"`
}

// LimitsConfig mirrors the collector's [limits] section, applied to
// beacon requests instead of proxied ones. Zero or negative means "no
// limit" for that dimension, exactly as in internal/limiter.
type LimitsConfig struct {
	MaxConcurrentRequests int    `toml:"max_concurrent_requests"`
	MaxRequestsPerSecond  int    `toml:"max_requests_per_second"`
	OverloadPolicy        string `toml:"overload_policy"`
	ThrottleQueueSize     int    `toml:"throttle_queue_size"`
}

// EventRateConfig is the [event_rate] section: the per-address thresholds
// of EventRateLimits, in events. Unset or 0 takes DefaultEventRate's
// value; a negative number turns that one limit off - the convention
// retention.compress_after_days uses.
//
// Raise the marks where many people share one address and the site is
// busy enough for them to be on it at once - a university, a large
// office, a mobile network's shared addresses. Health's rate refusals,
// under "Rejected", are the sign the drops are too low; the dashboard's
// count of automated events, against what the site's own logs say, is
// the sign the marks are.
type EventRateConfig struct {
	// MarkBurst and DropBurst count events in any 100 ms.
	MarkBurst     int `toml:"mark_burst"`
	MarkPerMinute int `toml:"mark_per_minute"`
	DropBurst     int `toml:"drop_burst"`
	DropPerMinute int `toml:"drop_per_minute"`
}

// Limits resolves the section against DefaultEventRate.
func (c EventRateConfig) Limits() EventRateLimits {
	pick := func(v, def int) int {
		switch {
		case v < 0:
			return 0
		case v == 0:
			return def
		}
		return v
	}
	d := DefaultEventRate
	return EventRateLimits{
		MarkBurst:     pick(c.MarkBurst, d.MarkBurst),
		MarkPerMinute: pick(c.MarkPerMinute, d.MarkPerMinute),
		DropBurst:     pick(c.DropBurst, d.DropBurst),
		DropPerMinute: pick(c.DropPerMinute, d.DropPerMinute),
	}
}

// ASNLookupConfig controls country/ASN enrichment of beacon events.
//
// Off by default, and that default is the recommendation whenever a
// collector runs on the same host. The collector already resolves and
// stores country/ASN for every IP it sees, and every beacon event comes
// from a browser that necessarily connected through it - so the
// geography of a beacon event can be recovered at read time by joining
// on ip, at no memory cost. Turning this on loads a second full copy of
// the range tables into this process (on the order of a hundred
// megabytes), which is worth paying only when the beacon runs somewhere
// the collector does not.
type ASNLookupConfig struct {
	Enabled bool `toml:"enabled"`
	// CountryOnly leaves the ASN dataset unfetched and unparsed - see
	// collector.ASNLookupConfig.CountryOnly for what that costs and why
	// the saving is in the parse rather than in the table.
	//
	// No refusal here, unlike the collector's copy: this process has
	// nothing that consumes an ASN except the column on the row it
	// writes. The switches that would be left doing nothing -
	// apply_to_scoring, blocked_asns, known_bot_asns - are the
	// collector's, and are not in this struct.
	//
	// Worth setting on both when it is set on either. A beacon that
	// still loads the ASN files is still paying for them, on the same
	// machine, for a column its sibling has stopped filling.
	CountryOnly            bool   `toml:"country_only"`
	CacheMaxEntries        int    `toml:"cache_max_entries"`
	CacheTTLSeconds        int    `toml:"cache_ttl_seconds"`
	RefreshIntervalSeconds int    `toml:"refresh_interval_seconds"`
	LocalCSVPath           string `toml:"local_csv_path"`
}

func (b BufferConfig) FlushInterval() time.Duration {
	return time.Duration(b.FlushIntervalSeconds) * time.Second
}

func (a ASNLookupConfig) CacheTTL() time.Duration {
	return time.Duration(a.CacheTTLSeconds) * time.Second
}

func (a ASNLookupConfig) RefreshInterval() time.Duration {
	return time.Duration(a.RefreshIntervalSeconds) * time.Second
}

// LoadConfig reads and validates the beacon config at path.
func LoadConfig(path string) (Config, error) {
	cfg := Config{
		// Loopback by default: the recommended deployment has a web
		// server in front terminating TLS and forwarding the prefix, so
		// binding publicly should be a deliberate edit rather than
		// something that happens by omission.
		ListenAddr: "127.0.0.1:8081",
		ASNLookup: ASNLookupConfig{
			CacheMaxEntries:        100_000,
			CacheTTLSeconds:        3600,
			RefreshIntervalSeconds: 86400,
		},
	}
	if _, err := os.Stat(path); err != nil {
		return Config{}, fmt.Errorf("beacon: config file %s: %w", path, err)
	}
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return Config{}, fmt.Errorf("beacon: parse %s: %w", path, err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.TimescaleDSN == "" {
		return fmt.Errorf("beacon: timescale_dsn is required")
	}
	if len(c.Sites) == 0 {
		return fmt.Errorf("beacon: sites is required (the site_ids this beacon accepts events for)")
	}
	for _, site := range c.Sites {
		if !siteid.Valid(site) {
			return fmt.Errorf("beacon: invalid site %q (want 1-64 characters, letters/digits/underscore/dash only)", site)
		}
	}
	if _, err := ParseTrustedProxies(c.TrustedProxies); err != nil {
		return fmt.Errorf("beacon: invalid trusted_proxies entry: %w", err)
	}
	switch c.Limits.OverloadPolicy {
	case "", "fail_open", "fail_closed", "throttle":
	default:
		return fmt.Errorf("beacon: invalid limits.overload_policy %q (want fail_open, fail_closed or throttle)", c.Limits.OverloadPolicy)
	}
	for _, name := range c.Campaign.DropParams {
		if _, known := indexOf(standardParams, strings.ToLower(strings.TrimSpace(name))); !known {
			return fmt.Errorf("beacon: campaign.drop_params %q is not a standard parameter (one of %s)",
				name, strings.Join(standardParams, ", "))
		}
	}
	for _, name := range c.Campaign.ExtraParams {
		if !paramNamePattern.MatchString(strings.TrimSpace(name)) {
			return fmt.Errorf("beacon: invalid campaign.extra_params entry %q (want 1-64 characters, letters/digits/underscore/dash)", name)
		}
	}
	if _, err := logging.ParseLevel(c.Logging.Level); err != nil {
		return fmt.Errorf("beacon: %w", err)
	}
	// A drop at or under its mark means the mark never applies: every
	// event over it is dropped first. Refused, because the file says two
	// things and the beacon would do one of them silently.
	l := c.EventRate.Limits()
	for _, w := range []struct {
		name       string
		mark, drop int
	}{{"burst", l.MarkBurst, l.DropBurst}, {"per_minute", l.MarkPerMinute, l.DropPerMinute}} {
		if w.mark > 0 && w.drop > 0 && w.drop <= w.mark {
			return fmt.Errorf("beacon: event_rate.drop_%s is %d, not above mark_%s %d - "+
				"no event would ever be marked, every one over the mark would be dropped",
				w.name, w.drop, w.name, w.mark)
		}
	}
	// Both privacy checks mirror the collector's, and they are here
	// because they were not: the collector refused these files and this
	// one loaded them.
	//
	// The two processes write the two columns the crossover join
	// compares. A deployment configured from one intent, with one key,
	// where one service starts and the other refuses, is not half
	// working - it is a customer looking at an empty join and a
	// collector that will not come up, with nothing connecting the two.
	//
	// Refused rather than defaulted for the reason the retention check
	// below gives: at startup somebody is standing at the file.
	if v := strings.TrimSpace(c.Privacy.IPStorage); v != "" &&
		v != string(privacy.IPFull) && v != string(privacy.IPMasked) {
		return fmt.Errorf("beacon: privacy.ip_storage must be %q or %q, got %q",
			privacy.IPMasked, privacy.IPFull, c.Privacy.IPStorage)
	}
	// Full mode without a real key is the quiet one. privacy.TokenIP
	// returns nil rather than tokenising weakly, so the beacon would
	// run in "full" mode writing no tokens at all, while the panel and
	// the config file both said full. Nothing would be wrong except
	// every number that depends on telling two visitors inside one /24
	// apart.
	if c.Privacy.IPMode().Tokenises() && !privacy.CanTokenise(c.Privacy.HashKey()) {
		return fmt.Errorf("beacon: privacy.ip_hash_key must be at least %d bytes when "+
			"ip_storage = %q - it must be the same key the collector carries, or the "+
			"crossover join silently finds nothing",
			privacy.MinHashKeyLen, privacy.IPFull)
	}
	// Retention is refused rather than clamped or ignored, and this is
	// the one place in this file where that choice is not merely tidy.
	// The ceiling came down from ten years to two, so a file written
	// against an older build can now be out of range - and the old
	// behaviour for out of range was to fall back to the 90-day default.
	// A deployment that believes it keeps five years, silently keeping
	// three months, would find out when a customer asked for last year's
	// figures and they were gone. Refusing to start is louder than any
	// log line and cannot be missed.
	if c.Retention.Days != 0 && (c.Retention.Days < retention.MinDays || c.Retention.Days > retention.MaxDays) {
		return fmt.Errorf("beacon: retention.days is %d, outside %d..%d - "+
			"visit records are personal data and this build will not keep them longer",
			c.Retention.Days, retention.MinDays, retention.MaxDays)
	}
	for site, days := range c.Retention.PerSite {
		if !siteid.Valid(site) {
			return fmt.Errorf("beacon: retention.per_site has an invalid site %q", site)
		}
		if days < retention.MinDays || days > retention.MaxDays {
			return fmt.Errorf("beacon: retention.per_site[%q] is %d, outside %d..%d",
				site, days, retention.MinDays, retention.MaxDays)
		}
	}
	// The two numbers have to agree, and the file is where the
	// disagreement is worth refusing: at run time a chunk compressed
	// after the day it is dropped is merely never compressed, and nobody
	// is reading the log to find out why.
	if days, wanted := c.Retention.CompressionWanted(); wanted {
		if days < retention.MinDays || days > retention.MaxDays {
			return fmt.Errorf("beacon: retention.compress_after_days is %d, outside %d..%d "+
				"(a negative number turns compression off)",
				days, retention.MinDays, retention.MaxDays)
		}
		// Only a value somebody wrote is worth refusing the file for.
		// A default that does not fit turns compression off instead -
		// see retention.CompressionWanted, and the upgrade it would
		// otherwise have broken.
		if c.Retention.CompressAfterDays > 0 && days >= c.Retention.Resolved() {
			return fmt.Errorf("beacon: retention.compress_after_days is %d and retention.days "+
				"is %d, so no chunk would ever live long enough to be compressed",
				days, c.Retention.Resolved())
		}
	}
	if c.ASNLookup.Enabled {
		if c.ASNLookup.CacheMaxEntries <= 0 {
			return fmt.Errorf("beacon: asn_lookup.cache_max_entries must be positive")
		}
		if c.ASNLookup.CacheTTLSeconds <= 0 {
			return fmt.Errorf("beacon: asn_lookup.cache_ttl_seconds must be positive")
		}
		if c.ASNLookup.RefreshIntervalSeconds <= 0 {
			return fmt.Errorf("beacon: asn_lookup.refresh_interval_seconds must be positive")
		}
	}
	return nil
}

// SettingsConfig controls how often live settings are re-read.
type SettingsConfig struct {
	// IntervalSeconds between reads. Zero takes the package default.
	IntervalSeconds int `toml:"interval_seconds"`
}

// Interval is the polling period.
func (s SettingsConfig) Interval() time.Duration {
	if s.IntervalSeconds <= 0 {
		return time.Minute
	}
	return time.Duration(s.IntervalSeconds) * time.Second
}

// Live overlays whatever the panel has stored onto the file's campaign
// configuration, and returns the resulting policy.
//
// The file is the fallback for every field, so an empty or unreachable
// settings table leaves behaviour exactly as configured. That ordering
// is the point: turning on live settings must not be able to change what
// a deployment does until somebody deliberately sets something.
func (c CampaignConfig) Live(src *settings.Source) CampaignPolicy {
	drop := src.Strings(settings.KeyCampaignDropParams, "", c.DropParams)
	extra := src.Strings(settings.KeyCampaignExtraParams, "", c.ExtraParams)
	storeClickIDs := src.Bool(settings.KeyCampaignStoreClickID, "", c.StoreClickIDs)
	return NewCampaignPolicy(drop, extra, storeClickIDs)
}

// RetentionPolicy resolves how long this deployment keeps analytics
// data.
//
// # It reads the config file and nothing else
//
// It used to prefer the panel's stored value, per site, over the file's.
// That path is gone: how long visit records are kept is the one setting
// in this project with legal weight rather than operational weight, and
// it now lives where a person has to reach the server to change it. The
// panel showed it behind the developer password, which is a lock on the
// door of a room the customer was still standing in - the value was
// visible, editable over HTTP, and one leaked password away from being
// somebody else's decision.
//
// Per-site retention survives the move, in the file: "this customer
// asked for thirty days" is a real request and refusing to answer it
// would have been the migration losing a capability rather than
// relocating one.
func (c Config) RetentionPolicy() retention.Policy {
	policy := retention.Policy{Days: c.Retention.Resolved(), PerSite: map[string]int{}}
	for site, days := range c.Retention.PerSite {
		if days == policy.Days {
			// Only the sites that differ. An entry equal to the
			// deployment-wide figure would put a site on the row-delete
			// path for no reason - see internal/retention.
			continue
		}
		policy.PerSite[site] = days
	}
	return policy
}

// RetentionConfig is the [retention] section.
type RetentionConfig struct {
	// Days is how long analytics data is kept. Zero takes
	// DefaultRetentionDays; anything outside retention's bounds is
	// refused by validate rather than accepted.
	Days int `toml:"days"`
	// PerSite overrides Days for named sites, for the deployment that
	// serves one customer who asked for less than the others.
	//
	// Only shorter is a useful override in practice, but longer is
	// permitted: the hypertable keeps whatever the longest site needs
	// and the shorter ones are trimmed by row, which is what
	// internal/retention is arranged around.
	PerSite map[string]int `toml:"per_site"`
	// IntervalHours is how often the policy is re-applied. Zero takes
	// the default.
	//
	// Hourly rather than on the settings tick: applying is idempotent,
	// but a site with a shorter retention than the deployment gets a
	// row-level delete each time, and running that every minute would
	// scan for nothing sixty times an hour.
	IntervalHours int `toml:"interval_hours"`
	// CompressAfterDays is how old a chunk must be before it is
	// compressed. Zero takes the default; a negative number turns
	// compression off. See internal/retention/compression.go.
	CompressAfterDays int `toml:"compress_after_days"`
}

// CompressionWanted reports whether this deployment asked for
// compression at all, and after how many days. The rule is
// retention.CompressionWanted's; this is the accessor.
func (r RetentionConfig) CompressionWanted() (days int, wanted bool) {
	return retention.CompressionWanted(r.CompressAfterDays, r.Resolved())
}

// DefaultRetentionDays is what a file that says nothing gets, and
// matches the read API's maximum range.
const DefaultRetentionDays = 90

// Resolved is the configured retention, or the default when the file
// says nothing. A value outside the bounds never reaches here - validate
// refuses the file - so this does not have to decide what to do with
// one.
func (r RetentionConfig) Resolved() int {
	if r.Days == 0 {
		return DefaultRetentionDays
	}
	return r.Days
}

// Interval resolves how often to re-apply, defaulting to an hour.
func (r RetentionConfig) Interval() time.Duration {
	if r.IntervalHours > 0 {
		return time.Duration(r.IntervalHours) * time.Hour
	}
	return time.Hour
}

// LiveTrustedProxies resolves the trusted-proxy list, preferring the
// panel's setting over the config file.
//
// The parse happens here, on the way out of the settings table, and a
// list that does not parse is refused **whole** rather than filtered.
// Half-applying it would be the worst available outcome: the panel
// would show three networks, the beacon would trust two, and the
// numbers would be wrong in a way nobody could explain from either
// side. Refusing whole leaves the file's list in force, which is what
// the deployment already had.
//
// The error is returned rather than logged here so the caller can say
// it once, with the values, at the level it thinks right - see
// cmd/beacon.
func (c Config) LiveTrustedProxies(src *settings.Source) ([]netip.Prefix, error) {
	entries := c.TrustedProxies
	if src != nil {
		entries = src.Strings(settings.KeyTrustedProxies, "", c.TrustedProxies)
	}
	return ParseTrustedProxies(entries)
}

// LiveLimits resolves the admission limits, preferring the panel's
// settings over the config file, field by field.
//
// Field by field rather than all-or-nothing because these four are
// independent: raising the concurrency ceiling during an incident should
// not require also restating the policy, and a deployment that has only
// ever set one of them in the panel should keep the file's values for
// the other three.
//
// An unrecognised policy falls back to the file's, then to fail_open.
// The default that cannot take a site down is the one an unreadable
// value lands on.
func (c LimitsConfig) LiveLimits(src *settings.Source) limiter.Config {
	cfg := limiter.Config{
		MaxConcurrentConnections: c.MaxConcurrentRequests,
		MaxRequestsPerSecond:     c.MaxRequestsPerSecond,
		Policy:                   limiter.Policy(c.OverloadPolicy),
		ThrottleQueueSize:        c.ThrottleQueueSize,
	}
	if src == nil {
		return cfg
	}

	cfg.MaxConcurrentConnections = src.Limit(settings.KeyBeaconMaxConcurrent,
		cfg.MaxConcurrentConnections, settings.MaxConcurrentLimit)
	cfg.MaxRequestsPerSecond = src.Limit(settings.KeyBeaconMaxPerSecond,
		cfg.MaxRequestsPerSecond, settings.MaxPerSecondLimit)
	cfg.ThrottleQueueSize = src.Limit(settings.KeyBeaconThrottleQueue,
		cfg.ThrottleQueueSize, settings.MaxThrottleQueueLimit)

	// "" is a real stored value here and means "the file decides", which
	// is why it is in the admissible set rather than being treated as
	// absent: a customer who set a policy and then cleared the field is
	// asking to go back to what was configured, not to keep their last
	// choice forever.
	policy := src.String(settings.KeyBeaconOverloadPolicy, "", string(cfg.Policy),
		[]string{"", string(limiter.PolicyFailOpen), string(limiter.PolicyFailClosed),
			string(limiter.PolicyThrottle)})
	if policy == "" {
		policy = c.OverloadPolicy
	}
	cfg.Policy = limiter.Policy(policy)
	return cfg
}
