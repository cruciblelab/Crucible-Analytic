package api

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"time"
)

// sessionTimeout is the gap between one visitor's events that starts a
// new session. Thirty minutes is the near-universal convention (GA,
// Matomo, Umami and Plausible all use it), and matching it is what makes
// this project's session numbers comparable to whatever the customer was
// using before.
//
// A constant rather than a query parameter on purpose: letting each
// caller pick would mean two panels, or two charts in one panel, quietly
// reporting different session counts for the same traffic.
const sessionTimeout = "30 minutes"

// beaconFilterCTE is the first CTE of every query in this file: it
// narrows beacon_events to one site, one time range, one bot population,
// and optionally one acquisition campaign.
//
// Every predicate is written against a bound parameter rather than
// string-built, so nothing about it depends on request text reaching the
// SQL. Reading the bots line: 'include' passes everything; otherwise the
// row is kept exactly when automatedEvent matches whether the caller
// asked for 'only'. Reading the campaign lines: an empty string means "no filter on this
// dimension", which is why an empty utm_source cannot be filtered *for* -
// see beaconParams.
//
// Parameter layout, fixed for every query in this file so that adding one
// never renumbers another:
//
//	$1 site   $2 from   $3 to   $4 bots
//	$5 utm_source   $6 utm_medium   $7 utm_campaign
//	$8 session timeout (only where sessionCTEs is appended)
//	then the query's own limit/offset/interval
const beaconFilterCTE = `
	WITH filtered AS (
	    SELECT *
	    FROM beacon_events
	    WHERE ` + beaconScope + `
	      AND ($4::text = 'include' OR ($4::text = 'only') = ` + automatedEvent + `)
	)`

// beaconScope is the site, range and campaign part of beaconFilterCTE,
// without the bots line: the population the bot filter divides.
const beaconScope = `site_id = $1 AND time >= $2 AND time < $3
	      AND ($5::text = '' OR utm_source = $5::text)
	      AND ($6::text = '' OR utm_medium = $6::text)
	      AND ($7::text = '' OR utm_campaign = $7::text)`

// automatedEvent is the one definition of an event the counts leave out
// (W2). Two things say so, and either is enough:
//
//   - is_bot_ua: the event's own User-Agent names a bot. The visitor's
//     claim, which only an honest bot makes.
//   - auto_reason: the server's verdict, never the payload's - the
//     collector in front of the site signed a score at or above the bot
//     cutoff onto the request, or a verdict header arrived that did not
//     hold (internal/verdict). Measured before this existed: 303 page
//     views from one curl were counted as people while the collector had
//     already scored the address 74.
//
// One expression, so the filter, the excluded count the dashboard prints
// and anything else that asks "automated?" cannot come to disagree.
const automatedEvent = `(is_bot_ua OR auto_reason IS NOT NULL)`

// sessionCTEs sessionizes `filtered` into `sessions`, one row per event
// tagged with which session of that visitor it belongs to. Appended to
// beaconFilterCTE by the queries that need sessions; $8 is the timeout.
//
// Sessions are derived here, at read time, rather than assigned when the
// event arrives. Assigning at ingest would require the beacon to hold
// per-visitor state whose cardinality an attacker controls - the same
// unbounded-key-space problem that keeps the collector from keying by
// (IP, path). Deriving costs a sort per query and keeps ingest a pure
// function of one request.
const sessionCTEs = `,
	marked AS (
	    SELECT visitor_id, time, event_type, path,
	           CASE WHEN lag(time) OVER w IS NULL
	                  OR time - lag(time) OVER w > $8::interval
	                THEN 1 ELSE 0 END AS starts
	    FROM filtered
	    WINDOW w AS (PARTITION BY visitor_id ORDER BY time)
	),
	sessions AS (
	    SELECT visitor_id, time, event_type, path,
	           sum(starts) OVER (PARTITION BY visitor_id ORDER BY time ROWS UNBOUNDED PRECEDING) AS session_seq
	    FROM marked
	)`

// BeaconSummary is the headline view of one site's client-side activity.
//
// Every figure here counts a different thing from the collector's
// Summary, and they are not interchangeable: Visitors counts people (as
// well as a cookieless daily hash can), while Summary.UniqueIPs counts
// addresses, which CGNAT and dynamic assignment make a poor proxy for
// people in both directions.
type BeaconSummary struct {
	SiteID string    `json:"site_id"`
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
	// Bots echoes the filter that produced these numbers, so a response
	// always carries enough to explain itself.
	Bots string `json:"bots"`

	Pageviews int `json:"pageviews"`
	// Events counts named custom events, not pageviews.
	Events int `json:"events"`
	// AutomatedEvents is every event in the range (and campaign) counted
	// as automated, whatever Bots says - the figures above leave them out
	// under the default filter, and a dashboard that left them out without
	// saying how many would answer "why did my traffic drop" with nothing
	// (W2).
	AutomatedEvents int `json:"automated_events"`
	Visitors        int `json:"visitors"`
	Sessions        int `json:"sessions"`

	// BouncedSessions is sessions with one pageview or fewer.
	BouncedSessions int `json:"bounced_sessions"`
	// BounceRate is BouncedSessions/Sessions, 0 when there are none.
	BounceRate float64 `json:"bounce_rate"`
	// PagesPerSession is Pageviews/Sessions, 0 when there are none.
	PagesPerSession float64 `json:"pages_per_session"`

	// AvgSessionSeconds is the mean gap between a session's first and
	// last recorded event.
	//
	// It systematically *underestimates* real reading time, and that is
	// inherent rather than a defect here: nothing tells a beacon when a
	// visitor stopped reading and closed the tab, so the last page of
	// every session contributes zero, and a session with a single event
	// has a duration of exactly zero. Every tool built this way has the
	// same floor. Read it alongside BounceRate, which explains most of
	// what drags it down.
	AvgSessionSeconds float64 `json:"avg_session_seconds"`
}

// BeaconSummary computes the headline client-side statistics for one
// site over [from, to).
//
// Sessions are counted within the range only: one that began before
// `from` is truncated at it and one still running at `to` is cut short,
// so a very narrow range inflates session counts and depresses
// durations. This is the standard behavior of range-scoped
// sessionization, and the reason a panel should prefer whole days.
func (s *Store) BeaconSummary(ctx context.Context, siteID string, from, to time.Time, bots BotFilter, campaign campaignFilter) (BeaconSummary, error) {
	out := BeaconSummary{SiteID: siteID, From: from, To: to, Bots: string(bots)}
	p := beaconParams{from: from, to: to, bots: bots, campaign: campaign}

	err := s.pool.QueryRow(ctx, beaconFilterCTE+sessionCTEs+`,
		per_session AS (
		    SELECT visitor_id, session_seq,
		           count(*) FILTER (WHERE event_type = 'pageview') AS pageviews,
		           max(time) - min(time) AS duration
		    FROM sessions
		    GROUP BY visitor_id, session_seq
		)
		SELECT
		    (SELECT count(*) FROM filtered WHERE event_type = 'pageview'),
		    (SELECT count(*) FROM filtered WHERE event_type = 'event'),
		    (SELECT count(DISTINCT visitor_id) FROM filtered),
		    (SELECT count(*) FROM per_session),
		    (SELECT count(*) FROM per_session WHERE pageviews <= 1),
		    (SELECT COALESCE(avg(extract(epoch FROM duration)), 0) FROM per_session),
		    (SELECT count(*) FROM beacon_events WHERE `+beaconScope+` AND `+automatedEvent+`)`,
		beaconArgs(siteID, p, sessionTimeout)...,
	).Scan(&out.Pageviews, &out.Events, &out.Visitors, &out.Sessions, &out.BouncedSessions, &out.AvgSessionSeconds,
		&out.AutomatedEvents)
	if err != nil {
		return BeaconSummary{}, fmt.Errorf("api: beacon summary: %w", err)
	}

	// Derived in Go rather than SQL: the zero-session case is a plain
	// guard here, where in SQL it would need a NULLIF whose intent is
	// much less obvious to the next reader.
	if out.Sessions > 0 {
		out.BounceRate = float64(out.BouncedSessions) / float64(out.Sessions)
		out.PagesPerSession = float64(out.Pageviews) / float64(out.Sessions)
	}
	return out, nil
}

// BeaconBucket is one time slice of client-side activity.
type BeaconBucket struct {
	Time      time.Time `json:"time"`
	Pageviews int       `json:"pageviews"`
	Visitors  int       `json:"visitors"`
	// Sessions counts sessions that *started* in this bucket. A session
	// spanning several buckets is counted once, in its first - the
	// alternative (counting it in every bucket it touches) would make the
	// column sum to more than the range's own session total.
	Sessions int `json:"sessions"`
}

// BeaconTimeseries buckets client-side activity over [from, to).
// interval must already have been validated by ParseInterval, and zone
// by ParseTimezone.
//
// zone is what makes a "day" the customer's day rather than UTC's. See
// ParseTimezone for the measurement that made it necessary.
func (s *Store) BeaconTimeseries(ctx context.Context, siteID string, from, to time.Time, interval, zone string, bots BotFilter, campaign campaignFilter) ([]BeaconBucket, error) {
	p := beaconParams{from: from, to: to, bots: bots, campaign: campaign}
	rows, err := s.pool.Query(ctx, beaconFilterCTE+sessionCTEs+`,
		session_starts AS (
		    SELECT min(time) AS started
		    FROM sessions
		    GROUP BY visitor_id, session_seq
		),
		per_bucket AS (
		    SELECT time_bucket($9::interval, time, $10::text) AS bucket,
		           count(*) FILTER (WHERE event_type = 'pageview') AS pageviews,
		           count(DISTINCT visitor_id) AS visitors
		    FROM filtered
		    GROUP BY bucket
		),
		per_bucket_sessions AS (
		    SELECT time_bucket($9::interval, started, $10::text) AS bucket, count(*) AS sessions
		    FROM session_starts
		    GROUP BY bucket
		)
		-- LEFT, not FULL: a session's first event is by definition in the
		-- same bucket as the session start, so per_bucket already has every
		-- bucket per_bucket_sessions could contribute.
		SELECT b.bucket, b.pageviews, b.visitors, COALESCE(sx.sessions, 0)
		FROM per_bucket b
		LEFT JOIN per_bucket_sessions sx USING (bucket)
		ORDER BY b.bucket`,
		beaconArgs(siteID, p, sessionTimeout, interval, zone)...,
	)
	if err != nil {
		return nil, fmt.Errorf("api: beacon timeseries: %w", err)
	}
	defer rows.Close()

	buckets := []BeaconBucket{}
	for rows.Next() {
		var b BeaconBucket
		if err := rows.Scan(&b.Time, &b.Pageviews, &b.Visitors, &b.Sessions); err != nil {
			return nil, fmt.Errorf("api: scan beacon bucket: %w", err)
		}
		buckets = append(buckets, b)
	}
	return buckets, rows.Err()
}

// BeaconGroupStat is one value's share of a site's client-side traffic.
type BeaconGroupStat struct {
	Key string `json:"key"`
	// Pageviews counts pageview events in this group; Visitors counts
	// distinct visitors with *any* event in it, so a group reached only
	// by custom events still reports the people who reached it.
	Pageviews int `json:"pageviews"`
	Visitors  int `json:"visitors"`
	// Empty marks the group of rows where the value was never determined
	// (an unrecognized browser, an unresolved country, a direct visit
	// with no referrer). Flagged rather than dropped, so the numbers
	// still add up to the site's total.
	Empty bool `json:"empty,omitempty"`
}

// breakdownExpr names a column this package groups beacon events by.
// Deliberately a closed set of package constants: the value is
// interpolated into SQL by beaconBreakdown, and that is only safe
// because no caller can supply one.
type breakdownExpr string

const (
	byPath         breakdownExpr = "path"
	byTitle        breakdownExpr = "title"
	byReferrerHost breakdownExpr = "referrer_host"
	byBrowser      breakdownExpr = "browser"
	byOS           breakdownExpr = "os"
	byDevice       breakdownExpr = "device"
	byLanguage     breakdownExpr = "language"

	// The campaign dimensions. Each is groupable on its own, which is
	// the entire reason they are columns rather than pieces of the
	// stored query string: grouping by that string answers "which exact
	// campaign link performed best" and cannot answer "how much did
	// Instagram bring in total", because one source spread over five
	// campaigns appears as five unrelated rows.
	byUTMSource   breakdownExpr = "utm_source"
	byUTMMedium   breakdownExpr = "utm_medium"
	byUTMCampaign breakdownExpr = "utm_campaign"
	byUTMTerm     breakdownExpr = "utm_term"
	byUTMContent  breakdownExpr = "utm_content"
	byRef         breakdownExpr = "ref"
	// byClickSource groups paid clicks by ad network. The click
	// identifier itself is deliberately not a breakdown dimension: it is
	// unique per click, so grouping by it yields one row per visit.
	byClickSource breakdownExpr = "click_source"
)

// valid refuses anything that is not one of the constants above.
//
// The unexported type already stops another package constructing a
// value, but it does nothing about breakdownExpr(userInput) written
// inside this one - and this expression is interpolated into SQL,
// because Postgres has no placeholder for an identifier.
//
// Added during the H5 audit, which found the same pattern defended two
// different ways in the same package: countDistinct in store_extra.go
// had both the closed type and a switch, while this path had only the
// type. Two standards for one hazard is how the weaker one survives a
// review - so the stronger one became what both used.
//
// That neighbour is gone (O4a removed the query, and with it the
// interpolation), so this is now the only place in the package that
// names a column inside SQL. Which makes the pair below the whole of
// the defence rather than half of a convention: a closed type no other
// package can construct, and a switch that refuses a value somebody
// adds to the type without thinking about this line.
func (e breakdownExpr) valid() error {
	switch e {
	case byPath, byTitle, byReferrerHost, byBrowser, byOS, byDevice, byLanguage,
		byUTMSource, byUTMMedium, byUTMCampaign, byUTMTerm, byUTMContent,
		byRef, byClickSource:
		return nil
	}
	return fmt.Errorf("api: %q is not a beacon breakdown column", e)
}

// beaconBreakdown groups the filtered events by one column, busiest
// first, and returns the total number of distinct groups for paging.
//
// expr reaches the SQL through fmt.Sprintf, because Postgres has no
// placeholder for an identifier. Two things stand between that and
// CWE-89: the type, which no other package can construct a value of, and
// valid() above, which refuses anything this package builds by mistake.
// # Why the total is a window function and not a second query
//
// It used to be `count(DISTINCT expr)` in its own statement, which read
// the whole window a second time to learn a number the grouping pass
// already had. Measured on 2.000.000 events over 90 days (O4d's
// ca_beacon): the two passes cost about the same, so the second one was
// roughly half the endpoint. All fifteen breakdowns share this function,
// so all fifteen were paying it.
//
// `count(*) OVER ()` runs after GROUP BY and before LIMIT, which makes
// it the count of groups the query would have returned unpaginated -
// the same number, from the pass that is already reading the rows. It is
// the shape pageTotal documents on the collector side; the reasoning
// about a total that can disagree with its own page is there.
func (s *Store) beaconBreakdown(ctx context.Context, siteID string, expr breakdownExpr, p beaconParams) ([]BeaconGroupStat, int, error) {
	if err := expr.valid(); err != nil {
		return nil, 0, err
	}

	rows, err := s.pool.Query(ctx, beaconFilterCTE+fmt.Sprintf(`
		SELECT %s,
		       count(*) FILTER (WHERE event_type = 'pageview') AS pageviews,
		       count(DISTINCT visitor_id) AS visitors,
		       `+pageTotal+`
		FROM filtered
		GROUP BY 1
		-- The trailing key is a tie-break, without which two pages with
		-- equal counts could swap places between page 1 and page 2 of the
		-- same paginated walk and be shown twice or not at all.
		ORDER BY pageviews DESC, visitors DESC, 1
		LIMIT $8 OFFSET $9`, expr),
		beaconArgs(siteID, p, p.limit, p.offset)...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("api: beacon breakdown by %s: %w", expr, err)
	}
	defer rows.Close()

	return scanBeaconGroupPage(rows)
}

// scanBeaconGroupPage reads a breakdown's three columns plus the window
// count each row carries, and returns it once.
//
// The total arrives on every row because that is what a window function
// is; an empty page therefore carries no total, and zero is the right
// answer there - a window with no groups has none to page through.
func scanBeaconGroupPage(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]BeaconGroupStat, int, error) {
	stats := []BeaconGroupStat{}
	total := 0
	for rows.Next() {
		var stat BeaconGroupStat
		if err := rows.Scan(&stat.Key, &stat.Pageviews, &stat.Visitors, &total); err != nil {
			return nil, 0, fmt.Errorf("api: scan beacon group stat: %w", err)
		}
		stat.Empty = stat.Key == ""
		stats = append(stats, stat)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return stats, total, nil
}

// BeaconTitles breaks client-side traffic down by page title.
//
// A separate dimension from path rather than a nicety: a shop owner
// recognizes "Kadın Spor Ayakkabı" and does not recognize
// "/c/1042?v=3", and one page can carry several paths (paginated,
// parameterized) that all mean the same thing to them.
func (s *Store) BeaconTitles(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byTitle, p)
}

// BeaconUTMSources breaks traffic down by utm_source alone.
func (s *Store) BeaconUTMSources(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byUTMSource, p)
}

// BeaconUTMMediums breaks traffic down by utm_medium alone.
func (s *Store) BeaconUTMMediums(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byUTMMedium, p)
}

// BeaconUTMCampaigns breaks traffic down by utm_campaign alone.
func (s *Store) BeaconUTMCampaigns(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byUTMCampaign, p)
}

// BeaconUTMTerms breaks traffic down by utm_term alone.
func (s *Store) BeaconUTMTerms(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byUTMTerm, p)
}

// BeaconUTMContents breaks traffic down by utm_content alone.
func (s *Store) BeaconUTMContents(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byUTMContent, p)
}

// BeaconRefs breaks traffic down by the informal `ref` parameter.
func (s *Store) BeaconRefs(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byRef, p)
}

// BeaconClickSources breaks paid traffic down by ad network.
func (s *Store) BeaconClickSources(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byClickSource, p)
}

// BeaconPages breaks client-side traffic down by path.
func (s *Store) BeaconPages(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byPath, p)
}

// BeaconReferrers breaks client-side traffic down by referring host.
// Same-origin referrers never reach the database - the snippet drops
// them in the browser - so the empty group here is genuinely "direct or
// unknown", not "internal navigation".
func (s *Store) BeaconReferrers(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byReferrerHost, p)
}

// BeaconBrowsers breaks client-side traffic down by browser.
func (s *Store) BeaconBrowsers(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byBrowser, p)
}

// BeaconOperatingSystems breaks client-side traffic down by OS.
func (s *Store) BeaconOperatingSystems(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byOS, p)
}

// BeaconDevices breaks client-side traffic down by device form factor.
func (s *Store) BeaconDevices(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byDevice, p)
}

// BeaconLanguages breaks client-side traffic down by browser language.
func (s *Store) BeaconLanguages(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	return s.beaconBreakdown(ctx, siteID, byLanguage, p)
}

// CampaignStat is one marketing campaign's share of traffic.
type CampaignStat struct {
	// Key is the stored, normalized campaign query string, e.g.
	// "utm_medium=email&utm_source=newsletter".
	Key string `json:"key"`
	// Params is Key decoded into its individual parameters, so a panel
	// can group by utm_source alone without re-implementing query
	// parsing. Decoding happens here rather than in SQL because
	// percent-encoding is a Go-standard-library problem and an
	// error-prone hand-rolled one in PostgreSQL.
	Params    map[string]string `json:"params"`
	Pageviews int               `json:"pageviews"`
	Visitors  int               `json:"visitors"`
}

// BeaconCampaigns breaks traffic down by the campaign parameters that
// brought it in. Only events that carried at least one campaign
// parameter are counted - the vast majority of traffic has none, and
// including it would bury every real campaign under one enormous empty
// row.
func (s *Store) BeaconCampaigns(ctx context.Context, siteID string, p beaconParams) ([]CampaignStat, int, error) {
	var total int
	err := s.pool.QueryRow(ctx, beaconFilterCTE+`
		SELECT count(DISTINCT query) FROM filtered WHERE query <> ''`,
		beaconArgs(siteID, p)...,
	).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("api: beacon campaigns total: %w", err)
	}

	rows, err := s.pool.Query(ctx, beaconFilterCTE+`
		SELECT query,
		       count(*) FILTER (WHERE event_type = 'pageview') AS pageviews,
		       count(DISTINCT visitor_id) AS visitors
		FROM filtered
		WHERE query <> ''
		GROUP BY query
		ORDER BY pageviews DESC, visitors DESC, query
		LIMIT $8 OFFSET $9`,
		beaconArgs(siteID, p, p.limit, p.offset)...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("api: beacon campaigns: %w", err)
	}
	defer rows.Close()

	stats := []CampaignStat{}
	for rows.Next() {
		var stat CampaignStat
		if err := rows.Scan(&stat.Key, &stat.Pageviews, &stat.Visitors); err != nil {
			return nil, 0, fmt.Errorf("api: scan campaign stat: %w", err)
		}
		stat.Params = decodeCampaign(stat.Key)
		stats = append(stats, stat)
	}
	return stats, total, rows.Err()
}

// decodeCampaign parses a stored campaign string into its parameters. A
// value that somehow fails to parse yields an empty map rather than an
// error: the counts are still correct and worth returning, and the raw
// Key is right there for the caller to inspect.
func decodeCampaign(raw string) map[string]string {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return map[string]string{}
	}
	params := make(map[string]string, len(values))
	for key := range values {
		params[key] = values.Get(key)
	}
	return params
}

// EventStat is one named custom event's frequency.
type EventStat struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	// Visitors is how many distinct people raised it, which separates
	// "300 clicks from one person" from "300 people clicked once".
	Visitors int `json:"visitors"`
}

// BeaconEvents lists named custom events, most frequent first.
func (s *Store) BeaconEvents(ctx context.Context, siteID string, p beaconParams) ([]EventStat, int, error) {
	var total int
	err := s.pool.QueryRow(ctx, beaconFilterCTE+`
		SELECT count(DISTINCT event_name) FROM filtered WHERE event_type = 'event'`,
		beaconArgs(siteID, p)...,
	).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("api: beacon events total: %w", err)
	}

	rows, err := s.pool.Query(ctx, beaconFilterCTE+`
		SELECT event_name, count(*), count(DISTINCT visitor_id)
		FROM filtered
		WHERE event_type = 'event'
		GROUP BY event_name
		ORDER BY count(*) DESC, event_name
		LIMIT $8 OFFSET $9`,
		beaconArgs(siteID, p, p.limit, p.offset)...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("api: beacon events: %w", err)
	}
	defer rows.Close()

	stats := []EventStat{}
	for rows.Next() {
		var stat EventStat
		if err := rows.Scan(&stat.Name, &stat.Count, &stat.Visitors); err != nil {
			return nil, 0, fmt.Errorf("api: scan event stat: %w", err)
		}
		stats = append(stats, stat)
	}
	return stats, total, rows.Err()
}

// SessionPathStat is one path's role as a session boundary.
type SessionPathStat struct {
	Path string `json:"path"`
	// Sessions is how many sessions began (or ended) on this path, not
	// how many pageviews it received.
	Sessions int `json:"sessions"`
	Visitors int `json:"visitors"`
}

// BeaconEntryPages ranks the pages sessions began on - the landing pages
// that acquisition actually lands on, which is a different and usually
// more actionable list than the most-viewed pages.
func (s *Store) BeaconEntryPages(ctx context.Context, siteID string, p beaconParams) ([]SessionPathStat, int, error) {
	return s.sessionBoundaryPages(ctx, siteID, p, true)
}

// BeaconExitPages ranks the pages sessions ended on.
//
// "Ended on" means "was the last page with a recorded event", which is
// an honest definition but a narrower one than it sounds: the beacon
// cannot tell a visitor who left from one who is still reading, so the
// final page of every session in progress at `to` lands here too.
func (s *Store) BeaconExitPages(ctx context.Context, siteID string, p beaconParams) ([]SessionPathStat, int, error) {
	return s.sessionBoundaryPages(ctx, siteID, p, false)
}

// sessionBoundaryPages is BeaconEntryPages and BeaconExitPages, which
// differ only in which end of each session they take.
func (s *Store) sessionBoundaryPages(ctx context.Context, siteID string, p beaconParams, entry bool) ([]SessionPathStat, int, error) {
	// DISTINCT ON keeps the first row per session under the given
	// ordering, so flipping the time direction flips entry to exit.
	direction := "DESC"
	if entry {
		direction = "ASC"
	}

	// One pass. The total is the number of boundary paths - the groups a
	// caller pages through - counted by pageTotal on the pass that builds
	// them. It used to be a second statement, count(DISTINCT path) over
	// the same CTEs, and here that cost more than anywhere else: the
	// CTEs are sessionCTEs, two window functions partitioned by visitor,
	// so the second statement re-sorted the whole window by visitor to
	// learn a number the first already had (PLAN §O4f). path is NOT
	// NULL, so the two definitions count the same thing.
	boundary := fmt.Sprintf(`,
		boundary AS (
		    SELECT DISTINCT ON (visitor_id, session_seq) visitor_id, path
		    FROM sessions
		    WHERE event_type = 'pageview'
		    ORDER BY visitor_id, session_seq, time %s
		)`, direction)

	rows, err := s.pool.Query(ctx, beaconFilterCTE+sessionCTEs+boundary+`
		SELECT path, count(*), count(DISTINCT visitor_id), `+pageTotal+`
		FROM boundary
		GROUP BY path
		ORDER BY count(*) DESC, path
		LIMIT $9 OFFSET $10`,
		beaconArgs(siteID, p, sessionTimeout, p.limit, p.offset)...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("api: beacon boundary pages: %w", err)
	}
	defer rows.Close()

	// The total rides on every row, so a page past the end carries none
	// and reports zero - the same answer every pageTotal breakdown gives.
	stats := []SessionPathStat{}
	total := 0
	for rows.Next() {
		var stat SessionPathStat
		if err := rows.Scan(&stat.Path, &stat.Sessions, &stat.Visitors, &total); err != nil {
			return nil, 0, fmt.Errorf("api: scan session path stat: %w", err)
		}
		stats = append(stats, stat)
	}
	return stats, total, rows.Err()
}

// BeaconCountries breaks client-side traffic down by country.
//
// The country is taken from the beacon's own column when it has one, and
// otherwise recovered from traffic_snapshots for the same IP. That
// fallback is the normal path, not an edge case: the recommended
// deployment leaves the beacon's own geo lookup off precisely because
// the collector on the same host already resolves every IP it sees, and
// without this join that recommended configuration would return one
// large empty group.
func (s *Store) BeaconCountries(ctx context.Context, siteID string, p beaconParams) ([]BeaconGroupStat, int, error) {
	// One representative country per IP, most recent first - the same
	// "effectively constant per IP" reasoning TopIPs documents.
	//
	// # Why this asks per address instead of resolving them all
	//
	// It used to be one DISTINCT ON (ip) over every snapshot in the
	// range. That is a question about addresses asked of a table stored
	// by time, so it read the whole range: measured on 12 million rows
	// over 90 days, 28,70 s cold, for a breakdown whose page gives up
	// after 8. And it ran twice, once for the total and once for the
	// page.
	//
	// The addresses that matter are only the ones the beacon heard, and
	// traffic_snapshots is indexed on (ip, time DESC). So the shape that
	// fits is a probe per address rather than a pass over the range:
	// 15.824 probes instead of 10,6 million rows, 1,79 s instead of
	// 28,70. Restricting the old DISTINCT ON to the same addresses was
	// measured too and is not the same thing - PostgreSQL still chose a
	// hash semi-join over the whole table, 7,65 s.
	//
	// The answer is unchanged: still the most recent non-empty country
	// for that address inside the requested range. LATERAL with LIMIT 1
	// says that directly, which is why the planner can use the index.
	// # Why the probe set is the addresses with no country, not all of them
	//
	// resolved below prefers the beacon's own country and falls back to
	// this one, so an address whose rows already carry a country is
	// probed for an answer that is then discarded. Narrowing to the rows
	// that have none keeps the answer identical - an address with some
	// rows empty and some filled still appears here, because the
	// condition is on rows, not on addresses - and removes the probes
	// that cannot change anything.
	//
	// What that saves depends on the deployment, and both ends were
	// measured (O4d's ca_beacon, 250.000 addresses, 90 days): with the
	// beacon's own geo lookup on, every probe was waste; with it off -
	// the recommended deployment, where this join is the normal path -
	// the set is unchanged and this costs nothing.
	//
	// # Why the compressed chunks are read the other way
	//
	// A compressed chunk has no (ip, time DESC) index, so a probe into it
	// unpacks the chunk - once per address. Measured on a month of 3,6
	// million rows whose first three weeks were compressed: the probes had
	// not finished after 55 seconds, and the breakdown never drew. So the
	// chunks that still have the index are probed, and the addresses they
	// did not answer are looked up in one pass over the older ones: 0,75 s
	// for the same rows and the same answer.
	//
	// $10 is where the compressed part ends. It decides how a row is read
	// and never whether it is, so the answer does not depend on it: the
	// probe takes everything from $10 on, the pass everything before, and
	// what the probe found is always the more recent of the two. Where
	// nothing is compressed it is the epoch and every address is probed.
	const geoCTE = `,
		beacon_ips AS (
		    SELECT DISTINCT ip FROM filtered WHERE ip IS NOT NULL AND country = ''
		),
		probed AS MATERIALIZED (
		    SELECT b.ip, g.country
		    FROM beacon_ips b
		    LEFT JOIN LATERAL (
		        SELECT t.country
		        FROM traffic_snapshots t
		        WHERE t.ip = b.ip AND t.site_id = $1
		          AND t.time >= greatest($2, $10) AND t.time < $3 AND t.country <> ''
		        ORDER BY t.time DESC
		        LIMIT 1
		    ) g ON true
		),
		older AS (
		    SELECT DISTINCT ON (ip) ip, country
		    FROM (
		        SELECT t.ip, t.country, max(t.time) AS last_seen
		        FROM traffic_snapshots t
		        WHERE t.site_id = $1
		          AND t.time >= $2 AND t.time < least($3, $10) AND t.country <> ''
		          AND t.ip IN (SELECT ip FROM probed WHERE country IS NULL)
		        GROUP BY t.ip, t.country
		    ) seen
		    ORDER BY ip, last_seen DESC
		),
		resolved AS (
		    SELECT COALESCE(NULLIF(f.country, ''), p.country, o.country, '') AS country,
		           f.event_type, f.visitor_id
		    FROM filtered f
		    LEFT JOIN probed p ON p.ip = f.ip
		    LEFT JOIN older o ON o.ip = f.ip
		)`

	var compressedUntil time.Time
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(max(range_end), 'epoch')
		FROM timescaledb_information.chunks
		WHERE hypertable_schema = 'public' AND hypertable_name = 'traffic_snapshots'
		  AND is_compressed`).Scan(&compressedUntil); err != nil {
		return nil, 0, fmt.Errorf("api: beacon countries: where compression ends: %w", err)
	}

	// One pass, for the reason beaconBreakdown gives - and it weighs more
	// here, because the pass this used to run twice included the probe
	// per address.
	rows, err := s.pool.Query(ctx, beaconFilterCTE+geoCTE+`
		SELECT country,
		       count(*) FILTER (WHERE event_type = 'pageview') AS pageviews,
		       count(DISTINCT visitor_id) AS visitors,
		       `+pageTotal+`
		FROM resolved
		GROUP BY country
		ORDER BY pageviews DESC, visitors DESC, country
		LIMIT $8 OFFSET $9`,
		beaconArgs(siteID, p, p.limit, p.offset, compressedUntil)...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("api: beacon countries: %w", err)
	}
	defer rows.Close()

	return scanBeaconGroupPage(rows)
}

// BeaconEvent is one raw stored event, for export or for checking where
// an aggregate came from.
type BeaconEvent struct {
	Time      time.Time `json:"time"`
	VisitorID string    `json:"visitor_id"`
	EventType string    `json:"event_type"`
	EventName string    `json:"event_name,omitempty"`

	Path  string `json:"path"`
	Query string `json:"query,omitempty"`
	Title string `json:"title,omitempty"`

	ReferrerHost string `json:"referrer_host,omitempty"`
	ReferrerPath string `json:"referrer_path,omitempty"`

	IP      string `json:"ip"`
	Browser string `json:"browser,omitempty"`
	OS      string `json:"os,omitempty"`
	Device  string `json:"device,omitempty"`
	IsBotUA bool   `json:"is_bot_ua"`
	// AutoReason is why the server counted the event as automated beyond
	// its User-Agent ("collector", "tampered"); absent when nothing did.
	AutoReason string `json:"auto_reason,omitempty"`

	ScreenW  int    `json:"screen_w,omitempty"`
	ScreenH  int    `json:"screen_h,omitempty"`
	Language string `json:"language,omitempty"`

	Country string `json:"country,omitempty"`
	ASN     int    `json:"asn,omitempty"`
	ASNOrg  string `json:"asn_org,omitempty"`
}

// BeaconRaw returns stored events newest first, paginated.
func (s *Store) BeaconRaw(ctx context.Context, siteID string, p beaconParams) ([]BeaconEvent, int, error) {
	var total int
	err := s.pool.QueryRow(ctx, beaconFilterCTE+`SELECT count(*) FROM filtered`,
		beaconArgs(siteID, p)...,
	).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("api: beacon raw total: %w", err)
	}

	rows, err := s.pool.Query(ctx, beaconFilterCTE+`
		SELECT time, visitor_id, event_type, event_name, path, query, title,
		       referrer_host, referrer_path, ip, browser, os, device, is_bot_ua,
		       COALESCE(auto_reason, ''),
		       screen_w, screen_h, language, country, asn, asn_org
		FROM filtered
		-- visitor_id breaks ties within one flush of simultaneous events,
		-- so paging through an export can't show a row twice.
		ORDER BY time DESC, visitor_id
		LIMIT $8 OFFSET $9`,
		beaconArgs(siteID, p, p.limit, p.offset)...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("api: beacon raw: %w", err)
	}
	defer rows.Close()

	events := []BeaconEvent{}
	for rows.Next() {
		var (
			e  BeaconEvent
			ip netip.Addr
		)
		if err := rows.Scan(&e.Time, &e.VisitorID, &e.EventType, &e.EventName, &e.Path, &e.Query, &e.Title,
			&e.ReferrerHost, &e.ReferrerPath, &ip, &e.Browser, &e.OS, &e.Device, &e.IsBotUA,
			&e.AutoReason,
			&e.ScreenW, &e.ScreenH, &e.Language, &e.Country, &e.ASN, &e.ASNOrg); err != nil {
			return nil, 0, fmt.Errorf("api: scan beacon event: %w", err)
		}
		e.IP = ip.String()
		events = append(events, e)
	}
	return events, total, rows.Err()
}

// BeaconActivity is when one site last sent anything, and how much in
// the last hour (B3g, catalog #29).
//
// The question it answers is "did it stop, and when": a dashboard whose
// range holds nothing can say whether the period is quiet or the
// snippet stopped reporting yesterday, and the health page can show it
// per site without anybody opening a range picker.
type BeaconActivity struct {
	SiteID string `json:"site_id"`
	// LastEvent is the newest event's time, null for a site that has
	// never sent one. A pointer rather than a zero time: "never" is an
	// answer, and 0001-01-01 is a date somebody would format.
	LastEvent *time.Time `json:"last_event"`
	// LastHour counts events in the hour before AsOf.
	LastHour int64 `json:"last_hour"`
	// AsOf is the database's clock when the two were read, so a reader
	// computes "how long ago" against the clock that wrote the events
	// rather than its own (the B3e lesson: two machines, two clocks).
	AsOf time.Time `json:"as_of"`
}

// BeaconActivity reads one site's newest event and its last hour.
//
// # Why two probes and not one GROUP BY
//
// Measured on 2,040,050 events over 90 days with the product's own
// compression (12 of 14 chunks compressed, B3g's ca_b3g): one probe per
// site is 15-21 ms warm whether the site is the busiest, one that
// stopped 40 days ago, or one that never sent anything, because
// ORDER BY time DESC LIMIT 1 walks the chunks newest first and stops at
// the first that holds the site - and a compressed chunk answers that
// from its (site_id, time range) index without decompressing (39 buffers
// for the stopped site). The GROUP BY shape reads every row of the
// sites asked about: 107-124 ms on the same data, growing with the
// table. The ORDER BY is what makes the probe stop early, so it is the
// query's one load-bearing clause.
func (s *Store) BeaconActivity(ctx context.Context, siteID string) (BeaconActivity, error) {
	out := BeaconActivity{SiteID: siteID}
	err := s.pool.QueryRow(ctx, `
		SELECT (SELECT time FROM beacon_events
		         WHERE site_id = $1 ORDER BY time DESC LIMIT 1),
		       (SELECT count(*) FROM beacon_events
		         WHERE site_id = $1 AND time >= now() - interval '1 hour'),
		       now()`, siteID).Scan(&out.LastEvent, &out.LastHour, &out.AsOf)
	if err != nil {
		return BeaconActivity{}, fmt.Errorf("api: beacon activity: %w", err)
	}
	return out, nil
}

// BeaconSites returns every site ID present in beacon_events. Separate
// from Sites, which reads traffic_snapshots: a site can have one source
// running and not the other, so answering "which sites have beacon data"
// from the collector's table would be a guess.
func (s *Store) BeaconSites(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT site_id FROM beacon_events WHERE site_id <> '' ORDER BY site_id`)
	if err != nil {
		return nil, fmt.Errorf("api: query beacon sites: %w", err)
	}
	defer rows.Close()

	sites := []string{}
	for rows.Next() {
		var site string
		if err := rows.Scan(&site); err != nil {
			return nil, fmt.Errorf("api: scan beacon site: %w", err)
		}
		sites = append(sites, site)
	}
	return sites, rows.Err()
}
