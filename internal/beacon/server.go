package beacon

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/acceptretry"
	"github.com/cruciblelab/crucible-analytic/internal/asnlookup"
	"github.com/cruciblelab/crucible-analytic/internal/clientip"
	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
	"github.com/cruciblelab/crucible-analytic/internal/limiter"
	"github.com/cruciblelab/crucible-analytic/internal/logging"
	"github.com/cruciblelab/crucible-analytic/internal/privacy"
	"github.com/cruciblelab/crucible-analytic/internal/siteid"
)

//go:embed beacon.js
var scriptSource []byte

// scriptETag is the script's content hash, computed once at startup.
// Serving it lets browsers revalidate with a conditional request
// instead of re-downloading the script on every cache expiry, and it
// changes automatically when the file does - no version string to
// remember to bump.
var scriptETag = etagOf(scriptSource)

// scriptGzip is the same script, compressed once at startup, and its own
// validator.
//
// # Why the beacon compresses this itself
//
// Because nothing else was. Measured: the script is 16.4 KB and gzips to
// 5.6 KB, and there was no gzip anywhere in this serving path - not in
// the beacon, not in the collector's full-proxy mode, and not in the
// nginx guidance KURULUM gives. README claimed "2.1 KB over the wire
// (gzipped)" for months, so the expectation was already documented; the
// delivery was not. Every cold visitor on every deployment whose
// operator had not thought about gzip_types was downloading 10.7 KB
// more than they needed to, for one static file.
//
// Compressed once, at init, not per request: the bytes are embedded and
// cannot change while the process runs, so there is nothing to
// recompute and no CPU on the request path. The cost is one 5.6 KB
// buffer for the life of the process.
//
// # Why it needs its own ETag
//
// Because an entity tag identifies a *representation*, not a resource.
// Two encodings sharing one tag is the shape that poisons a shared
// cache: a proxy stores whichever body it saw first, and then answers
// a client's conditional request for the other encoding with 304 - so
// the client keeps a body in an encoding it never asked for. The
// identity and gzip bodies are different bytes and get different tags,
// and Vary: Accept-Encoding tells the cache to key on the header that
// decides between them.
var (
	scriptGzip     = gzipOnce(scriptSource)
	scriptGzipETag = etagOf(scriptGzip)
)

func etagOf(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

// gzipOnce compresses at startup, panicking on failure.
//
// A panic rather than a fallback, and the reason is that there is no
// third state worth having: gzip.Write on an in-memory buffer cannot
// fail for any reason a running process could recover from, and a
// beacon that silently started serving 16 KB because a compressor it
// built at init returned an error would be a deployment nobody could
// tell from a healthy one. This runs once, before the listener opens.
func gzipOnce(body []byte) []byte {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		panic("beacon: gzip writer: " + err.Error())
	}
	if _, err := zw.Write(body); err != nil {
		panic("beacon: gzip the snippet: " + err.Error())
	}
	if err := zw.Close(); err != nil {
		panic("beacon: close the gzip writer: " + err.Error())
	}
	return buf.Bytes()
}

// maxBodyBytes caps an event payload. Generous next to a real event
// (a few hundred bytes) and small enough that flooding the endpoint
// costs the sender far more bandwidth than it costs this process.
const maxBodyBytes = 8 << 10

// DefaultPathPrefix is where the beacon mounts by default.
//
// Short and unbranded on purpose. Filter lists block analytics by URL
// pattern, and a path containing "analytics", "track" or a recognizable
// vendor name is the single easiest thing for them to match - which is
// also why the recommended deployment serves this from the site's own
// origin rather than a shared one.
const DefaultPathPrefix = "/_ca"

// Sink accepts finished rows for persistence. *Writer implements it;
// tests substitute a fake so the HTTP layer can be exercised without a
// database. Enqueue reports false when the row was dropped because the
// buffer is full - see Writer for why dropping is the correct behavior
// there rather than blocking.
type Sink interface {
	Enqueue(Row) bool
}

// GeoResolver enriches an event with country/ASN. *asnlookup.Resolver
// implements it; declared here as a narrow interface for the same
// reason storage.GeoResolver is - so tests need no loaded range tables.
type GeoResolver interface {
	Resolve(ip netip.Addr) asnlookup.Result
}

// Server is the public beacon ingest endpoint.
//
// It runs as its own process, apart from both the collector and the
// read API, and the reasons are worth being explicit about because they
// are what the split buys:
//
//   - This is the only component of the system the entire internet can
//     POST to. The read API is token-gated and the collector accepts no
//     structured input at all; putting attacker-supplied JSON parsing in
//     either would hand both of those a threat surface they currently
//     do not have.
//   - This writes. The read API's database role is read-only, and that
//     guarantee is only real while no writer shares its process.
//   - The collector sits in the traffic path, where its own failure
//     takes the site down with it. The beacon failing loses analytics
//     events and nothing else, and it should stay that way.
type Server struct {
	ListenAddr string
	// PathPrefix is where the routes mount; "" means DefaultPathPrefix.
	PathPrefix string
	// Sites is the allowlist of site_ids this server accepts events
	// for. The snippet is public and its data-site attribute is a claim
	// anyone can copy, so this is the only thing stopping an arbitrary
	// caller from writing rows under someone else's site.
	Sites []string
	Sink  Sink
	// Visitors derives cookieless visitor IDs. A nil value is lazily
	// replaced with a working zero-value VisitorIDs; main.go still
	// constructs one eagerly so a broken randomness source fails at
	// startup rather than on first visitor.
	Visitors *VisitorIDs
	// Resolver is optional; nil leaves country/ASN empty, the same
	// "not resolved" convention storage.BuildRows uses.
	Resolver GeoResolver
	// Limiter is optional; nil means no admission control.
	Limiter  *limiter.Limiter
	ClientIP ClientIPResolver
	// IPMode decides how much of each address is stored. Empty masks -
	// see ipMode, and privacy.DefaultIPMode for why the fallback goes
	// that way.
	IPMode privacy.IPMode
	// IPHashKey keys the token in full mode, and is ignored in masked
	// mode. Without a usable key, full mode degrades to masked rather
	// than tokenising weakly - see privacy.TokenIP for why a weak key
	// is worse than none.
	IPHashKey []byte
	// AllowedOrigins narrows CORS. Empty means every origin is allowed,
	// which is safe here and not the usual laxness it looks like: the
	// endpoint is write-only, its success response is an empty 204, and
	// it is called with credentials omitted - so there is no response
	// content for another origin to steal and no ambient authority to
	// abuse. CORS would also not be a defense worth having: it
	// constrains browsers, and anything determined to post junk here
	// would not be using one.
	AllowedOrigins []string
	// Campaign decides which query parameters survive into storage. The
	// zero value keeps every standard parameter and stores no raw click
	// identifiers, which is DefaultCampaignPolicy - so a Server built
	// without setting this behaves safely rather than storing nothing.
	Campaign CampaignPolicy
	// EventRate is how many events one address may send before they are
	// marked automated, and before they are not written (W2b). The zero
	// value judges nothing; main.go sets the file's limits, which default
	// to DefaultEventRate.
	EventRate EventRateLimits
	Logger    *slog.Logger
	// Now supplies event timestamps; nil means time.Now.
	Now func() time.Time

	// live holds settings the panel can change while this process is
	// serving. Nil pointers mean "nothing has overridden the static
	// configuration", so a Server built without a settings source behaves
	// exactly as it did before live settings existed.
	liveCampaign atomic.Pointer[CampaignPolicy]
	liveSites    atomic.Pointer[[]string]
	liveIPMode   atomic.Pointer[privacy.IPMode]
	liveClientIP atomic.Pointer[ClientIPResolver]
	liveDisclose atomic.Pointer[Disclosure]
	// livePaused is when each paused site's recording resumes (PLAN §4,
	// #3). Nil, or a site missing from it, is recording.
	livePaused atomic.Pointer[map[string]time.Time]

	visitorsOnce sync.Once
	dropped      atomic.Uint64
	accepted     atomic.Uint64
	// held counts events a pause answered without recording.
	held atomic.Uint64
	// rejected is one counter per reason and no counter for the total:
	// Counters sums these, so there is no second number to drift.
	rejected [rejectReasons]atomic.Uint64

	// The collector's signed verdict (W2): its key, derived once from
	// IPHashKey, and the checks that did not hold.
	verdictKeyOnce  sync.Once
	verdictKeyBytes []byte
	verdicts        verdictCounts

	// rates is each address's event rate, in memory only (W2b).
	rates eventRates

	// lines bounds the log lines a request can cause.
	lines logging.Bounded
}

func (s *Server) logger() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// PathPrefixInForce is the prefix the routes mount at: PathPrefix with
// the default and the leading slash applied. What the beacon reports to
// the setup wizard (PLAN §W4, item 5) - the file's empty value means
// DefaultPathPrefix, and reporting "" would say the beacon mounts nowhere.
func (s *Server) PathPrefixInForce() string { return s.pathPrefix() }

func (s *Server) pathPrefix() string {
	prefix := s.PathPrefix
	if prefix == "" {
		return DefaultPathPrefix
	}
	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}
	return strings.TrimRight(prefix, "/")
}

func (s *Server) visitors() *VisitorIDs {
	s.visitorsOnce.Do(func() {
		if s.Visitors == nil {
			// The zero value is fully functional: the first ID request
			// draws a salt. See VisitorIDs.currentSalt.
			s.Visitors = &VisitorIDs{}
		}
	})
	return s.Visitors
}

// Counters reports what this process has done with the events it was
// offered, for logging and for tests. Accepted counts rows handed to
// the sink; Dropped counts rows the sink had no room for; Rejected
// counts requests refused before a row was ever built (bad payload,
// unknown site, over limit) - the sum of RejectionCounters.
func (s *Server) Counters() (accepted, dropped, rejected uint64) {
	for r := range s.rejected {
		rejected += s.rejected[r].Load()
	}
	return s.accepted.Load(), s.dropped.Load(), rejected
}

// Held is how many events a pause has kept out of the table since start.
func (s *Server) Held() uint64 { return s.held.Load() }

// SetPaused swaps which sites are paused, and until when (PLAN §4, #3).
//
// Copied, as SetSites copies: a caller that reused its map could
// otherwise change what this server holds back while it serves.
func (s *Server) SetPaused(ends map[string]time.Time) {
	out := make(map[string]time.Time, len(ends))
	for site, end := range ends {
		out[site] = end
	}
	s.livePaused.Store(&out)
}

// pausedSite reports whether recording for site is paused now.
func (s *Server) pausedSite(site string) bool {
	ends := s.livePaused.Load()
	if ends == nil {
		return false
	}
	end, ok := (*ends)[site]
	return ok && s.now().Before(end)
}

// RejectionCounters is the refusals by reason, keyed as the heartbeat
// reports them. Every reason is present, zero or not: a reader that
// finds a key missing is reading a build older than the split, and
// that is worth being able to tell apart from "none of these".
//
// A map literal keyed by the heartbeat's constants, spelled out, rather
// than a loop over a table: this is the shape internal/invariants reads
// to find who produces each counter, and two reasons given one key is
// then a compile error ("duplicate key") instead of a test failure.
func (s *Server) RejectionCounters() map[string]int64 {
	return map[string]int64{
		heartbeat.CounterRejectedUnknownSite:  heartbeat.Count(s.rejected[rejectUnknownSite].Load()),
		heartbeat.CounterRejectedMalformed:    heartbeat.Count(s.rejected[rejectMalformed].Load()),
		heartbeat.CounterRejectedInvalid:      heartbeat.Count(s.rejected[rejectInvalid].Load()),
		heartbeat.CounterRejectedOverCapacity: heartbeat.Count(s.rejected[rejectOverCapacity].Load()),
		heartbeat.CounterRejectedRate:         heartbeat.Count(s.rejected[rejectRate].Load()),
		heartbeat.CounterRejectedOther:        heartbeat.Count(s.rejected[rejectOther].Load()),
	}
}

// Handler builds the routed handler. Exported separately from Serve so
// tests can drive it through httptest without binding a port, matching
// api.Server.
func (s *Server) Handler() http.Handler {
	prefix := s.pathPrefix()
	mux := http.NewServeMux()

	mux.HandleFunc("GET "+prefix+"/ca.js", s.handleScript)
	mux.HandleFunc("POST "+prefix+"/event", s.handleEvent)
	// Only reached when the snippet is served from a different origin
	// than the endpoint. The default same-origin deployment never
	// preflights, and even cross-origin the snippet sends a
	// CORS-"simple" request that skips preflight - this exists so a
	// caller that does send application/json still works.
	mux.HandleFunc("OPTIONS "+prefix+"/event", s.handlePreflight)

	// The disclosure, both encodings, both under the prefix.
	//
	// Under the prefix on purpose: whatever already routes /_ca/ca.js to
	// this service - an nginx rule, a compose port, a reverse proxy
	// somebody wrote a year ago - routes these too. A deployment adopts
	// this by upgrading, not by editing a web server config it may not
	// remember the shape of.
	//
	// Served by the beacon rather than the panel or the read API because
	// it is the only service a visitor can reach: docker/compose.yml
	// publishes no port for the other two, deliberately, and a
	// disclosure nobody can open is not one.
	mux.HandleFunc("GET "+prefix+"/privacy", s.handlePrivacyJSON)
	mux.HandleFunc("GET "+prefix+"/privacy.html", s.handlePrivacyPage)

	// Unauthenticated and dataless, exactly as in the read API.
	health := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, `{"status":"ok"}`)
	}
	mux.HandleFunc("GET /healthz", health)
	// And under the prefix, where the public can reach it, because that is
	// the address worth asking: an answer there says the proxy rule that
	// carries the snippet works, not only that this process is up. It is
	// what KURULUM.md §9.3 puts in the panel's [service_urls].
	if prefix != "" {
		mux.HandleFunc("GET "+prefix+"/healthz", health)
	}

	return mux
}

func (s *Server) handleScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	// An hour: long enough that repeat visitors rarely re-fetch, short
	// enough that a change to the snippet reaches the world the same
	// day. The ETag makes the revalidation itself nearly free.
	w.Header().Set("Cache-Control", "public, max-age=3600")
	// Set whether or not this answer is compressed: it says the answer
	// depends on the header, which is true of the resource even on the
	// request that happens to take the identity branch. A cache that
	// stored one variant without it would hand it to every client.
	w.Header().Set("Vary", "Accept-Encoding")

	body, etag := scriptSource, scriptETag
	if acceptsGzip(r.Header.Get("Accept-Encoding")) {
		body, etag = scriptGzip, scriptGzipETag
		w.Header().Set("Content-Encoding", "gzip")
	}
	w.Header().Set("ETag", etag)

	// etagMatches rather than a substring test, which is what this used
	// to do: the rule about lists and W/ prefixes is written once, in
	// privacy.go, and a second spelling of it here is a second thing to
	// keep correct.
	if match := r.Header.Get("If-None-Match"); match != "" && etagMatches(match, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// acceptsGzip reports whether the client will take a gzipped body.
//
// Parsed rather than searched for. `Accept-Encoding: gzip;q=0` is a
// client saying *do not send me gzip*, and a substring test reads it as
// consent - which would hand a compressed body to the one client that
// asked not to have one. Rare, and the rare case is the whole reason to
// parse: a visitor whose browser or proxy is telling us something
// specific is not a visitor to guess about.
func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		token, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(token), "gzip") {
			continue
		}
		for _, p := range strings.Split(params, ";") {
			key, value, ok := strings.Cut(strings.TrimSpace(p), "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(key), "q") {
				continue
			}
			if q, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil && q == 0 {
				return false
			}
		}
		return true
	}
	return false
}

func (s *Server) handlePreflight(w http.ResponseWriter, r *http.Request) {
	s.setCORS(w, r)
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Max-Age", "86400")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleEvent(w http.ResponseWriter, r *http.Request) {
	s.setCORS(w, r)

	release, ok := s.admit(w, r)
	if release != nil {
		defer release()
	}
	if !ok {
		return
	}

	s.logForwardedClaim(r)

	ip, ok := s.clientIP().ClientIP(r)
	if !ok {
		// Without an address there is no visitor ID and no join key, so
		// the row would be worth very little and would still cost a
		// write. This is not reachable over TCP; it exists so a future
		// listener that isn't TCP fails closed.
		s.reject(w, rejectOther, http.StatusBadRequest, "unresolvable client address")
		return
	}

	// The declared Content-Type is deliberately not checked: the
	// snippet sends text/plain to stay a CORS-simple request and avoid
	// a preflight per event (see beacon.js), so the body's type header
	// says nothing useful about its contents either way.
	// Unknown fields are ignored rather than rejected. The snippet is
	// cached in browsers for an hour, so during any rollout that adds a
	// field there is a window where new scripts talk to old servers;
	// strict decoding would turn that window into total event loss for
	// everyone whose cache had already refreshed.
	var event Event
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err := decoder.Decode(&event); err != nil {
		s.reject(w, rejectMalformed, http.StatusBadRequest, "malformed event")
		return
	}

	if err := event.Validate(); err != nil {
		s.reject(w, rejectInvalid, http.StatusBadRequest, err.Error())
		return
	}
	if !s.allowsSite(event.Site) {
		// The snippet is public and data-site is a claim anyone can copy,
		// so this is the only thing stopping an arbitrary caller from
		// writing rows under someone else's site name.
		s.rejectClaim(w, r, rejectUnknownSite, http.StatusForbidden, event.Site,
			fmt.Sprintf("unknown site %q", sanitizeText(event.Site, 64)))
		return
	}
	// Recording for this site is paused (PLAN §4, #3). After the site
	// check, so a pause is never a way to learn which site names are
	// accepted; before any work on the visitor, since none of it would be
	// kept. Answered as an accepted event is: the page and its snippet
	// have nothing to do differently, and a pause is not the visitor's
	// business.
	if s.pausedSite(event.Site) {
		s.held.Add(1)
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// How fast this address is sending (W2b). After the pause, so a paused
	// site's events are not a rate; before the visitor id and the lookups,
	// so a flood over the drop threshold costs as little as it can.
	now := s.now()
	rate := s.judgeRate(ip, now)
	if rate == rateDrop {
		s.rejected[rejectRate].Add(1)
		// No log line per event: a flood would write one per event.
		// judgeRate logs the moment an address starts being dropped.
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "too many events from this address")
		return
	}

	userAgent := r.Header.Get("User-Agent")
	visitorID, err := s.visitors().ID(event.Site, ip, userAgent)
	if err != nil {
		// Only reachable if the system randomness source failed. Never
		// fall back to an unsalted hash - see VisitorIDs.ID.
		if s.lines.Allow(s.logger(), slog.LevelError, logging.CategoryApp, "beacon: visitor id unavailable") {
			s.logger().Error("beacon: visitor id unavailable", "err", err)
		}
		s.reject(w, rejectOther, http.StatusServiceUnavailable, "temporarily unavailable")
		return
	}

	var geo asnlookup.Result
	if s.Resolver != nil {
		geo = s.Resolver.Resolve(ip)
	}

	// The whole address has now done both jobs that need it: the visitor
	// id above and the country/ASN lookup just now. What goes into the
	// row - and therefore onto the disk - is masked from here on. Moving
	// this line above either of those would quietly degrade both, and
	// nothing in the output would say why.
	// The collector's opinion, read against the address this server
	// resolved - the same address the collector signed, when both see
	// the visitor alike. Never from the payload: the body is the
	// visitor's, the header is the collector's.
	//
	// The verdict's reason first: it says more than the rate does, and the
	// column holds one.
	autoReason := s.judgeVerdict(r, ip, now)
	if autoReason == "" && rate == rateMark {
		autoReason = AutoReasonRate
	}

	mode := s.ipMode()
	row := BuildRow(event, Enrichment{
		Time: now,
		// The masked network always, and in full mode a keyed token of
		// the whole address alongside it. The raw address reaches
		// neither column, in either mode.
		IP:        storedAddress(ip, mode),
		IPHash:    storedPseudonym(ip, mode, s.IPHashKey),
		VisitorID: visitorID,
		UserAgent: ParseUserAgent(userAgent),
		Country:   geo.Country,
		ASN:       geo.ASN,
		ASNOrg:    geo.ASNName,

		AutoReason: autoReason,
	}, s.campaignPolicy())

	if s.Sink.Enqueue(row) {
		s.accepted.Add(1)
	} else {
		s.dropped.Add(1)
	}

	// 204 either way. A browser cannot usefully act on "your pageview
	// was dropped" - sendBeacon has already discarded the response, and
	// a retry would only add load to a process that just said it has
	// none to spare.
	w.WriteHeader(http.StatusNoContent)
}

// admit applies the limiter, translating its decisions into what they
// mean for an endpoint with no backend to protect.
//
// release gives the request's place back and is the caller's to call once
// the request is answered; nil when it never took one.
func (s *Server) admit(w http.ResponseWriter, r *http.Request) (release func(), ok bool) {
	if s.Limiter == nil {
		return nil, true
	}

	decision, release := s.Limiter.Admit(r.Context())

	switch decision {
	case limiter.DecisionProceed:
		return release, true
	case limiter.DecisionDegrade:
		// fail_open means "never be the reason the site breaks" for the
		// collector, which sits in front of one. The beacon sits in
		// front of nothing, so the equivalent is to accept the request
		// and drop the event: the visitor's page is unaffected, and the
		// client is told nothing that would make it retry.
		s.dropped.Add(1)
		w.WriteHeader(http.StatusNoContent)
		return release, false
	default:
		s.rejected[rejectOverCapacity].Add(1)
		// Retry-After keeps a well-behaved client from hot-looping;
		// the snippet does not retry at all.
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "over capacity")
		return release, false
	}
}

// rejectReason is why an event was refused.
//
// # Why the reason is counted and not only logged
//
// "The customer says data is missing" used to be answered from
// rejected.log and nowhere else - which means from a shell on the
// server. The health page could say how many events were refused and
// not why, and the why is the whole answer: an unknown site is fixed in
// the allowlist, a malformed body is a broken snippet, over capacity is
// a limit. So each refusal is counted under its reason, the heartbeat
// carries the counts, and the page draws them (PLAN §4, #29).
type rejectReason int

const (
	rejectUnknownSite rejectReason = iota
	rejectMalformed
	rejectInvalid
	rejectOverCapacity
	// rejectRate is events from an address over a drop threshold (W2b).
	rejectRate
	// rejectOther is the refusals live traffic cannot produce; see
	// heartbeat.CounterRejectedOther for why they share one counter.
	rejectOther

	// rejectReasons is the number of reasons, not a reason.
	rejectReasons
)

// rejectKinds names each reason's log lines for logging.Bounded. The
// reason and not the message: a message can quote what the client sent,
// and then the client would choose how many kinds there are.
var rejectKinds = [rejectReasons]string{
	rejectUnknownSite: "beacon: unknown site",
	rejectMalformed:   "beacon: malformed event",
	rejectInvalid:     "beacon: invalid event",
	rejectOther:       "beacon: refused for another reason",
}

// reject refuses input and records why.
//
// The recording is the point of routing every refusal through one
// helper: a refusal that returns a status without leaving a trace - in
// rejected.log and in its reason's counter - makes "where did my data
// go" unanswerable. The counter takes every one; the log takes the first
// few of a minute and how many there were, because whoever sends the
// requests decides how many there are (logging.Bounded).
func (s *Server) reject(w http.ResponseWriter, reason rejectReason, status int, message string) {
	s.rejected[reason].Add(1)
	if s.lines.Allow(s.logger(), slog.LevelWarn, logging.CategoryRejected, rejectKinds[reason]) {
		s.logger().Warn("beacon: input refused", logging.Rejected(message, http.StatusText(status))...)
	}
	writeError(w, status, message)
}

// rejectClaim refuses a request whose *identity* claim did not hold.
//
// Separate from reject because a malformed body and a request asserting
// somebody else's site are different events: the first is a broken
// client, the second is the case this server's allowlist exists for. It
// belongs in security.log with both halves - what was claimed and what
// the server concluded - so the question "who tried to write into my
// site" has an answer.
func (s *Server) rejectClaim(w http.ResponseWriter, r *http.Request, counted rejectReason, status int, claim, reason string) {
	s.rejected[counted].Add(1)
	if s.lines.Allow(s.logger(), slog.LevelWarn, logging.CategorySecurity, rejectKinds[counted]) {
		s.logger().Warn("beacon: identity claim refused",
			append(logging.Trust(logging.CategorySecurity, claim, logging.VerdictRejected, reason),
				slog.String(logging.KeyPeer, r.RemoteAddr))...)
	}
	writeError(w, status, reason)
}

// logForwardedClaim records a forwarding header that was not believed.
//
// At debug level deliberately: in a correctly configured deployment
// this never fires, and in a misconfigured one it fires on every single
// request - which is exactly the diagnostic signal wanted, and must not
// be on by default. The first few of a minute are written and the rest
// counted, like every line a request can cause.
//
// It is the highest-value line in the whole security category. Sitting
// behind Cloudflare with an empty trusted_proxies list makes every
// visitor look like one address, which makes every other number in the
// system wrong at once, and today finding that out means reading logs
// over SSH.
func (s *Server) logForwardedClaim(r *http.Request) {
	if !s.logger().Enabled(r.Context(), slog.LevelDebug) {
		return
	}
	claim, source := clientip.Claim(r.Header)
	if claim == "" {
		return
	}
	peer, _ := clientip.Peer(r.RemoteAddr)
	if s.clientIP().Trusts(peer) {
		return
	}
	if !s.lines.Allow(s.logger(), slog.LevelDebug, logging.CategorySecurity, "beacon: forwarding header ignored") {
		return
	}
	s.logger().Debug("beacon: forwarding header ignored",
		append(logging.Trust(logging.CategorySecurity, claim, logging.VerdictIgnored,
			"the immediate peer is not a configured trusted proxy, so its forwarding header is not evidence"),
			slog.String(logging.KeySource, source),
			slog.String(logging.KeyPeer, peer.String()))...)
}

// SetCampaignPolicy swaps the policy every subsequent request uses.
//
// Atomic rather than mutex-guarded because it is read on the hot path of
// every event and written roughly once a minute; a request that started
// under the old policy finishes under it, which is the correct
// granularity - a single event is either wholly old-policy or wholly
// new, never half of each.
func (s *Server) SetCampaignPolicy(p CampaignPolicy) { s.liveCampaign.Store(&p) }

// SetSites swaps the allowlist, and returns the entries it refused.
//
// The most common support call this makes answerable without SSH: a
// customer adds a second domain, and today that is a config edit and a
// restart.
//
// An entry that cannot be stored as a key (siteid.Keyable) is left out.
// The list comes from the panel's settings table, which took any string
// until H8 and may still hold one a panel of that age saved; an event
// naming such a site would be written under it, into every index keyed
// on site_id - and an entry past 2704 bytes fails the whole batch it
// lands in (PLAN §H7). Not the stricter pattern: an identifier a
// deployment is already recording under must not stop being recorded
// because an upgrade learned a rule (see internal/siteid). The caller
// says which were refused, once.
func (s *Server) SetSites(sites []string) (refused []string) {
	// Copied, so a caller that later reuses its slice cannot mutate what
	// this server is authorising against.
	out := make([]string, 0, len(sites))
	for _, site := range sites {
		if !siteid.Keyable(site) {
			refused = append(refused, site)
			continue
		}
		out = append(out, site)
	}
	s.liveSites.Store(&out)
	return refused
}

// campaignPolicy is the policy in force right now.
func (s *Server) campaignPolicy() CampaignPolicy {
	if live := s.liveCampaign.Load(); live != nil {
		return *live
	}
	return s.Campaign
}

// SetTrustedProxies swaps the networks whose forwarded headers are
// believed.
//
// The repair catalogue puts this at the top of its list, and the reason
// is worth restating where the code is: an empty list behind a proxy
// does not merely lose the client address, it makes every number
// derived from that address wrong at once - visitor counts, geography,
// and the join back to traffic_snapshots. It is the most common real
// misconfiguration there is, and the person who can see that the
// numbers are wrong is rarely the person with a shell.
//
// The prefixes arrive parsed. A string that is not a network never
// reaches here: the panel refuses it at the write, and the caller
// parses again before calling this - so a row edited by hand cannot
// quietly widen who gets believed.
func (s *Server) SetTrustedProxies(prefixes []netip.Prefix) {
	out := make([]netip.Prefix, len(prefixes))
	copy(out, prefixes)
	s.liveClientIP.Store(&ClientIPResolver{TrustedProxies: out})
}

// clientIP is the resolver in force right now.
func (s *Server) clientIP() ClientIPResolver {
	if live := s.liveClientIP.Load(); live != nil {
		return *live
	}
	return s.ClientIP
}

// Disclosure is what the panel decides about the visitor-facing surface.
//
// Three settings that travel together because they are read together:
// whether the two endpoints answer at all, and the two operator-supplied
// facts the page can carry. P3.
type Disclosure struct {
	// Enabled serves the surface. The zero value of this struct is
	// *disabled*, which is deliberately not the product's default: a
	// Server that was never told anything serves the surface, and the
	// only way to switch it off is to say so. See disclosure().
	Enabled bool
	// PolicyURL is the operator's own privacy page, unchecked as stored.
	// Checked where it is rendered - see privacy.ShownPolicyURL.
	PolicyURL string
	// Contact is where a request goes when the operator handles them by
	// hand. Also checked at the point of use.
	Contact string
	// ModeEffectiveSince is when privacy.ip_storage was last written,
	// zero when the panel never wrote it.
	//
	// Carried in this struct rather than read here because the beacon
	// does not reach the settings table itself - cmd/beacon builds the
	// live source and pushes what it read. The same shape as every other
	// field here, and for the same reason: this process is told, it does
	// not ask.
	//
	// Zero is an ordinary state, not a missing value. A deployment whose
	// mode comes from its config file has no settings row, so there is
	// no date - and the disclosure then says nothing about one rather
	// than inventing the install time.
	ModeEffectiveSince time.Time
}

// SetDisclosure swaps the visitor-facing surface's settings.
//
// Live, because the whole point of the switch is that a customer who
// decides to take the page down does not wait for a maintenance window
// - and because the customer who turns it back on should not have to
// call anybody either.
func (s *Server) SetDisclosure(d Disclosure) { s.liveDisclose.Store(&d) }

// disclosure is what is in force right now.
//
// A Server nobody has told anything serves the surface. That is P3's
// stated default in the plan - *varsayılan açık* - and it is expressed
// here rather than in the caller for the reason the ip mode is: a
// process built by a future caller that forgets must be the one that
// tells visitors more, not less.
func (s *Server) disclosure() Disclosure {
	if live := s.liveDisclose.Load(); live != nil {
		return *live
	}
	return Disclosure{Enabled: true}
}

// SetIPMode swaps how much of each address is stored.
//
// Live, because the change a customer's counsel asks for should not wait
// for a maintenance window. It is not retroactive: rows already written
// keep whatever was in force when they were written, and the panel says
// so rather than implying a switch cleans up history.
func (s *Server) SetIPMode(mode privacy.IPMode) { s.liveIPMode.Store(&mode) }

// ipMode is the mode in force right now.
func (s *Server) ipMode() privacy.IPMode {
	if live := s.liveIPMode.Load(); live != nil {
		return *live
	}
	if s.IPMode != "" {
		return s.IPMode
	}
	// Nothing configured anywhere masks. A server constructed without
	// this field - in a test, or by a future caller that forgets - must
	// not be the one that stores whole addresses.
	return privacy.DefaultIPMode
}

// storedAddress and storedPseudonym split one decision in two, so the
// call site reads as the invariant it is enforcing.
// The address column always carries the masked network; the token
// column carries whole-address precision, and only in full mode.
func storedAddress(ip netip.Addr, mode privacy.IPMode) netip.Addr {
	return privacy.MaskIP(ip, mode)
}

func storedPseudonym(ip netip.Addr, mode privacy.IPMode, key []byte) []byte {
	if !mode.Tokenises() {
		return nil
	}
	return privacy.TokenIP(ip, key)
}

// sites is the allowlist in force right now.
//
// An empty live list is ignored rather than obeyed. A settings row that
// somehow ended up empty would otherwise silently stop every site from
// reporting, and "all analytics stopped" is a far worse failure than
// "the new site is not accepted yet" - so the static configuration wins
// over an empty override.
func (s *Server) sites() []string {
	if live := s.liveSites.Load(); live != nil && len(*live) > 0 {
		return *live
	}
	return s.Sites
}

func (s *Server) allowsSite(site string) bool {
	for _, allowed := range s.sites() {
		if allowed == site {
			return true
		}
	}
	return false
}

func (s *Server) setCORS(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return
	}
	if len(s.AllowedOrigins) == 0 {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		return
	}
	for _, allowed := range s.AllowedOrigins {
		if allowed == "*" {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			return
		}
		if strings.EqualFold(allowed, origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			// Without Vary, a shared cache could serve one origin's
			// allow header to another origin's request.
			w.Header().Add("Vary", "Origin")
			return
		}
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// ListenAndServe binds ListenAddr and serves until ctx is cancelled,
// returning nil on a clean shutdown - the same contract as
// api.Server.Serve, proxy.Server.Serve and fullproxy.Server.Serve.
func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.ListenAddr)
	if err != nil {
		return fmt.Errorf("beacon: listen on %s: %w", s.ListenAddr, err)
	}
	return s.Serve(ctx, ln)
}

// Serve serves on ln until ctx is cancelled. Split out from
// ListenAndServe so tests can serve on an ephemeral (":0") listener and
// still learn the bound address.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	httpServer := &http.Server{
		Handler: s.Handler(),
		// Tighter than the read API's: every legitimate request here is
		// one small POST from a browser, so there is no reason to hold
		// a connection open for a slow one.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          s.lines.HTTPErrorLog(s.logger(), slog.LevelInfo),
	}

	s.logger().Info("beacon listening", "addr", ln.Addr().String(), "path_prefix", s.pathPrefix(), "sites", len(s.Sites))

	serveErrCh := make(chan error, 1)
	go func() { serveErrCh <- httpServer.Serve(acceptretry.New(ln, s.logger())) }()

	select {
	case err := <-serveErrCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("beacon: shutdown: %w", err)
		}
		<-serveErrCh
		return nil
	}
}
