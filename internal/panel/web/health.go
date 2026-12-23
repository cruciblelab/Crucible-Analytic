package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
	"github.com/cruciblelab/crucible-analytic/internal/panel"
	"github.com/cruciblelab/crucible-analytic/internal/panel/preflight"
	"github.com/cruciblelab/crucible-analytic/internal/panel/ui"
	"github.com/cruciblelab/crucible-analytic/internal/profile"
	"github.com/cruciblelab/crucible-analytic/internal/schemaver"
)

// The system health page.
//
// # What it is for
//
// The highest-value thing for "log into the VDS less often" is not
// repair, it is knowing what is broken before somebody rings. This page
// is that, and its whole design is one rule:
//
//	every section fails on its own.
//
// A health page whose sections all go dark together is a health page
// that says nothing at the moment it is needed. So the services come
// from a database table, the storage facts from a second query, and the
// read API from an HTTP request - three sources, three independent
// failures, and a section that could not be filled says so where it
// would have been rather than taking the page with it.
//
// # Who sees it
//
// An owner, and a developer.
//
// Different from the mail page, deliberately. There the developer is
// refused because whoever controls outgoing mail receives every
// password-reset link - configuring it is close to becoming any user.
// Reading a health page grants nothing: it is a build number, a byte
// count and an uptime. It is also the developer's own diagnostic tool,
// and a support call that starts with "I cannot see anything" is the
// call this page exists to prevent.
//
// # What is not on it
//
// Any number derived from a visitor. Not one. Traffic counts live behind
// the read-only API and the per-site pages, and putting "events today"
// here would give the panel's role a route to the analytics it is
// specifically not allowed to have - through a page nobody would think
// to check, because the panel is supposed to read this table.

// HealthPath is the system health page.
const HealthPath = "/saglik"

// The two buttons this page carries, named in the form rather than
// inferred from which fields arrived.
//
// A handler that guesses what the client meant is a handler that can be
// made to guess wrong, and this page's two actions have different
// entitlements behind them: one is entitlement-only, the other can be
// locked to the developer password.
const (
	eylemYukselt      = "yukselt"
	eylemKaynakYenile = "kaynak_yenile"
	eylemSurum        = "surum"
	eylemYedek        = "yedek"
	// eylemYedekDogrula is its own action rather than a field inside
	// eylemYedek, for the reason the block above gives: the two take
	// different things from the form - one a choice of sets, the other
	// a choice of file - and a handler that decided between them by
	// looking at which field arrived would be a handler that can be
	// made to decide wrongly.
	eylemYedekDogrula = "yedek_dogrula"
	eylemYedekYukle   = "yedek_yukle"
	// eylemYenidenBaslat asks one service to restart (B3e).
	eylemYenidenBaslat = "yeniden_baslat"
)

// healthPage is Data for the template.
type healthPage struct {
	// Services is one row per service that has ever written a heartbeat.
	Services []healthService
	// ServicesError is filled when the heartbeat table could not be
	// read - a deployment that has not applied the schema, most likely.
	ServicesError string
	// NoServices means the table is there and empty: every service is
	// running a build from before the heartbeat existed, or none of them
	// is running.
	NoServices bool

	// DiskWithOperator replaces the storage, backup and disk sections
	// with one sentence, for a reader who does not speak for the
	// deployment (W1c). Every number in those sections is the whole
	// deployment's - table sizes, backup sizes, the database's size on
	// disk - and on a deployment shared by several customers the owner of
	// one site, who knows roughly what her own site writes, reads the
	// others' volume off the difference. The owner decided (2026-11-05):
	// those three are the operator's, and the owner of one site among
	// others is told so instead. On a one-customer deployment its owner
	// speaks for it and sees everything, as before.
	DiskWithOperator bool

	Storage      []healthStorage
	StorageError string
	// Disk is the filesystems behind the configured directories.
	//
	// Beside the table sizes above rather than replacing them: one
	// answers "how much is stored" and the other "how much room is
	// left", and only the second says whether the next write lands.
	Disk healthDisk

	API healthAPI

	// BeaconSites is when each site the viewer may see last heard from
	// its snippet (B3g); see beaconactivity.go.
	BeaconSites beaconActivitySection

	Schema      healthSchema
	SchemaError string

	// SelfURL is this page's own URL, so the template can poll it
	// without carrying a second copy of the constant. Derived from
	// HealthPath rather than written out: a path spelled twice is a
	// path that gets renamed once.
	//
	// Not SelfPath, which is what it was called first.
	// TestTheHealthPageCarriesNoVisitorNumbers refused that name, and
	// correctly: "path" on this page means a visitor's requested path,
	// which is precisely the class of value the panel's role may not
	// read. The check works by field name because a value check would
	// need the field to exist first, so a name that reads like a
	// forbidden one is a name worth changing rather than an exception
	// worth adding.
	SelfURL string

	// DiagnosticURL is where this page's facts are served as one file,
	// from the constant for the same reason as SelfURL.
	DiagnosticURL string

	// Checks are the preflight results that are not satisfied, and the
	// count of the ones that are.
	//
	// # Why this is on the health page and not only in the wizard
	//
	// Measured: preflight's checks were rendered in exactly two places,
	// both inside /kurulum/. A deployment whose installer finished the
	// wizard never sees them again - so a check added in a later version
	// is a check that every existing customer is invisible to, forever.
	//
	// The wizard's own first rule is that it "verifies more than it
	// configures". A verification that runs once, at install, and never
	// again is a verification of the day it ran.
	//
	// Derived rather than notified, which is the decision this section
	// rests on. A notification has to be created, delivered, marked
	// read, and cleaned up, and every one of those is a place for it to
	// be wrong; an unmet check is simply true until it is not. A new
	// check shipped in a new build appears here by itself, and
	// disappears by itself when somebody fixes it. Nothing stores that
	// it was seen.
	Checks []preflight.CheckResult
	// ChecksPassed is how many are satisfied, so a clean installation
	// gets a number rather than an empty space that could equally mean
	// "nothing ran".
	ChecksPassed int
	// ChecksError is filled when the checks could not be run at all.
	ChecksError string

	Upgrade      upgradeSection
	UpgradeError string
	Release      releaseSection
	ReleaseError string

	// The M3 refresh button and, beneath it, the M2 fetch log. Its own
	// section with its own error field, like every other part of this
	// page: an unreadable fetch log must not take the storage figures
	// down with it.
	RangeRefresh      rangeRefreshSection
	RangeRefreshError string

	// The backup section: the button, and the catalogue beneath it.
	// Its own error field like every other part of this page - a
	// catalogue that cannot be read must not take the disk figures with
	// it.
	Backup      backupSection
	BackupError string

	// The restart button (B3e) and what each service did with the last
	// request. Its own error field, like every section on this page.
	Restart      restartSection
	RestartError string
}

// healthSchema is what the database says its schema is, next to what
// this build expects.
//
// The pair is the point. A version on its own is a number somebody
// typed; a version beside the one the running code wants is the answer
// to "why did the collector stop writing" - which, measured, is a
// process that starts, passes its ping, and loses every row it is
// handed. See internal/schemaver.
type healthSchema struct {
	// Installed is what the database holds, "-" when nothing is
	// recorded.
	Installed string
	// Expected is what this build was compiled against.
	Expected string

	// Matches is the only field that should normally be true, and the
	// three below say what kind of mismatch it is when it is not.
	Matches bool
	// Ahead means the binary wants a newer schema than is installed:
	// the direction that loses rows.
	Ahead bool
	// Behind means the database is newer than the binary. Safe - an old
	// binary writes through an added column without noticing - but it
	// means somebody rolled a binary back and left the schema.
	Behind bool
	// Unrecorded means this database predates schema versioning. Not a
	// fault, and not a match either.
	Unrecorded bool

	AppliedBy   string
	Fingerprint string
}

// healthService is one service as the page draws it.
type healthService struct {
	// Name is the database role, which is also the identity the
	// row-level policy checks. The template turns it into a label.
	Name string
	// Instance is which of that role's processes this row is: a
	// collector's site (W3). Empty for a role that runs once.
	Instance string
	Version  string
	// Stale means the last beat is older than three intervals. Not
	// "down": this page cannot know that, and a page that says DOWN
	// about a service having a slow minute is a page somebody stops
	// believing.
	Stale bool
	// Missing means this service has no row at all, which is a different
	// fact from a stale one and wants a different sentence.
	Missing bool

	LastBeat time.Time
	Uptime   time.Duration

	// Profile is the resource profile this service reports, already
	// turned into the name a person reads. Empty for the services that
	// have none and for a collector too old to report one; the template
	// draws a dash there rather than inventing a value.
	//
	// The label comes from internal/profile rather than from the message
	// table, because that package is where the profiles are defined and
	// a second list of their names would be a second thing to update.
	// An id this build does not know is shown raw: a newer collector
	// against an older panel should say something true rather than
	// nothing at all.
	Profile string

	// TokenKey is what this service says about its IP token key, already
	// turned into a word (5b). Empty for the services that write no
	// addresses and for a build older than the column; the template draws
	// a dash there.
	//
	// # Why it is on this page at all
	//
	// Because the question it answers is asked somewhere else. A customer
	// who cannot switch privacy.ip_storage to full gets a refusal on the
	// settings page naming the service that said no - and the operator
	// who has to fix it is reading this page, where every other
	// per-service fact lives. Without it, the only route to the answer is
	// to try the switch and read the error, which is a page that can only
	// be consulted by poking it.
	//
	// # Why it is not called IPTokenKey
	//
	// TestTheHealthPageCarriesNoVisitorNumbers refused that name, for the
	// same reason it refused SelfPath: this page may carry no field whose
	// name reads as a number about a visitor, and it checks names because
	// checking values would need the field to exist first. "IP" in a field
	// name on this page is worth losing rather than excusing - the value
	// here is a yes or no about a configuration file, and the shorter name
	// says that at least as well.
	TokenKey string
	// TokenKeyMissing marks the refusing states, so the template can
	// draw attention without deciding which words mean trouble.
	TokenKeyMissing bool

	Counters []healthCounter

	// UnknownSite is how many events this service refused for naming a
	// site it does not accept - the beacon's count, zero everywhere
	// else. Its own field rather than one more counter because it is the
	// one refusal with an action attached, and the page says what the
	// action is (the allowlist setting) under the row.
	UnknownSite int64

	// Withheld says the counters and the last error are missing because
	// they are every customer's and this reader does not speak for the
	// deployment (shownBeats).
	Withheld bool

	LastError   string
	LastErrorAt time.Time
}

// healthCounter is one counter with its label already resolved.
type healthCounter struct {
	Label string
	Value int64
	// Parts is the counter split by reason, drawn under it. Only the
	// refusals total has parts today.
	Parts []healthCounter
}

// healthStorage is one table's size and shape.
type healthStorage struct {
	Table string
	// Label is the table's name in the reader's language.
	Label string
	Bytes int64
	// Missing means the table is not in the database. Its own flag
	// rather than a zero size: "not installed" and "installed and empty"
	// send an operator to two different places.
	Missing    bool
	Hypertable bool
	Chunks     int64
	// Retention is the age at which rows are dropped, zero when nothing
	// drops them.
	Retention time.Duration
}

// healthAPI is whether the read-only API answered.
type healthAPI struct {
	// Configured is whether an address is set at all. Unset is a
	// supported deployment, not a fault.
	Configured bool
	Reachable  bool
	Detail     string
	// Took is how long the request took, which is the difference between
	// "answering" and "answering in four seconds".
	Took time.Duration
}

// healthCounterOrder is the order counters are drawn in, and the closed
// set the labels are looked up from.
//
// Ordered by what an operator reads first. Dropped is not last: it is
// the number that means data was lost, and a page that buries it under
// three larger numbers has buried the only line that needed reading.
var healthCounterOrder = []string{
	heartbeat.CounterDropped,
	heartbeat.CounterWritten,
	heartbeat.CounterAccepted,
	heartbeat.CounterPaused,
	heartbeat.CounterRejected,
	heartbeat.CounterGeoBlocked,
	heartbeat.CounterVerdictTampered,
	heartbeat.CounterVerdictOtherAddress,
	heartbeat.CounterVerdictUnchecked,
	heartbeat.CounterRateUntracked,
	heartbeat.CounterErrors,
	heartbeat.CounterDeadline,
	heartbeat.CounterLogLost,
}

// verdictCounter is the beacon's verdict checks, drawn only when one did
// not hold.
var verdictCounter = map[string]bool{
	heartbeat.CounterVerdictTampered:     true,
	heartbeat.CounterVerdictOtherAddress: true,
	heartbeat.CounterVerdictUnchecked:    true,
}

// healthHandler serves the page.
func (s *Server) healthHandler(w http.ResponseWriter, r *http.Request) {
	lang := s.language(r)
	if !s.haveStore(w, r, lang) {
		return
	}
	p, ok := s.requireHealthReader(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		s.renderHealth(w, r, lang, p, pressed{})
	case http.MethodPost:
		// The upgrade button. The page was read-only until L3, which is
		// why healthHandler used to sit in the deliberately-unguarded
		// list in limits_integration_test.go - and why it has to move
		// out of it now.
		if !s.acceptPost(w, r, lang) {
			return
		}
		access := s.healthAccess(r.Context(), p)
		// Two buttons on one page now, so the form says which. Dispatched
		// on an explicit value rather than on which field happens to be
		// present: a handler that guesses what the client meant is a
		// handler that can be made to guess wrong.
		var posted pressed
		switch r.FormValue("eylem") {
		case eylemKaynakYenile:
			section, sectionErr := s.rangeRefreshPost(r, s.ranges(), lang, access)
			posted.refresh, posted.refreshErr = &section, sectionErr
		case eylemYukselt:
			section, sectionErr := s.upgradePost(r, s.upgrades(), lang, access)
			posted.upgrade, posted.upgradeErr = &section, sectionErr
		case eylemSurum:
			section, sectionErr := s.releasePost(r, s.releases(), lang, access)
			posted.release, posted.releaseErr = &section, sectionErr
		case eylemYedek:
			section, sectionErr := s.backupPost(r, s.backups(), lang, access)
			posted.backup, posted.backupErr = &section, sectionErr
		case eylemYedekDogrula:
			section, sectionErr := s.backupVerifyPost(r, s.backups(), lang, access)
			posted.backup, posted.backupErr = &section, sectionErr
		case eylemYedekYukle:
			section, sectionErr := s.backupRestorePost(r, s.backups(), lang, access)
			posted.backup, posted.backupErr = &section, sectionErr
		case eylemYenidenBaslat:
			section, sectionErr := s.restartPost(r, s.restarts(), lang, access)
			posted.restart, posted.restartErr = &section, sectionErr
		default:
			s.Renderer.ErrorIn(w, r, http.StatusBadRequest, lang)
			return
		}
		s.renderHealth(w, r, lang, p, posted)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		s.Renderer.ErrorIn(w, r, http.StatusMethodNotAllowed, lang)
	}
}

// healthAccess is what this principal may do, for the upgrade section.
//
// The page's own entry check (requireHealthReader) answers "may you read
// this", which is a different question from "may you press that" - and
// conflating them is how a read-only page grows a button somebody was
// never meant to have.
func (s *Server) healthAccess(ctx context.Context, p panel.Principal) panel.Access {
	access := panel.Access{Principal: p}
	if p.Superadmin || p.Kind == panel.PrincipalDeveloper {
		return access
	}
	// The schema, the backups, the restarts are the deployment's, so the
	// answer is the deployment's: an owner of every site (W1b). It used to
	// be "an owner of any site is the customer this deployment belongs
	// to", which is true of a deployment with one customer and false of
	// one with two - where it let either of them press every button on
	// this page for both. The owner of one site among others still reads
	// the page (requireHealthReader); the forms are not drawn for them,
	// and the store refuses them if posted anyway (mayOperateDeployment).
	deployment, err := s.Store.DeploymentAccess(ctx, p)
	if err != nil {
		s.logger().Error("panel: asking whether an account owns every site", "err", err)
		return access
	}
	if deployment.SpeaksForDeployment() {
		access = deployment
		access.Member = true
	}
	return access
}

// requireHealthReader resolves somebody entitled to read the page.
//
// An owner or a developer. The developer is allowed here and refused on
// the mail page, and the difference is what the page hands over: mail
// configuration is close to becoming any user, and a byte count is a
// byte count.
func (s *Server) requireHealthReader(w http.ResponseWriter, r *http.Request) (panel.Principal, bool) {
	p, ok := s.requireUser(w, r)
	if !ok {
		return panel.Principal{}, false
	}
	if p.Kind == panel.PrincipalDeveloper {
		return p, true
	}
	if s.ownsAnySite(r.Context(), p) {
		return p, true
	}
	s.Renderer.ErrorIn(w, r, http.StatusForbidden, s.language(r))
	return panel.Principal{}, false
}

// pressed is what a POST has already decided, so the render below does
// not read it a second time.
//
// A struct of pointers rather than a second render function: this file
// already warns that a handler with two render sites grows a third, and
// a page with two buttons would have made it three today.
type pressed struct {
	upgrade    *upgradeSection
	upgradeErr string
	release    *releaseSection
	releaseErr string
	refresh    *rangeRefreshSection
	backup     *backupSection
	backupErr  string
	refreshErr string
	restart    *restartSection
	restartErr string
}

func (s *Server) renderHealth(w http.ResponseWriter, r *http.Request, lang *ui.Language,
	p panel.Principal, posted pressed) {
	ctx := r.Context()
	now := time.Now()

	data := healthPage{
		SelfURL:       HealthPath,
		DiagnosticURL: DiagnosticPath,
	}

	// Three sources, gathered independently. Each failure is written
	// into its own field and none of them returns early - which is the
	// page's entire reason for existing.
	data.Checks, data.ChecksPassed, data.ChecksError = s.healthChecks(ctx, lang)
	data.Services, data.ServicesError, data.NoServices = s.healthServices(ctx, lang, now, p)
	data.Schema, data.SchemaError = s.healthSchema(ctx, lang)
	// Not read at all for somebody who is not shown them: a section
	// left empty by the template is a number still computed, and one
	// edit away from being drawn.
	data.DiskWithOperator = !s.speaksForDeployment(ctx, p)
	if !data.DiskWithOperator {
		data.Storage, data.StorageError = s.healthStorage(ctx, lang)
		data.Disk = s.healthDiskSection(ctx, s.database(), lang)
	}
	data.API = s.healthAPI(ctx)
	data.BeaconSites = s.beaconActivityFor(ctx, lang, p)

	// Read fresh unless the press just built it, because the answer a
	// pressed section carries is about the press rather than about the
	// state before it.
	//
	// Per section, not per request: pressing refresh must still show the
	// current upgrade state, and the version before this one rebuilt only
	// the section that was pressed while leaving the other one empty -
	// which drew a page with half of it missing.
	access := s.healthAccess(ctx, p)
	if posted.upgrade != nil {
		data.Upgrade, data.UpgradeError = *posted.upgrade, posted.upgradeErr
	} else {
		data.Upgrade, data.UpgradeError = s.upgradeStatusFor(ctx, s.upgrades(), lang, access)
	}
	if posted.release != nil {
		data.Release, data.ReleaseError = *posted.release, posted.releaseErr
	} else {
		data.Release, data.ReleaseError = s.releaseStatusFor(ctx, s.releases(), lang, access)
	}
	if posted.refresh != nil {
		data.RangeRefresh, data.RangeRefreshError = *posted.refresh, posted.refreshErr
	} else {
		data.RangeRefresh, data.RangeRefreshError = s.rangeRefreshStatusFor(ctx, s.ranges(), lang, access)
	}
	switch {
	case data.DiskWithOperator:
		// The backup list is sizes of everybody's data (W1c), and its
		// buttons were never this reader's (W1b).
	case posted.backup != nil:
		data.Backup, data.BackupError = *posted.backup, posted.backupErr
	default:
		data.Backup, data.BackupError = s.backupStatusFor(ctx, s.backups(), lang, access)
	}
	if posted.restart != nil {
		data.Restart, data.RestartError = *posted.restart, posted.restartErr
	} else {
		data.Restart, data.RestartError = s.restartStatusFor(ctx, s.restartStatusReader(), lang, access)
	}

	page := s.page(r, lang, panel.Access{Principal: p}, "saglik", lang.T("saglik.baslik"))
	page.Data = data
	s.Renderer.Render(w, r, http.StatusOK, "saglik", page)
}

// healthSchema asks the database what schema it carries.
//
// Its own gatherer with its own error field, like every other section
// here: this page exists because an operator needs the parts that work
// even when one part does not, and a schema read that fails must not
// take the heartbeat table down with it.
func (s *Server) healthSchema(ctx context.Context, lang *ui.Language) (healthSchema, string) {
	out := healthSchema{Expected: strconv.Itoa(schemaver.Version)}

	st, err := schemaver.Read(ctx, s.Store.Pool())
	switch {
	case errors.Is(err, schemaver.ErrNoTable):
		// An installation made before schema versioning existed. Said
		// plainly rather than as an error, because it is not one - it
		// is what every deployment older than this feature looks like,
		// and the fix is a line in the release notes, not a repair.
		out.Unrecorded = true
		out.Installed = "-"
		return out, ""
	case err != nil:
		s.logger().Error("panel: reading the schema version", "err", err)
		return out, lang.T("saglik.sema.okunamadi")
	}

	if !st.Recorded {
		out.Unrecorded = true
		out.Installed = "-"
		return out, ""
	}

	out.Installed = strconv.Itoa(st.Version)
	out.AppliedBy = st.AppliedBy
	out.Fingerprint = st.Fingerprint
	out.Matches = st.Matches()
	out.Ahead = st.Ahead()
	out.Behind = st.Behind()

	// Matched on the fingerprint, reported by the version. A database
	// whose number agrees and whose fingerprint does not is the case
	// worth naming: same version, different schema, which is what a
	// half-applied upgrade leaves behind.
	if !out.Matches && !out.Ahead && !out.Behind {
		out.Ahead = true
	}
	return out, ""
}

// instancesShownTo is which instance rows a reader may see (W3).
//
// An instance is named after a site, so a row is a site id: the reader
// who speaks for the deployment sees every one, and anybody else sees
// the instances of the sites they own - the rule beaconActivityFor
// follows, for the same reason (W1). A role's own row names no site and
// is shown to every reader, as it was before instances existed.
func (s *Server) instancesShownTo(ctx context.Context, p panel.Principal) func(instance string) bool {
	if s.speaksForDeployment(ctx, p) {
		return func(string) bool { return true }
	}
	owned, err := s.ownedSites(ctx, p)
	if err != nil {
		s.logger().Warn("panel: listing the reader's sites for the service rows", "err", err)
	}
	set := make(map[string]bool, len(owned))
	for _, site := range owned {
		set[site] = true
	}
	return func(instance string) bool { return instance == "" || set[instance] }
}

// shownBeat is one heartbeat row as this reader may see it.
type shownBeat struct {
	heartbeat.Beat
	Withheld bool
}

// shownBeats is the heartbeat rows for one reader, on the page and in the
// diagnostic file alike.
//
// The rows a reader may see are instancesShownTo's. A role's own row -
// the beacon's, a collector serving every site - is shown to everybody,
// because "is it running" is every customer's question; what it counts is
// not. Its counters are the sum over all sites, so the owner of one could
// read the other's events off it by subtracting their own, and its last
// error is whatever any site's request made the service say. Both are
// withheld from a reader who does not speak for the deployment (PLAN §X4).
//
// The error is masked for everybody, as the log lines of the file are:
// the text can carry a visitor's address.
func (s *Server) shownBeats(ctx context.Context, p panel.Principal) ([]shownBeat, error) {
	beats, err := heartbeat.Read(ctx, s.Store.Pool())
	if err != nil {
		return nil, err
	}
	whole := s.speaksForDeployment(ctx, p)
	shown := s.instancesShownTo(ctx, p)
	out := make([]shownBeat, 0, len(beats))
	for _, b := range beats {
		if !shown(b.Instance) {
			continue
		}
		row := shownBeat{Beat: b, Withheld: !whole && b.Instance == ""}
		if row.Withheld {
			row.Counters, row.LastError, row.LastErrorAt = nil, "", time.Time{}
		}
		row.LastError = maskText(row.LastError)
		out = append(out, row)
	}
	return out, nil
}

// healthServices is the service rows of the page.
func (s *Server) healthServices(ctx context.Context, lang *ui.Language, now time.Time, p panel.Principal) ([]healthService, string, bool) {
	beats, err := s.shownBeats(ctx, p)
	if err != nil {
		s.logger().Error("panel: reading service heartbeats", "err", err)
		return nil, lang.T("saglik.servis.okunamadi"), false
	}
	if len(beats) == 0 {
		return nil, "", true
	}

	out := make([]healthService, 0, len(beats))
	for _, b := range beats {
		row := healthService{
			Name:        b.Service,
			Instance:    b.Instance,
			Version:     b.Version,
			Stale:       b.Stale(now, heartbeat.DefaultInterval),
			LastBeat:    b.BeatAt,
			Uptime:      b.Uptime(),
			LastError:   b.LastError,
			LastErrorAt: b.LastErrorAt,
			Profile:     profileLabel(b.Profile),
			Withheld:    b.Withheld,
		}
		// Only the two services that write an address have an opinion, so
		// only they get a word here. The read API reports nothing and gets
		// a dash - which is the same cell an older build produces, and
		// that is correct: the page cannot tell those apart and must not
		// pretend to.
		switch b.IPTokenKey {
		case heartbeat.TokenKeyPresent:
			row.TokenKey = lang.T("saglik.jeton_var")
		case heartbeat.TokenKeyAbsent:
			row.TokenKey = lang.T("saglik.jeton_yok")
			row.TokenKeyMissing = true
		}
		row.Counters = labelledCounters(lang, b.Counters)
		row.UnknownSite = b.Counters[heartbeat.CounterRejectedUnknownSite]
		out = append(out, row)
	}
	return out, "", false
}

// labelledCounters is a row's counters as the page draws them: only the
// ones with a label, in a fixed order. A counter a service invented and
// nobody has words for would otherwise render as a raw identifier on an
// operator's screen; the test in health_test.go keeps the two lists
// together.
func labelledCounters(lang *ui.Language, counters map[string]int64) []healthCounter {
	var out []healthCounter
	for _, key := range healthCounterOrder {
		value, present := counters[key]
		if !present {
			continue
		}
		// Only when a pause held something back. Every writer reports the
		// counter, zero included, because its presence is what tells the
		// panel the build honours a pause; drawn at zero it would be one
		// line of nothing under every service on the page read during an
		// incident.
		if key == heartbeat.CounterPaused && value == 0 {
			continue
		}
		// The same for the country and ASN rules (B3f): reported at zero
		// by every collector that counts, drawn only when a rule turned
		// something away.
		if key == heartbeat.CounterGeoBlocked && value == 0 {
			continue
		}
		// And the collector's verdict (W2): a deployment that is wired
		// right reports three zeros forever.
		if verdictCounter[key] && value == 0 {
			continue
		}
		// And the event rate's full table (W2b): a limit of the beacon
		// that a deployment may never reach.
		if key == heartbeat.CounterRateUntracked && value == 0 {
			continue
		}
		c := healthCounter{
			Label: lang.T("saglik.sayac." + key),
			Value: value,
		}
		if key == heartbeat.CounterRejected {
			c.Parts = rejectionParts(lang, counters)
		}
		out = append(out, c)
	}
	return out
}

// rejectionParts is the refusals by reason, drawn under the total.
//
// Only the reasons that happened. Five zeros under every "Reddedilen: 0"
// would be five lines saying nothing on the one page read during an
// incident; a reason that did happen is exactly the line that says what
// to do next. A build older than the split reports no reasons at all,
// and then the total simply stands alone - which is what it was.
func rejectionParts(lang *ui.Language, counters map[string]int64) []healthCounter {
	var parts []healthCounter
	for _, key := range heartbeat.RejectionCounters {
		if n := counters[key]; n > 0 {
			parts = append(parts, healthCounter{Label: lang.T("saglik.sayac." + key), Value: n})
		}
	}
	return parts
}

// healthStorage reads what the panel may know about the tables.
func (s *Server) healthStorage(ctx context.Context, lang *ui.Language) ([]healthStorage, string) {
	facts, err := s.Store.StorageFacts(ctx)
	if err != nil {
		s.logger().Error("panel: reading storage facts", "err", err)
		return nil, lang.T("saglik.depolama.okunamadi")
	}
	out := make([]healthStorage, 0, len(facts))
	for _, f := range facts {
		out = append(out, healthStorage{
			Table:      f.Table,
			Label:      lang.T("saglik.tablo." + f.Table),
			Bytes:      f.Bytes,
			Missing:    f.Bytes == 0 && !f.Hypertable,
			Hypertable: f.Hypertable,
			Chunks:     f.Chunks,
			Retention:  f.RetentionAfter,
		})
	}
	return out, ""
}

// healthAPI asks the read-only API whether it is there.
//
// Its own short deadline. The page must render while the API is wedged,
// and "wedged" is the case a generous timeout turns into a page that
// hangs - which is indistinguishable, from a browser, from a panel that
// is down too.
func (s *Server) healthAPI(ctx context.Context) healthAPI {
	out := healthAPI{Configured: s.Analytics.Configured()}
	if !out.Configured {
		return out
	}

	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	started := time.Now()
	// KnownSites is the cheapest authenticated call this client has, and
	// it exercises the whole path the dashboard uses: the address, the
	// token, and the API's own database connection. A bare /healthz would
	// prove the process is listening and nothing about whether the panel
	// can actually read through it - which is the question.
	_, _, err := s.Analytics.KnownSites(ctx, true, false)
	out.Took = time.Since(started)
	if err != nil {
		out.Detail = err.Error()
		return out
	}
	out.Reachable = true
	return out
}

// profileLabel turns a reported profile id into the name a person reads.
//
// An empty id stays empty: three of the four services have no profile,
// and a placeholder would look like one they had.
func profileLabel(id string) string {
	if id == "" {
		return ""
	}
	if p, ok := profile.ByID(id); ok {
		return p.Label
	}
	// Unknown, which means a service newer than this panel. Its own id
	// is the most truthful thing available, and more useful than a blank
	// cell to whoever is working out why the two disagree.
	return id
}

// defaultHealthCheckBudget is how long the whole check run may take
// before the page gives up on it and renders everything else.
//
// Five seconds, and the number is chosen against the page rather than
// against the checks: the measured run is 17 ms, so this is three orders
// of magnitude of headroom for the normal case, and the only thing it
// decides is how long a wedged database can hold a page that exists to
// report a wedged database.
//
// It is bounded above by the server's own 60 second write timeout, which
// is what stops a hung request outright. The difference between the two
// is the whole point: at 60 seconds the reader gets nothing, at five
// they get every section that did not depend on the stuck one.
const defaultHealthCheckBudget = 5 * time.Second

// checkBudget is the deadline this server gives the check run.
func (s *Server) checkBudget() time.Duration {
	if s.HealthCheckBudget > 0 {
		return s.HealthCheckBudget
	}
	return defaultHealthCheckBudget
}

// healthChecks runs the setup checks and keeps the ones worth showing.
//
// Pass is dropped and the rest are kept, including skip: "we looked and
// it was fine" needs no line, while "we did not look" is a fact somebody
// may want to act on and is exactly what a newly shipped check reports
// on a deployment that has never been told about it.
//
// A nil Checker is not an error. The panel can be built without one -
// see Server.Preflight - and a health page that refused to render
// because an optional component is absent would be the page failing at
// the job it exists for.
//
// # Why this run is bounded and the wizard's is not
//
// Measured, against the real database, worst of three runs:
//
//	no service URLs                17 ms
//	one service refusing the port   2 ms
//	one service blackholed       5,007 ms
//	two services blackholed     10,011 ms
//
// preflight.Run probes each configured /healthz in turn, with a five
// second client timeout each. On the wizard that is the right shape:
// once, at install, with somebody waiting for exactly that answer.
//
// Here it is the wrong shape twice over. This page renders on every
// load and T1 makes it re-render every five seconds while an upgrade is
// running, so a blackholed service turns one slow page into a queue of
// them - and an unreachable service is the state somebody opens this
// page *in*. Worse, the checks are gathered before the other sections,
// so a blocked probe delays the services, schema and storage sections
// too, and "each section fails on its own" is the page's entire design.
//
// So the probes are dropped here rather than made faster. Not to save
// the milliseconds: this page already answers "is that service alive"
// from its heartbeat rows, and answers it better. /healthz says the
// process is up right now; a heartbeat row says the last write
// succeeded, and at what time. Running the weaker probe to delay the
// stronger one would be a bad trade at any speed.
//
// The deadline is for everything else. Every remaining check is a query
// against the panel's own database, which is the one dependency this
// page cannot route around - and a wedged database must produce a
// section that says so, not a page that never arrives.
func (s *Server) healthChecks(ctx context.Context, lang *ui.Language) ([]preflight.CheckResult, int, string) {
	if s.Preflight == nil {
		return nil, 0, ""
	}

	results := s.runHealthChecks(ctx)
	unmet := make([]preflight.CheckResult, 0, len(results))
	passed := 0
	for _, r := range results {
		if r.Status == preflight.CheckPass {
			passed++
			continue
		}
		unmet = append(unmet, r)
	}
	if len(results) == 0 {
		return nil, 0, lang.T("saglik.kontroller.okunamadi")
	}
	return unmet, passed, ""
}

// runHealthChecks runs the checks the way this page does - without the
// service probes, inside the page's budget - and returns every result,
// passed ones included. Nil when no checker is wired.
//
// One runner for the page and the diagnostic file, so the file cannot
// report a check the page did not run or run it with another budget.
func (s *Server) runHealthChecks(ctx context.Context) []preflight.CheckResult {
	if s.Preflight == nil {
		return nil
	}
	cfg := s.preflightConfig()
	cfg.SkipServices = true

	ctx, cancel := context.WithTimeout(ctx, s.checkBudget())
	defer cancel()
	return s.Preflight.Run(ctx, cfg)
}
