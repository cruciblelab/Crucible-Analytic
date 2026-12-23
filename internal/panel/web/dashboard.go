package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
	"github.com/cruciblelab/crucible-analytic/internal/panel"
	"github.com/cruciblelab/crucible-analytic/internal/panel/analytics"
	"github.com/cruciblelab/crucible-analytic/internal/panel/ui"
)

// The page the whole product exists for.
//
// Everything before this phase built the machinery: two collectors
// writing two tables, a read-only API over them, a panel with accounts
// and permissions. None of it showed a customer a number. This does.
//
// Three decisions run through it.
//
// **The numbers arrive over HTTP.** The panel's database role cannot
// read the analytics tables, deliberately, so this page calls the
// read-only API exactly as an external dashboard would. See
// internal/panel/analytics.
//
// **The card set is a closed registry, not six blocks of template.**
// C6 makes which cards appear a per-deployment setting, and a page with
// six hard-coded cards is a page C6 has to take apart first. Written as
// data now, so that phase becomes a selection rather than a rewrite.
//
// **A range is whole days in the panel's timezone.** Sessions are
// counted within the range, so one that began before it is truncated:
// "the last seven days" measured from the current instant produces
// numbers that do not match what the customer means by last week and
// cannot be added to the neighbouring period. Whole local days are what
// makes the timezone setting more than cosmetic.

// SitePathPrefix is where a site's numbers live: /site/{site}.
//
// The member list already lives under this prefix as
// /site/{site}/uyeler, so the dashboard takes the bare path - a site's
// own page, with its sections beneath it.
const dashboardPathSuffix = ""

// cardSource says which of the two data sources a card reads.
//
// It decides what an empty card means, which is the whole reason the
// distinction is carried this far up: a site with no beacon rows and a
// working collector is an ordinary deployment, not a fault.
type cardSource string

const (
	sourceTraffic cardSource = "trafik"
	sourceBeacon  cardSource = "beacon"
)

// cardID is the closed set of things this panel can show.
type cardID string

const (
	cardVisitors   cardID = "ziyaretci"
	cardPageviews  cardID = "goruntuleme"
	cardSessions   cardID = "oturum"
	cardBounceRate cardID = "hemen_cikma"
	cardHumanIPs   cardID = "insan"
	cardBotIPs     cardID = "bot"
)

// cardDef describes one card.
//
// Value takes the formatter rather than returning a number, because
// these are not all the same kind of quantity: a count, a ratio and a
// duration format differently and in a way that depends on the reader's
// language. Handing back a float and letting the template guess is how a
// bounce rate ends up rendered as "0.42".
type cardDef struct {
	ID     cardID
	Source cardSource
	// Value is the figure as text, already formatted for this language.
	Value func(analytics.Dashboard, *ui.Formatter) string
	// Estimated reports whether this card's figure came back as an
	// estimate rather than a count. Nil for a card whose figure is never
	// one.
	//
	// # Why this is per card and not per page
	//
	// Because only some of the numbers on this page can be estimates.
	// Since O3 the read API answers a visitor count either exactly or
	// from merged daily sketches, depending on how many rows the range
	// holds - and it says which in every response. The beacon's figures
	// are never estimated. A page-wide marker would tell a customer
	// their pageview count was approximate, which would be false.
	//
	// # Why a function and not a boolean on the card
	//
	// Because it is a property of the answer, not of the card: the same
	// card is exact for a 24-hour range and estimated for a 90-day one
	// on a busy site, and exact for both on a quiet one.
	//
	// A card that reads a visitor figure and forgets this is caught
	// rather than reviewed for: TestEveryCardThatReadsAVisitorCountSaysWhenItIsAnEstimate
	// perturbs the three visitor figures, sees which cards' values move,
	// and requires each of those to carry the marker.
	Estimated func(analytics.Dashboard) bool
}

// cards is every card this panel knows how to draw.
//
// Adding one is a code change that goes through review - the same rule
// the settings registry follows, for the same reason: a running system
// should not be talkable into rendering a figure nobody designed.
var cards = map[cardID]cardDef{
	cardVisitors: {
		ID: cardVisitors, Source: sourceBeacon,
		Value: func(d analytics.Dashboard, f *ui.Formatter) string {
			return f.Number(int64(d.Beacon.Visitors))
		},
	},
	cardPageviews: {
		ID: cardPageviews, Source: sourceBeacon,
		Value: func(d analytics.Dashboard, f *ui.Formatter) string {
			return f.Number(int64(d.Beacon.Pageviews))
		},
	},
	cardSessions: {
		ID: cardSessions, Source: sourceBeacon,
		Value: func(d analytics.Dashboard, f *ui.Formatter) string {
			return f.Number(int64(d.Beacon.Sessions))
		},
	},
	cardBounceRate: {
		ID: cardBounceRate, Source: sourceBeacon,
		Value: func(d analytics.Dashboard, f *ui.Formatter) string {
			return f.Percent(d.Beacon.BounceRate, 0)
		},
	},
	cardHumanIPs: {
		ID: cardHumanIPs, Source: sourceTraffic,
		Value: func(d analytics.Dashboard, f *ui.Formatter) string {
			return f.Number(int64(d.Traffic.HumanIPs))
		},
		Estimated: estimatedVisitors,
	},
	cardBotIPs: {
		ID: cardBotIPs, Source: sourceTraffic,
		Value: func(d analytics.Dashboard, f *ui.Formatter) string {
			return f.Number(int64(d.Traffic.BotIPs))
		},
		Estimated: estimatedVisitors,
	},
}

// estimatedVisitors reads the read API's own word for it.
//
// The constant lives in internal/panel/analytics, which is this panel's
// side of the wire format. Nothing in this binary imports the read
// service's own package - they are separately deployable processes and a
// compile-time dependency would say otherwise; a test in this package
// holds that rule structurally. What keeps the two spellings from
// drifting is a different test, one that marshals the producer's type
// and decodes it with the consumer's, which is the only arrangement this
// project has found that neither side can pass alone.
func estimatedVisitors(d analytics.Dashboard) bool {
	return d.Traffic.VisitorCounts == analytics.VisitorCountsEstimated
}

// defaultCards is what a deployment shows before anybody configures it.
//
// Four a customer recognises from any analytics tool, and two that are
// the reason this product exists at all: the collector counts the
// visitors no JavaScript-based tool can see, and separates the automated
// ones from the people. Ordered so the familiar four come first - the
// point of the last two is best made to somebody who has already found
// their footing on the page.
var defaultCards = []cardID{
	cardVisitors, cardPageviews, cardSessions, cardBounceRate,
	cardHumanIPs, cardBotIPs,
}

// emptiness is why a card has no number, which is three different facts
// wearing one appearance.
//
// Collapsing them into "no data" would present an installation step
// nobody performed as though it were a measurement - the distinction
// §D5 draws between "we stopped collecting" and "we never collected",
// applied one level down.
type emptiness string

const (
	// hasData means the number is real, including when it is zero.
	hasData emptiness = ""
	// neverInstalled means this source has never written a row for this
	// site. For the beacon that is the usual cause: no snippet.
	neverInstalled emptiness = "kurulmamis"
	// nothingInRange means the source is installed and this period is
	// genuinely empty. A measurement, not a gap.
	nothingInRange emptiness = "bos"
	// unreachable means the read API did not answer.
	unreachable emptiness = "ulasilamiyor"
	// refused means it answered and would not serve this token.
	refused emptiness = "reddedildi"
	// notCollected means this deployment is not gathering what the view
	// shows, so there is nothing to be empty.
	//
	// # Why this is not nothingInRange
	//
	// Both draw no rows, and they mean opposite things. nothingInRange
	// is a measurement - we looked and the period holds nothing.
	// notCollected is the absence of a measurement, and telling a
	// customer "no visitors from any country" when the country lookup is
	// switched off is the kind of confident wrong number this whole
	// product is written against.
	//
	// D5's rule, in the plan's own words: *sıfır, baktık ve bulamadık
	// demektir; yokluk, bakmadık demektir.* The same distinction the API
	// makes by flagging its never-determined group rather than dropping
	// it, and that internal/asnlookup makes by returning "" for an
	// address it could not resolve.
	//
	// The view is still drawn. A section hidden because of the profile
	// is a feature the customer who raised their profile would never
	// discover they had bought.
	notCollected emptiness = "toplanmiyor"
)

// cardView is one card as the template receives it.
type cardView struct {
	ID    cardID
	Label string
	Help  string
	Value string
	// Empty is why there is no number. hasData means Value is real.
	Empty emptiness
	// EmptyText is the sentence for Empty, already in the reader's
	// language.
	EmptyText string
	// Approx is true when Value is an estimate rather than a count, and
	// ApproxText says so in the reader's language with the margin in it.
	//
	// Beside the number rather than in a footnote: a reader who takes
	// one figure off this page and puts it in a report will not have
	// read the footnote, and the difference between a count and an
	// estimate is exactly the thing they would want to have known.
	Approx     bool
	ApproxText string
	// MixedText says that the period holds both forms of a stored address,
	// so one visitor may be in Value twice. Empty when it holds one.
	MixedText string
}

// dashboardPage is Data for the template.
type dashboardPage struct {
	SiteID string
	// Chart is the beacon's activity over the period, laid out on the
	// server. Drawn above the cards: the cards say how much and the
	// chart says when, and reading the totals first fixes an impression
	// the shape then has to argue with.
	Chart ui.Chart
	// ChartEmpty is why there is no chart, using the same vocabulary as
	// a card's. A period with nothing in it is a measurement and gets
	// axes with a sentence; an unreachable API gets no box at all,
	// because an empty chart drawn over a failed call is a claim that
	// nothing happened.
	ChartEmpty     emptiness
	ChartEmptyText string
	// SnippetURL is where this site's tag is, set when the beacon has
	// never reported: the sentence says to add it, and this is the way.
	SnippetURL string
	Cards      []cardView
	// Sections are the breakdowns beneath the cards: which pages, from
	// where, which campaign. A card without one of these is a number a
	// customer can read and not act on.
	Sections []breakdownView
	// Scores and Crossover are the developer-mode views that are not
	// breakdowns. Drawn only when technical is true; a zero value renders
	// nothing, which is what the template checks.
	Scores    scoreView
	Crossover crossoverView
	// Technical says whether those two were asked for at all, so the
	// template can tell "developer mode is off" from "developer mode is
	// on and the collector has nothing".
	Technical bool
	// From and To are the range these numbers cover, in the panel's
	// zone, shown because a figure with no period attached is not a
	// figure.
	From time.Time
	To   time.Time
	// Ranges are the choices offered, with the current one marked.
	Ranges []rangeChoice
	// Notice is a page-wide problem: the API is unreachable, so no card
	// has anything. Per-card emptiness is on the card.
	Notice string
	// Automated is how many events in the period the figures leave out
	// as automated (W2), zero when the beacon was not read.
	Automated int
}

// rangeChoice is one option in the period picker.
type rangeChoice struct {
	Days     int
	Label    string
	URL      string
	Selected bool
}

// rangeDays are the periods offered.
//
// Whole days only, and short ones: the API caps a range at ninety local
// days (TestEveryOfferedRangeIsAnsweredInEveryZoneAllYear holds the two
// together) and the honest reason to keep the list short is that a picker
// with eleven options is a picker nobody reads. Ninety is the last entry
// because it matches the default retention period - offering a range
// longer than the data is kept would produce a page that quietly starts
// midway.
var rangeDays = []int{1, 7, 30, 90}

const defaultRangeDays = 7

// dashboardHandler draws one site's numbers.
func (s *Server) dashboardHandler(w http.ResponseWriter, r *http.Request) {
	lang := s.language(r)
	if !s.haveStore(w, r, lang) {
		return
	}
	p, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	siteID := r.PathValue("site")
	if siteID == "" {
		s.Renderer.ErrorIn(w, r, http.StatusNotFound, lang)
		return
	}
	// The only thing between one customer's numbers and another's. The
	// panel's API token reads every site, so this check is not a
	// convenience - it is the boundary.
	access, ok := s.siteAccess(w, r, p, siteID)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet, http.MethodHead:
	default:
		w.Header().Set("Allow", "GET, HEAD")
		s.Renderer.ErrorIn(w, r, http.StatusMethodNotAllowed, lang)
		return
	}

	days := s.rangeFrom(r)
	// One instant for the whole page. The range is derived from it and so
	// is the chart's cut-off; two calls to time.Now could straddle a
	// bucket boundary and draw a chart that runs a step past the period
	// it is labelled with.
	now := time.Now().In(s.zone(r.Context()))
	from, to := wholeDays(now, days)

	data := s.dashboardData(r.Context(), lang, siteID, days, now, from, to, access.ShowsTechnical())
	page := s.page(r, lang, access, "siteler", siteID)
	page.Site = ui.SiteView{ID: siteID, Name: s.siteName(r.Context(), access, siteID)}
	page.Heading = page.Site.Name
	page.Data = data
	if data.Notice != "" {
		page.Notices = append(page.Notices, ui.Notice{Level: ui.NoticeWarn, Body: data.Notice})
	}
	page.Notices = append(page.Notices, automatedNotice(lang, data.Automated)...)
	page.Notices = append(page.Notices, s.pauseNotice(r.Context(), lang, siteID, now)...)
	page.Notices = append(page.Notices, s.pastPausesNotice(r.Context(), lang, siteID, from, to, now)...)
	page.Notices = append(page.Notices, viewerNotice(lang, access)...)
	s.Renderer.Render(w, r, http.StatusOK, "pano", page)
}

// dashboardData fetches and shapes the page.
// technical says whether to draw the developer-mode sections. It is
// Access.ShowsTechnical - both the role and the preference - rather than
// the role alone, because this is the page that appears without anybody
// asking for it, and D6's rule is that the default view carries no
// fingerprints and no jargon. The detail pages take the role alone; see
// detailHandler for why the two differ.
func (s *Server) dashboardData(ctx context.Context, lang *ui.Language,
	siteID string, days int, now, from, to time.Time, technical bool) dashboardPage {

	data := dashboardPage{SiteID: siteID, From: from, To: to}
	for _, d := range rangeDays {
		data.Ranges = append(data.Ranges, rangeChoice{
			Days:     d,
			Label:    lang.Tn("pano.aralik.gun", d, strconv.Itoa(d)),
			URL:      sitePath(siteID) + "?gun=" + strconv.Itoa(d),
			Selected: d == days,
		})
	}

	f := ui.NewFormatter(lang, s.zone(ctx))

	// What this customer chose to see, and nothing else. The request is
	// built from that set rather than from the registry, so a block that
	// is off is not merely hidden - its call is never made.
	//
	// One call for the whole page: the summaries and the sections
	// together, concurrently, under one deadline. Fetching the cards and
	// then the sections would bound the page at twice PageTimeout while
	// reading, here, as though it were bounded by one.
	shown := s.visible(ctx, siteID)
	// The technical sections join the visible set here, before the request
	// is built, because they have to be *fetched* as well as drawn -
	// appending them further down would have rendered three sections whose
	// every call was never made.
	//
	// Appended rather than configured: C6 lets a deployment choose which
	// blocks its customer sees, and these are not among them. They are not
	// a customer's choice to make, they are a different reader's page, and
	// putting "fingerprints" on a visibility screen would offer a setting
	// to somebody who will never see its effect either way.
	if technical {
		shown.Breakdowns = append(append([]analytics.BreakdownKind(nil), shown.Breakdowns...), technicalBreakdowns...)
	}
	req := shown.request(sectionRows)
	// The chart is drawn only when a card it plots is on the page.
	//
	// # Why this is derived rather than given its own setting
	//
	// C6's promise is that a block nobody chose costs nothing - not
	// merely that it is hidden, but that its query never runs. The first
	// version of this hung the chart on req.Beacon, which made it
	// unconditional for any page with any beacon block on it, and
	// TestABlockNobodyChoseIsNeverQueried failed with the timeseries call
	// in its list. It was right to.
	//
	// A new visibility setting would be the obvious repair and it is the
	// wrong one: the chart introduces no quantity of its own. It draws
	// the visitor and pageview counts over time, and the customer already
	// has a switch for each. A second switch for the same two numbers is
	// a setting whose only job is to disagree with another setting.
	//
	// So a customer who turned both of those cards off has said they do
	// not want these numbers, and the chart of them is not drawn and not
	// fetched.
	if req.Beacon && slices.ContainsFunc(shown.Cards, chartPlots) {
		req.SeriesDays = days
	}
	// The histogram and the coverage summary, asked for with the rest of
	// the page: in a round of their own they started when everything else
	// had finished and brought a second budget with them.
	if technical {
		req.Technical = analytics.TechnicalRequest{Scores: true, Crossover: true}
	}
	site := s.Analytics.FetchSite(ctx, siteID, from, to, req)
	board := site.Dashboard

	// Every source this page actually asked for failing the same way is a
	// page-wide problem rather than six identical card messages.
	//
	// "Asked for" and not "both", now that a page can skip one: a summary
	// nobody wanted comes back zero with a nil error, so testing both
	// unconditionally would silence the notice on a page that shows only
	// beacon cards - exactly the page a customer with no collector has.
	if failed, err := allRequestedFailed(req, board); failed {
		data.Notice = s.unreadable(lang, "pano", siteID, from, to, err)
	}
	if req.Beacon && board.BeaconErr == nil {
		data.Automated = board.Beacon.AutomatedEvents
	}

	// Asked only when something came back empty, and only once for the
	// page however many cards need it - and only about sources this page
	// fetched, so a skipped summary does not buy a lookup nothing reads.
	presence := s.presence(ctx, req, board, siteID)

	// quietBeacon is the beacon cards that say "nothing in this period",
	// in page order - the one state where "when was the last event" is
	// the next question
	// (B3g): "bu dönemde hareket yok" is true of a quiet week and of a
	// snippet that stopped reporting yesterday, and the reader cannot
	// tell which.
	var quietBeacon []int
	for _, id := range shown.Cards {
		def, ok := cards[id]
		if !ok {
			// Unreachable: visibleCards drops unknown ids and logs them.
			// Kept because rendering a blank card is the worse failure.
			continue
		}
		view := cardView{
			ID:    id,
			Label: lang.T("pano.kart." + string(id) + ".baslik"),
			Help:  lang.T("pano.kart." + string(id) + ".aciklama"),
		}
		view.Empty = emptinessFor(def.Source, board, presence)
		if view.Empty == hasData {
			view.Value = def.Value(board, f)
			// Only on a card that has a number. Marking an empty card
			// as approximate would be labelling the absence of a
			// figure, which is not a quantity and has no margin.
			if def.Estimated != nil && def.Estimated(board) {
				view.Approx = true
				view.ApproxText = lang.Tf("pano.kart.yaklasik",
					f.Percent(board.Traffic.VisitorCountError, 2))
			}
			// The cards that can be estimates are the ones that count
			// addresses - a test derives that set - so the same condition
			// finds them here.
			if def.Estimated != nil && board.Traffic.AddressFormsMixed {
				view.MixedText = lang.T("pano.kart.karisik")
			}
		} else {
			view.EmptyText = lang.T("pano.bos." + string(view.Empty) + "." + string(def.Source))
			if view.Empty == nothingInRange && def.Source == sourceBeacon {
				quietBeacon = append(quietBeacon, len(data.Cards))
			}
		}
		data.Cards = append(data.Cards, view)
	}
	data.Sections = s.sections(lang, f, siteID, site, presence,
		s.collecting(ctx, s.collection(), siteID), days, shown.Breakdowns)
	data.Chart, data.ChartEmpty = s.chart(lang, f, req, site, presence, now, from, to)
	if data.ChartEmpty != hasData {
		data.ChartEmptyText = lang.T("pano.bos." + string(data.ChartEmpty) + "." + string(sourceBeacon))
		if data.ChartEmpty == neverInstalled {
			data.SnippetURL = settingsPath(siteID) + "#olcum-kodu"
		}
	}
	// Asked once for the page and only when a beacon card or the chart
	// says the period is empty - the state that costs a page nothing
	// else to draw, so the one extra call lands where it answers
	// something.
	//
	// And said once: on the chart when the chart is empty, since it is
	// the widest block and sits above the cards; otherwise on the first
	// quiet beacon card (a site that turned both charted cards off has
	// no chart). The first version put it on every quiet card and the
	// chart, and the screenshot showed the same date five times.
	if len(quietBeacon) > 0 || data.ChartEmpty == nothingInRange {
		if line := s.lastBeaconEvent(ctx, lang, f, siteID); line != "" {
			if data.ChartEmpty == nothingInRange {
				data.ChartEmptyText += " " + line
			} else {
				data.Cards[quietBeacon[0]].EmptyText += " " + line
			}
		}
	}

	if technical {
		data.Technical = true
		data.Scores, data.Crossover = s.technicalSections(lang, f, siteID, site.Technical, board, presence, days, from)
	}
	if shown.Empty() {
		// Somebody turned everything off. Said in a sentence rather than
		// left as a heading over blank space, which reads as a fault and
		// sends a customer to support for a setting.
		data.Notice = lang.T("pano.hicbiri")
	}
	return data
}

// sourcePresence records whether each source has ever written for a
// site, and whether the question could be answered at all.
type sourcePresence struct {
	known          bool
	traffic, bacon bool
}

// allRequestedFailed reports whether every summary this page asked for
// came back failed, and with which error.
//
// A page that asked for neither is not a failed page: it draws
// breakdowns and their own errors, which are carried per section.
func allRequestedFailed(req analytics.SiteRequest, board analytics.Dashboard) (bool, error) {
	var asked int
	var failed int
	var first error
	if req.Traffic {
		asked++
		if board.TrafficErr != nil {
			failed++
			first = board.TrafficErr
		}
	}
	if req.Beacon {
		asked++
		if board.BeaconErr != nil {
			failed++
			if first == nil {
				first = board.BeaconErr
			}
		}
	}
	return asked > 0 && asked == failed, first
}

// presence answers "has this source ever seen this site" - once, and
// only when something is empty.
func (s *Server) presence(ctx context.Context, req analytics.SiteRequest,
	board analytics.Dashboard, siteID string) sourcePresence {

	// A summary that was not fetched is zero with no error, which is
	// exactly what "installed and empty" looks like. Counting it as empty
	// would buy a KnownSites round trip for a source nothing on the page
	// reads - the one thing this whole setting exists to stop.
	trafficEmpty := req.Traffic && board.TrafficErr == nil && board.Traffic.Snapshots == 0
	beaconEmpty := req.Beacon && board.BeaconErr == nil &&
		board.Beacon.Pageviews == 0 && board.Beacon.Events == 0
	if !trafficEmpty && !beaconEmpty {
		return sourcePresence{}
	}

	traffic, beacon, err := s.Analytics.KnownSites(ctx, trafficEmpty, beaconEmpty)
	if err != nil {
		// Unknown rather than assumed. Telling somebody to install a
		// snippet they already have is worse than saying only that the
		// period is empty.
		s.logger().Warn("panel: listing known sites", "err", err)
		return sourcePresence{}
	}
	// A list that was not asked for reports "not seen", which is only
	// ever read for the source that was empty in the first place - the
	// caller decides emptiness per source and never consults the other.
	return sourcePresence{
		known:   true,
		traffic: slices.Contains(traffic, siteID),
		bacon:   slices.Contains(beacon, siteID),
	}
}

// emptinessFor decides what one card says instead of a number.
//
// The order is the order of what is actually known: a failure first,
// because a number that was never fetched is not zero; then whether the
// source has ever written, because that is a different fact from an
// empty period; and only then the period itself.
func emptinessFor(source cardSource, board analytics.Dashboard, seen sourcePresence) emptiness {
	var (
		err       error
		isEmpty   bool
		everWrote bool
	)
	switch source {
	case sourceBeacon:
		err = board.BeaconErr
		isEmpty = board.Beacon.Pageviews == 0 && board.Beacon.Events == 0
		everWrote = seen.bacon
	default:
		err = board.TrafficErr
		isEmpty = board.Traffic.Snapshots == 0
		everWrote = seen.traffic
	}

	switch {
	case errors.Is(err, analytics.ErrRefused):
		return refused
	case err != nil:
		return unreachable
	case !isEmpty:
		return hasData
	case seen.known && !everWrote:
		return neverInstalled
	default:
		return nothingInRange
	}
}

// rangeFrom reads the period from the query string.
//
// A closed set rather than an arbitrary number of days: this value ends
// up in a request to another service, and the honest bound is the list
// the page itself offers. Anything else takes the default rather than
// being an error - a mistyped URL should show the dashboard, not a
// refusal.
func (s *Server) rangeFrom(r *http.Request) int {
	raw := r.URL.Query().Get("gun")
	for _, days := range rangeDays {
		if raw == strconv.Itoa(days) {
			return days
		}
	}
	return defaultRangeDays
}

// wholeDays returns the range covering the last n whole local days,
// ending at the end of the day now falls in.
//
// Local rather than UTC, and whole days rather than "now minus n×24h",
// because sessions are counted inside the range: one that began before
// it is truncated at the boundary. A range that starts at 14:37 cuts
// every session running at 14:37 on that day, in both the period being
// shown and the one before it - so neighbouring periods cannot be added
// up and neither matches what the customer means by "yesterday".
//
// The boundaries come from ui.DayStart, not from a midnight: one day a
// year has none in several zones.
func wholeDays(now time.Time, days int) (from, to time.Time) {
	// The end of today rather than this instant: a person looking at
	// "today" wants today, and the API has nothing to report for the
	// hours that have not happened yet.
	return ui.DayStart(now, -(days - 1)), ui.DayStart(now, 1)
}

// siteName is what the customer calls this site, falling back to its id.
func (s *Server) siteName(ctx context.Context, access panel.Access, siteID string) string {
	if s.Store == nil {
		return siteID
	}
	value, err := s.Store.GetSetting(ctx, panel.KeySiteName, siteID)
	if err != nil {
		s.logger().Error("panel: reading site name", "err", err, "site", siteID)
		return siteID
	}
	if name, ok := value.(string); ok && name != "" {
		return name
	}
	return siteID
}

// sitePath is a site's dashboard URL.
func sitePath(siteID string) string {
	if siteID == "" {
		return ""
	}
	return MembersPathPrefix + url.PathEscape(siteID)
}

// pauseNotice says on the site's own page that its recording is paused
// (PLAN §4, #3), and until when.
//
// Here because this is where a quiet stretch would otherwise be read as
// a quiet week: the numbers under a pause are true and incomplete, and
// only this sentence says which.
//
// And it names any running writer that would not honour the pause. The
// setting is what somebody chose; whether it is in force is the
// services' to say, and a writer's heartbeat that reports rows written
// but carries no pause counter is a build from before the pause - it
// goes on recording. Said from the counters themselves rather than from
// a list of service names, so a writer this page has never heard of is
// still asked.
func (s *Server) pauseNotice(ctx context.Context, lang *ui.Language, siteID string, now time.Time) []ui.Notice {
	value, err := s.Store.GetSetting(ctx, panel.KeyCollectionPausedUntil, siteID)
	if err != nil {
		s.logger().Warn("panel: reading the recording pause", "err", err, "site", siteID)
		return nil
	}
	until, active := panel.UntilOf(value, now)
	if !active {
		return nil
	}
	f := ui.NewFormatter(lang, s.zone(ctx))
	body := lang.Tf("pano.duraklatildi", f.DateTime(until))

	beats, err := heartbeat.Read(ctx, s.Store.Pool())
	if err != nil {
		s.logger().Warn("panel: reading heartbeats for the recording pause", "err", err)
	}
	var unaware []string
	for _, b := range beats {
		if b.Stale(now, heartbeat.DefaultInterval) {
			continue
		}
		// Another site's collector writes nothing of this site's (W3).
		if b.Instance != "" && b.Instance != siteID {
			continue
		}
		_, writes := b.Counters[heartbeat.CounterWritten]
		_, honours := b.Counters[heartbeat.CounterPaused]
		if writes && !honours {
			name := b.Service
			if key := "saglik.servis." + b.Service; lang.Has(key) {
				name = lang.T(key)
			}
			unaware = append(unaware, name)
		}
	}
	if len(unaware) > 0 {
		sort.Strings(unaware)
		body += " " + lang.Tf("pano.duraklatildi_eski", strings.Join(unaware, ", "))
	}
	return []ui.Notice{{Level: ui.NoticeWarn, Body: body}}
}

// automatedNotice says how many events the figures leave out (W2).
//
// A number left out without a word is the dashboard telling a customer
// their traffic fell. The sentence names the count and that it is still
// there to look at; it is info, not a warning, because nothing is wrong
// with the deployment - this is the product doing its job.
func automatedNotice(lang *ui.Language, n int) []ui.Notice {
	if n <= 0 {
		return nil
	}
	f := ui.NewFormatter(lang, time.UTC)
	return []ui.Notice{{Level: ui.NoticeInfo, Body: lang.Tf("pano.otomatik_dislanan", f.Number(int64(n)))}}
}

// pastPausesNotice says which stretches of the chosen range went
// unrecorded because recording was paused.
//
// The part of a pause the banner above stops saying once the pause has
// ended, and the part that is read wrong: a stretch of nothing in the
// chart looks like a stretch without visitors, and a week later nobody
// remembers pressing anything. Only pauses that have ended - a running
// one has the banner. Information rather than a warning: nothing needs
// doing, the reader needs to know how the numbers were made.
func (s *Server) pastPausesNotice(ctx context.Context, lang *ui.Language, siteID string, from, to, now time.Time) []ui.Notice {
	spans, err := s.Store.RecordingPauses(ctx, siteID, from, to)
	if err != nil {
		s.logger().Warn("panel: reading past recording pauses", "err", err, "site", siteID)
		return nil
	}
	ended := endedPauses(spans, now)
	if len(ended) == 0 {
		return nil
	}
	f := ui.NewFormatter(lang, s.zone(ctx))
	return []ui.Notice{{Level: ui.NoticeInfo, Body: pastPausesText(lang, f, ended)}}
}

// shortestReportedPause is the shortest stretch the notice names: the
// services' settings poll, a minute by default (settings.DefaultInterval,
// held to it by a test).
//
// A pause lifted sooner may never have reached a writer - each hears of a
// change at its next poll - so "visits in those hours were not recorded"
// could be false, and it would be said all week about a press somebody
// undid at once. Nothing shorter shows in a chart either: its finest
// bucket is a quarter of an hour.
const shortestReportedPause = time.Minute

// endedPauses is what the notice names: stretches that have ended - a
// running one has the banner - and lasted at least shortestReportedPause.
func endedPauses(spans []panel.PauseSpan, now time.Time) []panel.PauseSpan {
	var out []panel.PauseSpan
	for _, span := range spans {
		if !span.Until.After(now) && span.Until.Sub(span.From) >= shortestReportedPause {
			out = append(out, span)
		}
	}
	return out
}

// shownPauses is how many stretches the notice names: the most recent.
// A range with more pauses than this is one somebody is already looking
// into, and the audit log has every one.
const shownPauses = 3

// pastPausesText names the most recent shownPauses stretches, oldest
// first, and counts the ones before them.
func pastPausesText(lang *ui.Language, f *ui.Formatter, spans []panel.PauseSpan) string {
	earlier := max(len(spans)-shownPauses, 0)
	parts := make([]string, 0, len(spans)-earlier)
	for _, span := range spans[earlier:] {
		parts = append(parts, lang.Tf("pano.duraklatma_araligi", f.DateTime(span.From), f.DateTime(span.Until)))
	}
	text := strings.Join(parts, ", ")
	if earlier > 0 {
		text += " " + lang.Tf("pano.duraklatma_oncesi", earlier)
	}
	return lang.Tf("pano.duraklatilmisti", text)
}

// lastBeaconEvent is the sentence naming when this site's snippet last
// reported, or nothing when that cannot be said.
//
// Nothing rather than a guess on failure, the rule presence follows: the
// card already says the period is empty, which is true, and a failed
// lookup must not turn it into "never reported". Nothing too when the
// answer is "never": nothingInRange means presence found the site's
// events, so a nil here is a race with retention or a failed read, and
// either way not a sentence worth adding.
func (s *Server) lastBeaconEvent(ctx context.Context, lang *ui.Language, f *ui.Formatter, siteID string) string {
	act, err := s.Analytics.BeaconActivity(ctx, siteID)
	if err != nil {
		s.logger().Warn("panel: reading the beacon's last event", "site", siteID, "err", err)
		return ""
	}
	if act.LastEvent == nil {
		return ""
	}
	return lang.Tf("pano.son_olay", f.SinceAt(*act.LastEvent, act.AsOf))
}
