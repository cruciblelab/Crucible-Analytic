package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// The views that are not breakdowns.
//
// D3's other three: the score histogram, the cross-source summary, and
// the two address lists behind it. None of them is a grouped list of
// key-and-count, so none goes through breakdown.go's registry - forcing
// them into Row{Key, Count, Visitors} would throw away most of what they
// carry. What they share with the breakdowns is only that a panel asks
// for them and a failure of one is not a failure of the page.

// ScoreBand is one ten-point band of the bot-score histogram.
//
// All ten always arrive, empty ones included, because the API builds the
// range rather than returning only the bands that have rows. A histogram
// that silently omits its empty bands is a histogram with a different
// shape from the data.
type ScoreBand struct {
	Min       int
	Max       int
	Addresses int
}

// ScoreDistribution is the histogram plus whether fetching it worked.
type ScoreDistribution struct {
	Bands []ScoreBand
	Err   error
}

// Total is how many addresses the histogram covers.
func (s ScoreDistribution) Total() int {
	var n int
	for _, b := range s.Bands {
		n += b.Addresses
	}
	return n
}

// CoverageBand is one score band's JavaScript coverage.
type CoverageBand struct {
	Min       int
	Max       int
	Addresses int
	RanJS     int
}

// Crossover is what the collector saw against what the beacon heard.
//
// This is the measurement the product exists to make: a conventional
// analytics tool only ever sees the addresses that ran its JavaScript, so
// it cannot report the size of the population it is missing. This can.
type Crossover struct {
	Seen   int
	RanJS  int
	Silent int
	// Coverage is RanJS/Seen, and 0 when nothing was seen - which is not
	// the same as 0% coverage, so a caller must check Seen first.
	Coverage float64
	// BeaconOnly counts addresses the beacon heard and the collector
	// never saw. In a correct deployment it is zero, because a browser
	// that loaded the page necessarily connected through the collector
	// first. Non-zero is a configuration signal rather than a
	// measurement, and the panel says so rather than drawing it as a
	// number beside the others.
	BeaconOnly int
	Bands      []CoverageBand
	// Keys is how this window's addresses are keyed, which decides
	// whether the numbers above can be compared at all - see KeySpaces.
	Keys KeySpaces
	// Compared is which part of the window the numbers above cover.
	Compared Comparison
	Err      error
}

// Comparison is the part of a window in which both sources were running.
//
// Every field is nil from an API older than this panel, which then draws
// what it always drew.
type Comparison struct {
	// From is where the comparison starts, nil when one source wrote
	// nothing in the window.
	From *time.Time `json:"compared_from"`
	// CollectorFirstSeen and BeaconFirstSeen are each source's first row
	// inside the window.
	CollectorFirstSeen *time.Time `json:"collector_first_seen"`
	BeaconFirstSeen    *time.Time `json:"beacon_first_seen"`
	// BeaconEverSeen is false for a site whose snippet never wrote a row.
	BeaconEverSeen *bool `json:"beacon_ever_seen"`
}

// SnippetMissing reports that the beacon never wrote for the site, so
// that no coverage was measured. An API that does not say is not a no.
func (c Comparison) SnippetMissing() bool {
	return c.BeaconEverSeen != nil && !*c.BeaconEverSeen
}

// KeySpaces is each source's join keys counted by which kind they are.
//
// # What this is for
//
// The join keys on the sharpest form of the address a row has: the
// keyed token in full mode, the masked network otherwise. The two never
// compare equal, so a row written in one mode never joins a row written
// in the other. Correct - nothing can say whether they are the same
// visitor - and not free: a window holding both kinds reports coverage
// lower than the site's really was, by an amount nothing can compute,
// because the addresses that would answer it were never stored.
//
// So the page says so instead of drawing a smaller number without
// explanation, which is the habit this panel keeps everywhere else too.
type KeySpaces struct {
	CollectorTokenised   int
	CollectorNetworkOnly int
	BeaconTokenised      int
	BeaconNetworkOnly    int
}

// SpansAModeChange reports that one source holds both kinds of key, so
// privacy.ip_storage changed inside this window.
//
// Derived from the data rather than from a record of the change, and
// that is the better question by two measures: it is about the effect
// still being in force rather than the event having happened, and it
// stops being true by itself, the day retention drops the last row on
// the older side of the seam. Nothing has to remember to withdraw it.
func (k KeySpaces) SpansAModeChange() bool {
	return (k.CollectorTokenised > 0 && k.CollectorNetworkOnly > 0) ||
		(k.BeaconTokenised > 0 && k.BeaconNetworkOnly > 0)
}

// SourcesDisagree reports that each source is keyed one way and not the
// same way - the two writers are in different modes right now.
//
// A different situation from the one above and a different thing to do
// about it: not a seam in time that ends by itself, but a live
// misconfiguration whose symptom is that coverage reads 0% and every
// beacon address lands in BeaconOnly. That number's explanation on this
// page is "the collector is probably not in the path", which is the
// right guess when the modes agree and the wrong one here - so the two
// are told apart before either is shown.
//
// Both sources must have rows for the claim to mean anything: with one
// side empty there is nothing to disagree with, and a page saying "your
// writers are in different modes" about a site whose beacon has not
// been installed yet would be inventing a fault.
func (k KeySpaces) SourcesDisagree() bool {
	collector, beacon := k.CollectorTokenised+k.CollectorNetworkOnly,
		k.BeaconTokenised+k.BeaconNetworkOnly
	if collector == 0 || beacon == 0 || k.SpansAModeChange() {
		return false
	}
	return (k.CollectorTokenised > 0) != (k.BeaconTokenised > 0)
}

// AddressRow is one address in the silent or JS-bot lists.
//
// The address here is whatever the deployment stores, which is never a
// whole one: privacy.ip_storage keeps a masked network, plus a keyed
// token in full mode. So this field cannot carry an individual's address
// even when a page draws it - see internal/privacy.
type AddressRow struct {
	Address   string
	PeakScore int
	Rate      float64
	Country   string
	ASN       int
	ASNName   string
	JA4       string
	JA4Label  string
	// JA4Count is how many distinct fingerprints the collector saw from
	// this address in range. An address is not a client - a masked row is
	// a /24 - so JA4 above is a representative, chosen to be the one that
	// set the known-bot flag. The page says how many there were rather
	// than drawing one as though it were the only one.
	JA4Count int
	// Browser and OS are set only in the JS-bot list, where the beacon
	// heard a User-Agent. Silent addresses ran no JavaScript, so nothing
	// ever reported one.
	Browser string
	OS      string
	// BotUA marks a User-Agent that identified itself as automation,
	// which is a different claim from a high score: one is what the
	// client says about itself, the other is what its behaviour showed.
	BotUA bool
	Last  time.Time
}

// AddressList is one page of either list.
type AddressList struct {
	Rows   []AddressRow
	Total  int
	Limit  int
	Offset int
	// Compared is which part of the window the silent list covers. The
	// JS-bot list compares nothing and leaves it empty.
	Compared Comparison
	Err      error
}

// AddressListKind names which of the two lists to fetch.
//
// A closed type for the same reason BreakdownKind is one: it decides a
// path segment in a request to another service.
type AddressListKind string

const (
	// ListSilent: addresses the collector saw that never ran any
	// JavaScript. The population a beacon-only tool cannot see at all.
	ListSilent AddressListKind = "sessiz"
	// ListJSBots: addresses that did run JavaScript and still look like
	// automation. The opposite blind spot - what a beacon counts as a
	// visitor.
	ListJSBots AddressListKind = "js-bot"
)

var addressLists = map[AddressListKind]struct{ path, key string }{
	ListSilent: {path: "crossover/silent-ips", key: "ips"},
	ListJSBots: {path: "crossover/js-bots", key: "bots"},
}

// KnownAddressList reports whether a kind is one this client can fetch,
// so a panel can refuse an unknown segment before it reaches a URL.
func KnownAddressList(kind AddressListKind) bool {
	_, ok := addressLists[kind]
	return ok
}

// TechnicalRequest asks for the developer-mode views of one site.
type TechnicalRequest struct {
	Scores    bool
	Crossover bool
	List      AddressListKind
	Limit     int
	Offset    int
}

// Technical is everything the developer-mode sections need.
type Technical struct {
	Scores    ScoreDistribution
	Crossover Crossover
	List      AddressList
}

// FetchTechnical gets the developer mode's views without the rest of a
// page, which is what an address list needs. FetchSite with nothing else
// asked for, so there is one copy of the deadline and of the error rule.
func (c *Client) FetchTechnical(ctx context.Context, site string, from, to time.Time,
	req TechnicalRequest) Technical {
	return c.FetchSite(ctx, site, from, to, SiteRequest{Technical: req}).Technical
}

// unavailable is the answer of a panel with no API behind it. Only what
// was asked for is reported, matching FetchSite: a view nobody wanted is
// not a failure, and saying it failed would put a warning on a page that
// is fine.
func (req TechnicalRequest) unavailable() Technical {
	var out Technical
	if req.Scores {
		out.Scores.Err = ErrUnavailable
	}
	if req.Crossover {
		out.Crossover.Err = ErrUnavailable
	}
	if req.List != "" {
		out.List.Err = ErrUnavailable
	}
	return out
}

// technicalCalls is one call per view the request names. Each view
// carries its own error, so one endpoint being unreachable costs its own
// section rather than the page.
func (c *Client) technicalCalls(out *Technical, site string, from, to time.Time,
	req TechnicalRequest) []func(context.Context) {

	var calls []func(context.Context)
	if req.Scores {
		calls = append(calls, func(ctx context.Context) {
			out.Scores = c.scoreDistribution(ctx, site, from, to)
		})
	}
	if req.Crossover {
		calls = append(calls, func(ctx context.Context) {
			out.Crossover = c.crossover(ctx, site, from, to)
		})
	}
	if req.List != "" {
		calls = append(calls, func(ctx context.Context) {
			out.List = c.addressList(ctx, site, req, from, to)
		})
	}
	return calls
}

func (c *Client) scoreDistribution(ctx context.Context, site string, from, to time.Time) ScoreDistribution {
	var body struct {
		Buckets []struct {
			Min       int `json:"min"`
			Max       int `json:"max"`
			UniqueIPs int `json:"unique_ips"`
		} `json:"buckets"`
	}
	var out ScoreDistribution
	if err := c.get(ctx, "/api/v1/sites/"+url.PathEscape(site)+"/score-distribution",
		from, to, nil, &body); err != nil {
		out.Err = err
		return out
	}
	for _, b := range body.Buckets {
		out.Bands = append(out.Bands, ScoreBand{Min: b.Min, Max: b.Max, Addresses: b.UniqueIPs})
	}
	return out
}

func (c *Client) crossover(ctx context.Context, site string, from, to time.Time) Crossover {
	var body struct {
		IPsSeen       int     `json:"ips_seen"`
		IPsRanJS      int     `json:"ips_ran_js"`
		IPsSilent     int     `json:"ips_silent"`
		JSCoverage    float64 `json:"js_coverage"`
		BeaconOnlyIPs int     `json:"beacon_only_ips"`
		// Field names copied from api.CoverageBand, not from the
		// neighbouring score-distribution decoder above - which really
		// does read "unique_ips", and is where these two came from. The
		// crossover endpoint emits "ips_seen" and "ips_ran_js", so the
		// borrowed names decoded every band as zero and the panel's
		// coverage table drew a row of zeros on every deployment,
		// underneath a summary from the same response that was correct.
		// JSON decoding is silent about a name it cannot find;
		// TestTheCoverageBandsSurviveTheApisOwnJson now marshals the
		// API's own type through this one so neither list is trusted.
		Bands []struct {
			Min      int `json:"min"`
			Max      int `json:"max"`
			IPsSeen  int `json:"ips_seen"`
			IPsRanJS int `json:"ips_ran_js"`
		} `json:"bands"`
		KeySpaces struct {
			CollectorTokenised   int `json:"collector_tokenised"`
			CollectorNetworkOnly int `json:"collector_network_only"`
			BeaconTokenised      int `json:"beacon_tokenised"`
			BeaconNetworkOnly    int `json:"beacon_network_only"`
		} `json:"key_spaces"`
		Comparison
	}
	var out Crossover
	if err := c.get(ctx, "/api/v1/sites/"+url.PathEscape(site)+"/crossover/summary",
		from, to, nil, &body); err != nil {
		out.Err = err
		return out
	}
	out.Seen, out.RanJS, out.Silent = body.IPsSeen, body.IPsRanJS, body.IPsSilent
	out.Coverage, out.BeaconOnly = body.JSCoverage, body.BeaconOnlyIPs
	out.Keys = KeySpaces{
		CollectorTokenised:   body.KeySpaces.CollectorTokenised,
		CollectorNetworkOnly: body.KeySpaces.CollectorNetworkOnly,
		BeaconTokenised:      body.KeySpaces.BeaconTokenised,
		BeaconNetworkOnly:    body.KeySpaces.BeaconNetworkOnly,
	}
	out.Compared = body.Comparison
	for _, b := range body.Bands {
		out.Bands = append(out.Bands, CoverageBand{
			Min: b.Min, Max: b.Max, Addresses: b.IPsSeen, RanJS: b.IPsRanJS,
		})
	}
	return out
}

func (c *Client) addressList(ctx context.Context, site string, req TechnicalRequest,
	from, to time.Time) AddressList {

	out := AddressList{Limit: req.Limit, Offset: req.Offset}
	spec, ok := addressLists[req.List]
	if !ok {
		// Unreachable through the panel, which checks its own registry
		// first. Kept because the alternative is a path segment from
		// somewhere reaching another service's URL.
		out.Err = fmt.Errorf("%w: no such list %q", ErrUnavailable, req.List)
		return out
	}

	q := url.Values{}
	if req.Limit > 0 {
		q.Set("limit", strconv.Itoa(req.Limit))
	}
	if req.Offset > 0 {
		q.Set("offset", strconv.Itoa(req.Offset))
	}

	var env map[string]json.RawMessage
	if err := c.get(ctx, "/api/v1/sites/"+url.PathEscape(site)+"/"+spec.path,
		from, to, q, &env); err != nil {
		out.Err = err
		return out
	}
	for name, into := range map[string]any{
		"compared_from":        &out.Compared.From,
		"collector_first_seen": &out.Compared.CollectorFirstSeen,
		"beacon_first_seen":    &out.Compared.BeaconFirstSeen,
		"beacon_ever_seen":     &out.Compared.BeaconEverSeen,
	} {
		if raw, ok := env[name]; ok {
			if err := json.Unmarshal(raw, into); err != nil {
				out.Err = fmt.Errorf("%w: %s is not the expected shape: %v", ErrUnavailable, name, err)
				return out
			}
		}
	}
	if raw, ok := env["total"]; ok {
		if err := json.Unmarshal(raw, &out.Total); err != nil {
			out.Err = fmt.Errorf("%w: total is not a number: %v", ErrUnavailable, err)
			return out
		}
	}
	raw, ok := env[spec.key]
	if !ok {
		out.Err = fmt.Errorf("%w: the response has no %q field", ErrUnavailable, spec.key)
		return out
	}

	// One shape for both lists: the JS-bot rows carry a browser and an
	// operating system that the silent rows cannot have, and the silent
	// rows carry a request rate the JS-bot rows do not. Decoding both
	// into one struct leaves the absent fields zero, which is what they
	// are - the alternative is two nearly identical types and two nearly
	// identical templates.
	var rows []struct {
		IP              string    `json:"ip"`
		PeakScore       int       `json:"peak_score"`
		PeakRequestRate float64   `json:"peak_request_rate"`
		Country         string    `json:"country"`
		ASN             int       `json:"asn"`
		ASNName         string    `json:"asn_name"`
		JA4             string    `json:"ja4"`
		JA4Label        string    `json:"ja4_label"`
		JA4Count        int       `json:"ja4_count"`
		Browser         string    `json:"browser"`
		OS              string    `json:"os"`
		IsBotUA         bool      `json:"is_bot_ua"`
		LastSeen        time.Time `json:"last_seen"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		out.Err = fmt.Errorf("%w: %q is not the expected shape: %v", ErrUnavailable, spec.key, err)
		return out
	}
	for _, r := range rows {
		out.Rows = append(out.Rows, AddressRow{
			Address: r.IP, PeakScore: r.PeakScore, Rate: r.PeakRequestRate,
			Country: r.Country, ASN: r.ASN, ASNName: r.ASNName,
			JA4: r.JA4, JA4Label: r.JA4Label, JA4Count: r.JA4Count,
			Browser: r.Browser, OS: r.OS, BotUA: r.IsBotUA, Last: r.LastSeen,
		})
	}
	return out
}
