# Crucible Analytics — MVP Collector

A bot-aware web analytics collector: an open-source alternative to
Google Analytics that separately detects and surfaces bot/DDoS traffic.

The pipeline is `Collector → Cache/Score → TimescaleDB → read-only JSON
API → panel`. The panel (`cmd/panel`) serves a site dashboard of its own
now; path-scanning detection is still a later phase. The API stays a
public contract either way — it is built to be consumed by a panel you
already have, and the one in this repository consumes it exactly as an
outside tool would.

**Installing this on a server: [`KURULUM.md`](KURULUM.md).** A fixed,
step-by-step guide, in Turkish, covering everything from building the
binaries through the database roles, the secrets, the service files and
the first sign-in — plus the recommendations and the mistakes that cost
time. The "Running locally" section further down is for development on
one machine; it is not an installation procedure.

## What this does — and doesn't do

**This project does:**
- Passively observe traffic and separate bot/human activity using JA4 TLS
  fingerprinting plus behavioral signals (request rate), without blocking or
  delaying anything based on that assessment. (The one, unrelated exception:
  an optional, operator-configured country/ASN denylist - see the next
  section - which blocks by explicit policy, not by the bot-likelihood score
  this bullet is about.)
- Surface bot/scraper traffic transparently, alongside a 0-100 score and the
  reason behind it (known-bad JA4 match, request rate, known-bad ASN, or any
  combination).
- In full mode, record analytics **per individual HTTP request** rather than
  per TCP connection - an accurate request count even across HTTP/1.1
  keep-alive or HTTP/2 multiplexed connections (see "Full mode" below). The
  collector itself never breaks requests down by page/path; that comes from
  the beacon below instead.
- Collect **page-level analytics from a client-side JavaScript beacon**
  (`cmd/beacon`) - pages, referrers, campaigns, browsers, devices and custom
  events, with cookieless visitor identification. This is a second, separate
  data source that complements the collector rather than duplicating it, and
  the two join on IP - see "Client-side beacon" below.
- Persist the score and underlying data to TimescaleDB, a real
  Postgres-compatible database your own systems can query directly.
- Serve **both** sources back over a read-only, token-authenticated JSON
  API (`cmd/analytics-api`), so an external management panel can pull each
  site's statistics over HTTP without touching the database - 35
  per-site routes, including the cross-source ones that answer "which of the
  addresses that hit us actually rendered a page". See "Read-only
  analytics API" below. That API is the contract, not an internal
  detail: the panel in this repository is one of its callers and has no
  privileged path around it, which is what keeps it usable by a panel
  you wrote yourself.
- Serve a **management panel** (`cmd/panel`) — sign-in, two-factor,
  members, a setup wizard, and a per-site dashboard — as a separate
  process with a database role that cannot read a single analytics row.
  See "The management panel" below.

**This project does not:**
- **Stop network-level (volumetric) DDoS attacks.** Traffic in the
  hundreds-of-thousands-to-millions-of-packets-per-second range needs
  globally distributed infrastructure (Anycast, multiple scrubbing data
  centers) to absorb - that isn't something a single process on a single
  server can do, by design or otherwise.
- **Act as a general-purpose anti-DDoS service or WAF on its own.** It
  detects and scores traffic without blocking or dropping it on the basis
  of that score - the one exception is an optional, narrow,
  operator-configured country/ASN denylist (off by default; see "Optional:
  IP → country / ASN lookup"), not a general blocking/mitigation engine.
  Any blocking decision beyond that is left to your own system - a WAF, a
  firewall, the backend application itself.
- **Replace a CDN or a dedicated anti-DDoS service.** See "Recommended
  deployment order" below for how this fits alongside one.

## Recommended deployment order

If you already run a CDN or anti-DDoS service (Cloudflare or similar), put
it in front of this collector, not behind it:

```
Client → CDN / anti-DDoS service (filters bulk/volumetric traffic)
       → This collector (passthrough or full mode - fine-grained, behavioral analysis)
       → Backend (your actual site)
```

This order matters for two concrete reasons:

1. **Putting the collector in front of the CDN defeats both layers at once.**
   Raw, unfiltered traffic - including anything volumetric - would hit the
   collector directly instead of being absorbed upstream, and the CDN would
   never see the traffic it's meant to filter (it only sees what the
   collector forwards to it). It can't protect what it never receives.
2. **Behind a CDN, the JA4 fingerprint may belong to the CDN, not the
   original client.** If the CDN terminates TLS and opens its own connection
   to your origin, every request reaching the collector can carry the *CDN's*
   TLS fingerprint rather than the original visitor's. This is a known
   limitation of running behind any TLS-terminating intermediary, not
   something this collector works around - weigh JA4-based signals
   accordingly in that setup, and lean more on request-rate behavior.

If you don't have a CDN in front (this collector is directly
internet-facing), the `[limits]` section in `config.example.toml` gives the
collector itself some bounded resilience against being overwhelmed - an
`overload_policy` of `fail_open` (default), `fail_closed`, or `throttle` once
configured concurrency/rate ceilings are exceeded. This is **not** a
substitute for CDN or scrubbing-center-level protection: it only keeps the
collector process itself from becoming a resource-exhaustion target, and
does nothing to absorb volumetric traffic before it reaches your network.

## What it does

The collector runs in one of two modes, selected by `mode` in the config
file. Both fingerprint every connection via JA4, feed the same in-memory
`RateStore` (a cheap two-counter sliding window, not a full request log),
compute the same 0-100 bot-likelihood score (request rate + known-bad-JA4
match), and batch-write summaries to TimescaleDB via `COPY` every
`flush_interval_seconds` (default 10s) - optionally enriched with each
IP's country/ASN at the same time, if `asn_lookup.enabled = true` (see
"Optional: IP → country / ASN lookup" below). IP state idle for longer
than `ttl_seconds` (default 5m) is automatically dropped from memory.
Nothing in this phase blocks or rejects traffic based on the *score* -
it's computed and persisted for a future phase to act on. The one
exception is an optional country/ASN denylist (`asn_lookup.blocked_countries`/
`blocked_asns`), which is unrelated to scoring: it's a deliberate,
operator-configured block, not a behavioral judgment the collector makes
on its own.

### Passthrough mode (default)

A minimal, content-blind TCP/TLS reverse proxy (`internal/proxy`):

1. It listens on `listen_addr` and accepts raw TCP connections.
2. For TLS connections, it peeks the TLS record(s) containing the
   ClientHello, parses it just enough to compute a
   [JA4](https://github.com/FoxIO-LLC/ja4) client fingerprint, and forwards
   every byte read (and everything that follows) to `backend_addr`
   **unmodified**. It never terminates TLS, never buffers or rewrites
   application data, and never drops or delays a connection because
   fingerprinting failed - observation is best-effort and side-channel to
   the proxying.
3. Each connection is recorded as one request in the `RateStore` - see the
   rate-counting caveat below.

**Rate counting is per TCP connection, not per HTTP request - and this is
permanent, not a to-do.** Because the proxy never terminates TLS, the byte
stream after the ClientHello is opaque ciphertext to it; there is no way to
see individual request lines multiplexed over a keep-alive or HTTP/2
connection without decrypting, which this mode deliberately doesn't do.
This under-counts legitimate browser traffic relative to bots that churn
through a new connection per request, which is directionally fine for bot
detection but worth knowing when interpreting the numbers. **Full mode
below exists specifically to fix this**, at the cost of a larger trust
boundary.

### Full mode

A TLS-terminating HTTP reverse proxy (`internal/fullproxy`, `mode = "full"`),
built on `net/http` + `httputil.ReverseProxy`:

1. It terminates client TLS connections using `tls.cert_file`/`key_file`
   (the backend's real certificate/key - full mode needs it, since it's
   now the actual TLS endpoint) and reverse-proxies each request to
   `backend_addr` over **plaintext HTTP** (the standard "TLS terminates at
   the edge" setup; an HTTPS backend isn't supported yet).
2. It still computes JA4 for every connection, from the *same*
   `ja4.ParseClientHello`/`Fingerprint` passthrough mode uses - the raw
   ClientHello bytes are captured by snooping the connection before
   crypto/tls consumes them (`tls.ClientHelloInfo` itself only exposes a
   parsed subset of fields, not the raw bytes JA4 needs), via the
   `GetConfigForClient` hook and `tls.Conn.NetConn()`. This guarantees
   identical JA4 output to passthrough mode for the same ClientHello,
   rather than a second, separately-validated implementation.
3. **Each real HTTP request is recorded individually** - not once per
   connection. `net/http` itself resolves both HTTP/1.1 keep-alive and
   HTTP/2 multiplexing into separate handler invocations, so this falls
   out for free rather than needing custom request-boundary detection.
   This is what full mode is *for*.

Full mode's `http.Transport` to the backend explicitly sets
`MaxIdleConnsPerHost: 100` (the zero-value default is 2, a well-known cause
of high CPU / low throughput in Go reverse proxies fronting a single
backend host under concurrent load - constant redial instead of connection
reuse) along with matching `MaxIdleConns`/`IdleConnTimeout`.

## Optional: IP → country / ASN lookup

Disabled by default (`asn_lookup.enabled = false`). When enabled,
`internal/asnlookup` resolves a request's IP (IPv4 *and* IPv6) to both the
country it's registered to and the ASN that routes it (number + org name,
e.g. `15169` / `GOOGLE`), using two [sapics/ip-location-db](https://github.com/sapics/ip-location-db)
datasets - `user-country` and `origin-asn` - free, [PDDL](https://opendatacommons.org/licenses/pddl/1.0/)-licensed
(no attribution required, though we're glad to credit it), updated daily,
compiled from RIR delegated-stats, BGP routing archives (RouteViews / RIPE
RIS), and RFC 8805/9632 geofeeds. Huge thanks to sapics and the
organizations behind those underlying sources.

`user-country` and `origin-asn` are the defaults, not the only choice.
`internal/ipsources` is the library of datasets this build knows how to
fetch and parse - five today, all PDDL - and the panel's **Ayarlar →
Toplama** section generates its dropdowns from it, so a deployment can
pick a different country or ASN dataset, and give a fallback order for
when one is unreachable. `server-country` is the notable alternative: it
attributes an address to where it is *hosted* rather than where its user
is, which is the right answer for "did this come from a data centre" and
the wrong one for visitor geography. The choice takes effect on the next
scheduled refresh, without a restart. There is deliberately no URL box -
a source is a URL *and* a parser, so a box could only ever point at
something already in a supported shape; `internal/ipsources`' doc comment
has the full reasoning.

Four CSVs total - two datasets x two address families (the defaults'
`user-country-ipv4.csv`/`-ipv6.csv`, three columns each;
`origin-asn-ipv4.csv`/`-ipv6.csv`, four columns each) - are fetched from
GitHub Releases on a schedule (`asn_lookup.refresh_interval_seconds`,
default weekly) - or, if `asn_lookup.local_csv_path` is set, all four are
read from that directory on local disk instead, with **no network access
of any kind** in that mode
(useful for an offline VDS, or if you'd rather manage the download
yourself, e.g. via your own cron job writing into that directory). Either
way, lookups are then answered locally against four independent in-memory
range tables - country x {v4,v6}, ASN x {v4,v6} - never by a live
network call or a database call on the request path. The ranges are also
written to TimescaleDB, for queries; no service reads them back, so after
a start nothing resolves until the first fetch is in. Country
and ASN are resolved independently per lookup: an IP can be found in one
dataset and not the other, and `Result.Found` is true if *either*
succeeds, since the two datasets are sourced separately with their own
unrelated range boundaries - see the package doc comment in
`internal/asnlookup/asnlookup.go` for why they're kept as four separate
tables rather than merged into one. An in-memory LRU+TTL cache
(`asn_lookup.cache_max_entries`/`cache_ttl_seconds`, default 50,000
entries / 6 hours) sits in front of that for repeat IPs.

**Every attempt is recorded.** `ip_range_fetches` gets one row per
dataset file per try: which source, which address family, when it started
and finished, how many rows parsed, how many bytes were actually read,
and on a failure the whole error chain. The panel reads it; the fetching
service writes it and nothing can update a row afterwards.

The reason it is per *file* rather than per refresh is that the two
address families fail independently and the code already treats them that
way - one row per refresh would have to collapse "IPv6 is current, IPv4
is a month old" into a single outcome. The reason the byte count is
measured rather than taken from `Content-Length` is that a truncated file
parses without error: both parsers stop at a malformed record and keep
what they read, so a half-delivered dataset looks exactly like a small
one, and only the count says otherwise. Rows are kept 90 days and the
fetching service trims them on the same ticker that refreshes.

**And a refresh can be asked for.** The panel's health page carries a
"refresh now" button and, beneath it, the last attempt at each dataset
file. The panel opens no outbound connection to do it - it writes a row
and whichever service is fetching picks it up within thirty seconds, the
same arrangement the schema-upgrade button uses and for the same reason.
Pressing twice does not start two fetches. On a deployment with
`asn_lookup` off nothing is polling, so the request expires by itself
after a few minutes and the page says why rather than showing a row that
never moves.

`Result.ASN` and `Result.ASNName` are real now, not placeholders - both
datasets are fetched, parsed, and queried independently, the same way
`Result.Country` always has been.

**Every `traffic_snapshots` row is enriched with them, automatically,
whenever `asn_lookup.enabled = true`** - no separate flag for this: it's
the same lookup already running for `asn_lookup.enabled`'s own sake, just
also consulted once per active IP at flush time (`internal/storage.Flusher`
takes an optional `GeoResolver`; `cmd/collector/main.go` passes the same
`*asnlookup.Resolver` in when the feature is on, `nil` when it's off - no
new per-request work, since it's the flush-time snapshot being enriched,
not the request path). Three columns, `country`/`asn`/`asn_org`, each
independently best-effort the same way `Result`'s own fields are: `''`/`0`
means that half wasn't resolved for this IP, not that it was checked and
came back empty. `internal/storage/schema.sql` is self-migrating for
this - it runs `ALTER TABLE traffic_snapshots ADD COLUMN IF NOT EXISTS`
for the three new columns, so re-applying it against a table created
before this feature existed just adds them in place (verified directly
against a live database with existing rows - they keep their other
columns' values and simply get `''`/`0`/`''` for the three new ones,
no drop needed).

**`asn_lookup.blocked_countries` / `asn_lookup.blocked_asns` block traffic
by country/ASN**, checked once per connection (passthrough mode) or once
per HTTP request (full mode) - the resolved country or ASN is compared
against a `limiter.GeoBlocklist` before `internal/limiter`'s own
concurrency/rate admission runs, and a match is an **unconditional
reject regardless of `limits.overload_policy`**: blocking by
geography/ASN is a deliberate security decision, not
collector-load-shedding behavior, so it isn't subject to `fail_open`'s
"never block a legitimate site" guarantee the way an ordinary overload
rejection is. A geo-blocked connection never dials the backend and is
never recorded - passthrough closes the TCP connection outright; full
mode returns `403 Forbidden`, distinct from the `503 Service Unavailable`
an ordinary overload rejection returns, so the two reasons a request was
refused stay distinguishable in logs and responses. Both lists empty
(the default) means no blocking - and, importantly, no `Resolve()` call
added to the request path either: `cmd/collector/main.go` only wires a
resolver into the proxy at all when at least one blocklist entry is
configured, so enabling `asn_lookup` for storage enrichment alone (the
paragraph above) still costs nothing extra per request. Country codes
are case-insensitive. This is a flat denylist by design, not a richer
per-rule-policy engine (e.g. "always allow ASN X regardless of load",
"throttle country Y at N req/s") - see `NOTES.md` for that deferred
design and the open questions a future version of it would need to
resolve.

**`asn_lookup.apply_to_scoring` / `asn_lookup.known_bot_asns` add a real
ASN scoring signal**, mirroring `KnownBotJA4`'s existing flat-bonus
shape: when `apply_to_scoring = true`, a resolved ASN matching
`known_bot_asns` adds `scoring.maxASNScore` (20 points, weighted below
JA4's 30 - an ASN match is a weaker, more circumstantial signal than a
specific fingerprint match, since plenty of legitimate traffic also
originates from cloud/hosting ASNs) to the 0-100 score, alongside the
existing rate and JA4 components (all three sum, capped at 100). This
costs no extra lookup: `storage.BuildRows` already resolves each
snapshot's ASN for storage enrichment (the paragraph above), and simply
reuses that same value for scoring. `false` (the default) means
`internal/scoring` never even sees an ASN or a known-bot-ASN set -
`scoring.Score`'s ASN component is then always 0, byte-for-byte the same
behavior as before this existed. `known_bot_asns` is a *separate* list
from `blocked_asns`: a blocked ASN is rejected before it ever reaches
scoring, so reusing that list here wouldn't do anything - block and
"flag as more suspicious but still let through" are different actions,
kept as different config. `traffic_snapshots` gets one more column for
this, `is_known_bot_asn` (mirrors `is_known_bot_ja4`), the same
self-migrating `ALTER TABLE ... ADD COLUMN IF NOT EXISTS` pattern as
`country`/`asn`/`asn_org`.

This completes the original four-phase plan for country/ASN
intelligence: resolve it, record it, block by it, and score by it are
all real now. What's left deliberately deferred is the richer
per-rule-policy blocking engine described in `NOTES.md` - a flat
denylist and a flat scoring bonus, not per-rule tuning.

Enabling this requires applying `internal/asnlookup/schema.sql` once,
manually, first - see "Running locally" below; like the rest of this
collector, it never runs DDL itself. It now creates **two** tables,
`ip_country_ranges` and `ip_asn_ranges` - if you already applied an
earlier version of this file that only had `ip_country_ranges` (`INET`
columns, IPv4+IPv6), just re-apply it: every statement is `CREATE
TABLE`/`CREATE INDEX ... IF NOT EXISTS`, so this only adds `ip_asn_ranges`
alongside the existing table, no drop needed (verified directly against a
live database with pre-existing data in `ip_country_ranges` - it's left
untouched). **If you're instead still on the very first version**
(`start_addr`/`end_addr` as `BIGINT`, IPv4 only, country only), drop
`ip_country_ranges` and recreate both tables - `BIGINT` can't hold an
IPv6 address, which isn't an in-place-compatible change. This feature is
disabled by default and was only added recently, so there's no expected
production data to migrate either way.

## Read-only analytics API

`cmd/analytics-api` serves each site's statistics as JSON over HTTP, so a
management panel can pull them without holding database credentials. It's
a **separate binary from the collector**, deliberately:

- One server may run several collectors (one per site) but needs only one
  API.
- The collector sits in the traffic path; the API shouldn't have to.
- Giving the API a **read-only Postgres role** is only meaningful if it
  isn't sharing a process with either writer - the collector or the
  beacon. Every query it issues is a `SELECT`;
  `analytics-api.example.toml` includes the `CREATE ROLE` / `GRANT
  SELECT` snippet to set that up. Grant it on **both** tables: the
  `/beacon/` endpoints read `beacon_events` and the `/crossover/` ones
  join it to `traffic_snapshots`.

### Multi-site: `site_id`

Every collector stamps its configured `site_id` onto every row it writes,
so one database can hold several sites' data - the case where one server
hosts more than one customer site, each with its own collector process.
`site_id` is **required** and restricted to `[a-zA-Z0-9_-]{1,64}`, since
it's also the path segment a site is exposed under. It's required rather
than defaulted because an unset one would silently commingle two sites'
rows the moment a second collector pointed at the same database - a
data-integrity problem you'd notice long after the fact.

#### Subdomains are whatever you say they are, once

`site.com` and `blog.site.com` are one site if you put the same `site_id`
in both snippets, and two sites if you do not. Nothing in the product
decides this for you, and the wizard's Sites step says so, because it is
the one decision in an installation that **cannot be revised later**.

A visitor id is `HMAC(daily_salt, site_id ‖ ip ‖ user_agent)`. The site
id is inside the hash, so under two ids the same person browsing both is
two visitors, in the stored data, permanently. There is no id in common
to merge on afterwards - the salt has rotated and the hash does not
invert.

What *can* be added up afterwards is anything that is a count of events:
pageviews, sessions, custom events. What cannot is anything that counts
distinct people. So a deployment that splits subdomains and later wants
one number for "visitors to our site" has to accept that the number it
can compute is "visitors to each, summed", which is larger and is not
the same question.

The safe default, if nobody has an opinion: **one `site_id` for the whole
property**, and use the pages breakdown to see the subdomains separately.
That direction is recoverable; the other is not.

### Tokens

Callers authenticate with `Authorization: Bearer <token>`. The config
stores only each token's **SHA-256 hash**, never the token, so a leaked
config hands over no working credential. Generate a pair with:

```bash
analytics-api -hash-token
```

Each token lists which sites it may read. Use `["*"]` for your own
management panel (which needs every site on that server) and an explicit
list for anything else - especially a token handed to a customer, which
must only ever cover their own site. A token asking for a site outside its
grant gets `403`, and `GET /api/v1/sites` returns only what that token can
see, so other customers' site names don't leak.

The tokens are bearer credentials: **terminate TLS in front of this API**.
It binds to `127.0.0.1:8082` by default so that's a deliberate decision
rather than an accident. Not 8080: the collector's `backend_addr` - the
customer's own website - defaults to that, and two services whose
defaults collide is a misconfiguration nobody has to make on purpose.

### Endpoints

All are `GET` and return JSON. Common query parameters:

| Parameter | Applies to | Default | Meaning |
| --- | --- | --- | --- |
| `from` / `to` | everything except `/healthz` | last 24 hours | RFC 3339 timestamps; the range is capped at 91 days, so that 90 local days always fit across a clock change. |
| `bot_score_min` | anything with a bot/human split, and the `/crossover/` endpoints | `50` | 0-100 cutoff at or above which an IP counts as a bot. **Rejected with a 400 on `/beacon/` endpoints**, which have no such column - see "Client-side endpoints" below. |
| `bots` | the `/beacon/` endpoints | `exclude` | `exclude`, `include` or `only`, selecting whether events from self-identified bot user agents are counted. Echoed back in every response. |
| `limit` / `offset` | the list endpoints | `50` / `0` | Page size (max 1000) and offset (max 100,000). Those responses also carry `total`, so a UI can render "showing 51-100 of 1,234". |
| `interval` | either `timeseries` | `1 hour` | One of `1 minute`, `5 minutes`, `15 minutes`, `1 hour`, `6 hours`, `1 day`, `1 week`. |
| `tz` | either `timeseries` | `UTC` | IANA zone name (`Europe/Istanbul`) deciding where a bucket boundary falls. A day is that zone's day, so a daily bucket starts at local midnight and a day that loses or gains an hour has 23 or 25 hours of rows in it. Echoed back in the response. An unknown name is a 400; so is `Local`, which names no zone another process can resolve. `from`/`to` cannot carry this - RFC 3339 records an offset, and an offset is not a zone. |

**Every request is answered within 55 seconds.** One still running then
gets `503` with `{"error":"the request took longer than 55s and was
stopped"}`, its query is cancelled, and the API logs a `WARN` line
naming the path. Before this, a request that outran the server's
sixty-second write timeout got **nothing** — no status line, zero bytes
— and the log had no line either: measured on a one-connection pool,
four requests out of eight. A narrower range is the usual way through;
the long ranges that can come near this are listed in PLAN §O4.

#### Collector-side (`traffic_snapshots`)

| Endpoint | Returns |
| --- | --- |
| `/healthz` | Liveness only, no data - the one route needing no token. |
| `/api/v1/sites` | Site IDs this token may read. |
| `/api/v1/overview` | Every site the token can read, each with its headline numbers, in **one** request - built for a panel's landing page so it doesn't have to fan out per customer. |
| `/api/v1/blocklist/preview` | **Wildcard tokens only** - a token scoped to some sites gets `403`, because the answer counts every site. For `country=` and `asn=` rules (repeatable, at most 200 together), how many distinct addresses each matched in the last 24 hours on the database's clock, plus how many addresses were seen and how many of them the lookup placed in a country and in a network. An address a rule already in force refuses is never recorded, so this counts what a *new* rule would add. The panel asks it before it accepts a new blocked country or network. |
| `/api/v1/sites/{site}/summary` | Unique IPs, bot/human split, peak+avg request rate, busiest-window request count. |
| `/api/v1/sites/{site}/timeseries` | Unique IPs, bot IPs and rates bucketed over time, for charts. |
| `/api/v1/sites/{site}/top-ips` | Highest-scoring stored addresses with their country/ASN/JA4, known-bot flags and last-seen time. While masking is on, a row is a network, not a visitor. |
| `/api/v1/sites/{site}/ips/{ip}` | One IP's full detail plus its snapshot timeline - the drill-down behind a row in `top-ips`. Returns `found: false` (not 404) when that IP has no activity in the range, since that's an ordinary answer. |
| `/api/v1/sites/{site}/countries` | Distinct IPs and bot IPs per country. |
| `/api/v1/sites/{site}/asns` | Distinct IPs and bot IPs per ASN, with the organization name. |
| `/api/v1/sites/{site}/ja4` | Distinct IPs per **TLS fingerprint**, with the known-bot label resolved from `internal/scoring`'s embedded list - so a table can show "Googlebot" rather than a raw hash. Traffic with no usable fingerprint (plaintext HTTP, or an unparseable ClientHello) is grouped under an empty key flagged `empty`, rather than dropped, so the numbers still add up. |
| `/api/v1/sites/{site}/score-distribution` | Bot-score histogram in fixed 10-point bands. All ten bands are always present, including empty ones, so a chart needn't synthesise gaps. |
| `/api/v1/sites/{site}/snapshots` | Raw rows, newest first - for CSV export, or for checking where an aggregate number came from. |

#### Client-side (`beacon_events`)

These count **people and pageviews**, where the endpoints above count
addresses and connections. The two are not interchangeable and should
not be charted against each other: an IP is not a visitor, and a visitor
who never ran JavaScript is not here at all.

`bots` defaults to `exclude`, so a panel that passes nothing gets human
numbers. That default is a filter, not a fact - `exclude` drops
*self-identified* bots, which is every honest crawler and no dishonest
one. For the dishonest ones, see `/crossover/js-bots`.

| Endpoint | Returns |
| --- | --- |
| `/api/v1/beacon/sites` | Site IDs with beacon data, which is not necessarily the same list as `/api/v1/sites` - a site can have one collection process running and not the other. |
| `/api/v1/sites/{site}/beacon/activity` | When the site last sent an event (`null` if never) and how many arrived in the last hour, with `as_of` in the database's clock. Takes no range: the question is "did it stop, and when". |
| `/api/v1/sites/{site}/beacon/summary` | Pageviews, custom events, visitors, sessions, bounce rate, pages per session, average session duration. |
| `/api/v1/sites/{site}/beacon/timeseries` | Pageviews, visitors and sessions bucketed over time. A session is counted in the bucket it *started* in, so the column never sums to more than the range's own total. |
| `/api/v1/sites/{site}/beacon/pages` | Pageviews and visitors per path. |
| `/api/v1/sites/{site}/beacon/titles` | Pageviews and visitors per page *title*. Its own dimension rather than a nicety: a shop owner recognizes "Kadın Spor Ayakkabı" and does not recognize `/c/1042?v=3`, and one page can carry several paths that all mean the same thing to them. |
| `/api/v1/sites/{site}/beacon/entry-pages` | Which pages sessions began on - the landing pages acquisition actually reaches, usually a more actionable list than the most-viewed pages. |
| `/api/v1/sites/{site}/beacon/exit-pages` | Which pages sessions ended on. "Ended" means "last page with a recorded event", so a session still in progress at `to` lands here too. |
| `/api/v1/sites/{site}/beacon/referrers` | Traffic per referring host. Same-origin referrers are dropped in the browser and never stored, so the empty group is genuinely "direct or unknown", not internal navigation. |
| `/api/v1/sites/{site}/beacon/campaigns` | Traffic per *exact* campaign combination, with the stored query string decoded into its individual parameters. Answers "which precise campaign link performed best"; for "how much did this source bring in total", use the per-dimension routes below. Only visits that carried at least one parameter are counted. |
| `/api/v1/sites/{site}/beacon/utm-sources` | Traffic per `utm_source` **alone**, so one source spread across five campaigns is one row rather than five. The empty group is traffic that carried no campaign at all, which is most of it. |
| `/api/v1/sites/{site}/beacon/utm-mediums` | Traffic per `utm_medium` alone (`social`, `email`, `cpc`). |
| `/api/v1/sites/{site}/beacon/utm-campaigns` | Traffic per `utm_campaign` alone. |
| `/api/v1/sites/{site}/beacon/utm-terms` | Traffic per `utm_term` alone. Empty for every deployment that sets `campaign.drop_params = ["utm_term"]`. |
| `/api/v1/sites/{site}/beacon/utm-contents` | Traffic per `utm_content` alone - the A/B variant dimension. |
| `/api/v1/sites/{site}/beacon/refs` | Traffic per `ref`, the informal equivalent of `utm_source` used by sites that never adopted UTM. |
| `/api/v1/sites/{site}/beacon/click-sources` | Paid traffic per ad network (`google`/`facebook`/`microsoft`). The click identifier itself is never a grouping key: it is unique per click, so grouping by it would return one row per visit. |
| `/api/v1/sites/{site}/beacon/browsers` | Traffic per browser. |
| `/api/v1/sites/{site}/beacon/operating-systems` | Traffic per OS. |
| `/api/v1/sites/{site}/beacon/devices` | Traffic per form factor (`desktop`/`mobile`/`tablet`). Bots have no form factor and fall into the empty group. |
| `/api/v1/sites/{site}/beacon/languages` | Traffic per browser language. |
| `/api/v1/sites/{site}/beacon/countries` | Traffic per country, taken from the beacon's own column where it has one and otherwise **recovered by joining `traffic_snapshots` on IP**. That fallback is the normal path: the recommended deployment leaves the beacon's own geo lookup off, and without the join it would return one large empty group. |
| `/api/v1/sites/{site}/beacon/events` | Named custom events with their counts and how many distinct people raised them - which separates "300 clicks from one person" from "300 people clicked once". |
| `/api/v1/sites/{site}/beacon/raw` | Raw stored events, newest first, for export. |

#### Cross-source (both tables)

The endpoints no single-source tool can offer, and the reason both
processes write to one database. None takes a `bots` filter: the
question is whether *anything* from an address executed JavaScript, and
a headless browser that ran the snippet really did run it whatever its
User-Agent claims.

| Endpoint | Returns |
| --- | --- |
| `/api/v1/sites/{site}/crossover/summary` | How much of the traffic that reached the site actually rendered a page: addresses seen, how many ran JavaScript, and the same split per bot-score band. The expected shape is a downward slope; a high-score band with high coverage is automation sophisticated enough to render pages. Also reports `beacon_only_ips`, which should be 0 - anything else means the collector isn't really in the path, or the beacon's `trusted_proxies` is wrong. |
| `/api/v1/sites/{site}/crossover/silent-ips` | The addresses the collector saw that never sent a beacon event, most suspicious first. This is the population a conventional analytics tool reports as not existing. |
| `/api/v1/sites/{site}/crossover/js-bots` | Addresses that ran the snippet **and** either self-identified as a bot or were scored above `bot_score_min` by the collector. A headless browser looks like an ordinary visitor in client-side data alone; what gives it away is the other source - a JA4 that doesn't match the browser it claims to be, a request rate no human produces, a datacentre ASN. |

### What this API cannot tell you

Worth stating plainly before a UI is designed around it, because these are
limits of what the collector *records*, not of the API: there is **no
page/path breakdown, no referrer, no user agent, and no session or
pageview concept** in `traffic_snapshots`. The collector observes
connections and requests at the IP/TLS level and never inspects URLs or
headers, so those simply don't exist in that table.

That gap is what the client-side beacon fills, from the other direction,
and the `/beacon/` endpoints above serve it. Two things remain genuinely
unanswerable by either source:

- **Which paths a non-JavaScript client requested.** The beacon reports
  paths from the browser, so a scanner probing `/wp-admin` and `/.env`
  never appears in them - it runs no script. Seeing that needs
  collector-side path collection, which is listed under "Explicitly out
  of scope" and discussed in `NOTES.md`.
- **A cumulative request total.** See "What the numbers mean" below.

What this API *does* give you that a conventional analytics tool doesn't
is the bot dimension on every collector-side view, plus the `/crossover/`
endpoints - "which of the addresses that hit us actually rendered a
page", which needs both sources and is exactly what a beacon-only tool
cannot see.

One caveat that applies to every collector-side visitor-ish number:
**a unique IP is not a unique visitor.** CGNAT - which every Turkish
mobile carrier uses - puts very many real people behind one address, and
dynamic reassignment splits one person across several addresses over
time. Neither is fixable at the IP layer. `visitors` from the `/beacon/`
endpoints is the number to use when you need it to mean people.

### What the numbers mean (and one thing they deliberately don't)

`traffic_snapshots` is a periodic *sample* of the collector's sliding
window, not a request log - so consecutive samples of the same IP overlap
and **must not be summed**. Every figure this API reports is exact by
construction: distinct-IP counts, max/avg over the sampled rates, and
`peak_window_requests`, which reads the collector's own window counters at
the single busiest flush ("your busiest minute saw N requests").

There is deliberately **no cumulative "total requests" figure**. An
earlier version computed one by integrating the sampled rate over time; it
passed a synthetic test with steady, evenly spaced data and was still
wrong on real traffic - a run that sent 38 requests reported 3, because
the rate averages over the 60s window while the integral multiplied by the
much shorter flush interval, and because bursty traffic makes flush
spacing irregular. It was removed rather than shipped with a caveat. See
`NOTES.md` for what an exact total would actually require.

## Client-side beacon

`cmd/beacon` is the project's **second data source**: a small JavaScript
snippet embedded in the measured site, plus an ingest endpoint that writes
what it reports into a `beacon_events` table.

### Why two sources rather than one

The two see genuinely different populations, and each is blind where the
other sees:

| | Collector (`traffic_snapshots`) | Beacon (`beacon_events`) |
|---|---|---|
| Sees | Every connection that reaches the site | Only clients that execute JavaScript |
| Knows | IP, JA4 fingerprint, request rate, bot score, country/ASN | Page, referrer, campaign, title, screen, language, custom events |
| Bots | Sees and fingerprints them | Structurally near-blind to them |
| Visitor identity | IP only, which is not a person | Cookieless per-person ID |

This is exactly why conventional analytics tools systematically
under-report automated traffic: a beacon only fires for something that ran
a script. Running both against one database is what closes the gap.
`beacon_events.ip` is the join key, so questions neither table can answer
alone become one query - most usefully **"which of the IPs that hit us
actually ran JavaScript?"**, and its inverse, a client that both runs
JavaScript *and* self-identifies as a bot.

### Deployment

Serve it from the site's **own origin**. Point whatever terminates TLS for
the site at the beacon process for one path prefix:

```nginx
location /_ca/ {
    proxy_pass http://127.0.0.1:8081;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```

then embed (`beacon -snippet https://example.com mysite` prints this):

```html
<script defer src="https://example.com/_ca/ca.js" data-site="mysite"></script>
```

Same-origin keeps it out of the URL patterns content blockers match on,
and means no CORS is involved at all. A separate origin also works - the
snippet derives the endpoint from its own `src`, and CORS defaults to
allowing every origin, which is safe here because the endpoint is
write-only and its success response is an empty `204`.

**`trusted_proxies` is not optional behind a reverse proxy.** Everything
arrives from `127.0.0.1` there, so the real address only exists in
`X-Forwarded-For` - and that is just a request header anyone can set. The
beacon reads it only when the immediate peer is a network you listed. Set
too broadly, any client can choose its own IP, and with it its own
country, ASN and visitor ID.

### Privacy model

- **IP addresses are masked by default.** IPv4 keeps its /24, IPv6 its
  /64, in both `traffic_snapshots` and `beacon_events`. The masking
  happens when the row is built and as the *last* step: the whole address
  derives the visitor id and resolves country and ASN first, so masked
  mode costs neither of those. What it does cost is resolution in every
  number counted from the collector's addresses - two visitors in one /24
  are one address in the cards, the breakdowns and the crossover join -
  and the views say so rather than quietly showing a smaller number.
  An unset config key, an unreadable settings row and an unset struct
  field all mean masked: the value nobody sets is the one that reaches
  production. Set `privacy.ip_storage = "full"` to keep whole addresses,
  which needs the developer password (below).
- **No cookies, and no consent banner needed.**
  `visitor_id = HMAC(daily_salt, site_id ‖ ip ‖ user_agent)`, the
  construction Plausible popularized. The salt is random, held only in
  memory, and replaced at midnight in the panel's timezone, so an old ID cannot be re-derived
  from an IP afterwards even by whoever holds the database. The cost,
  stated plainly: restarting the process mid-day counts one visitor twice.
- **Query strings are not stored raw.** Only `utm_*`, `ref`, `gclid`,
  `fbclid` and `msclkid` survive, re-serialized in sorted order. Real query
  strings routinely carry password-reset tokens, invite codes and email
  addresses, and an analytics table has a far wider audience than the
  application's own database. A referrer's query string is dropped
  entirely. The allowlist is adjustable per deployment - see `[campaign]`
  in `beacon.example.toml`.
- **Ad-network click identifiers are not stored by default.** A
  `gclid`/`fbclid`/`msclkid` is unique per click and resolvable to a person
  by the network that issued it (never by us), and its only legitimate use
  - uploading offline conversions back to that network - is something this
  project does not do. What is stored instead is `click_source`: that a
  Google, Meta or Microsoft ad click happened. That is the part worth
  analysing, and it identifies nobody. Set
  `campaign.store_click_ids = true` to keep the raw value.
- **Bot user agents are flagged, never dropped** (`is_bot_ua`). A client
  that runs JavaScript and admits to being a bot is the most interesting
  row in the table, not noise. Filter on the column when you want humans.
- **The collector's verdict travels with the event** (`auto_reason`). In
  full-proxy mode the collector signs the identity part of its bot score
  - TLS fingerprint and network, never the request rate - for each
  forwarded POST into an `X-Crucible-Verdict` header (HMAC under a key
  derived from the file setting `ip_hash_key`, covering the score, the
  time and the visitor's address). The beacon checks it and stores
  `collector` for a score at or above the bot cutoff, `tampered` for a
  header that does not hold, and NULL when there was none.
- **An address that sends too fast is marked, then refused**
  (`[event_rate]`). The beacon keeps each address's event rate in memory
  (an IPv6 address by its /64) over 100 ms and over one minute. Over 50
  per 100 ms or 15,000 a minute an event is stored with
  `auto_reason = 'rate'`; over 200 per 100 ms or 30,000 a minute it is not
  stored and is counted as refused for rate. The defaults were measured
  with a real browser and the real snippet: the fastest single person sent
  3 and 277, thirty people behind one office address 10 and 1,327, a curl
  forger about 218 and 305. `bots=exclude` - the default, and what the
  panel reads - leaves out `is_bot_ua OR auto_reason IS NOT NULL`;
  `/beacon/summary` reports how many it left out as `automated_events`,
  and `/beacon/raw` carries each event's `auto_reason`. Nothing is deleted.

### Operational shape

- Its **own process and own database role.** It is the only component the
  whole internet may POST to, and it writes - so it shares neither the
  collector's traffic path nor the API's read-only role.
- **Events are buffered and written with `COPY`**, never inline, so a
  database hiccup cannot become latency on a visitor's page. A clean
  shutdown drains the buffer; a crash loses what was in it. Enqueue never
  blocks - a full buffer drops and says so in the logs.
- **`[limits]` works exactly as in the collector**, applied to beacon
  requests. `fail_open` means "accept the request, drop the event" here,
  since there is no backend behind this to protect.
- **`asn_lookup` is off by default and should stay off** when a collector
  runs on the same host: it already resolves country/ASN for every IP, and
  the beacon's geography can be recovered by joining on `ip` at no memory
  cost. Turning it on loads a second full copy of the range tables (~135 MB)
  into this process. When it *is* on, the beacon sets
  `SkipRangePersistence` - two processes rebuilding the shared
  `ip_country_ranges` / `ip_asn_ranges` tables on independent schedules
  would repeatedly destroy each other's data.

### The snippet

`internal/beacon/beacon.js`, served verbatim from the binary via
`go:embed` - what ships is what is in the file, with no build step. It is
served with its comments intact rather than minified: for a script site
owners are right to be suspicious of, being readable in a browser's
view-source is worth more than the bytes.

What that costs, measured rather than estimated:

| | as served | gzipped |
| --- | --- | --- |
| this snippet | 16.4 KB | 5.6 KB |
| Umami v3.3.1's `script.js`, for scale | 4.6 KB | 2.3 KB |

**The beacon compresses it itself**, so the gzipped column is what a
visitor actually downloads - no front-proxy configuration required. It
is compressed once at startup rather than per request: the bytes are
embedded and cannot change while the process runs, so there is no CPU on
the request path and the cost is one 5.6 KB buffer for the life of the
process. A client sending `Accept-Encoding: gzip;q=0` gets the identity
body, because that header is a refusal and not a formality.

The two encodings are two representations and carry **different ETags**,
with `Vary: Accept-Encoding` beside them. That is not pedantry: one
shared tag is how a cache ends up answering 304 to a conditional request
for the encoding it does not hold, leaving a client to parse a gzip
stream as JavaScript.

Both numbers are asserted by a test against the embedded file, because a
size nobody measures is a size that drifts - this paragraph said 2.1 KB
for months after two features had been added to the script, and it also
said nothing here compressed, which was true until it was not.

It sends an automatic pageview on load, follows SPA navigation by hooking
`history.pushState`/`replaceState` and `popstate`, and exposes
`crucible('event', 'name')` for custom events. Same-origin referrers are
dropped in the browser, before they are ever sent.

A visitor can switch collection off for their own browser:

```js
crucible.optOut()   // stops sending, remembers the choice
crucible.optIn()    // undoes it
crucible.status()   // 'out' or 'in'
```

These are calls rather than a banner of ours, because the site already
has a consent banner or platform and a second box beside it helps nobody:
wire the existing switch to these three. `optOut()` and `optIn()` return
whether the choice could be stored, which is `false` in a sandboxed frame
or a browser blocking site data — and in that case the choice is still
honoured for the life of the page.

The underlying flag is `localStorage`'s `crucible.disabled`, so
`localStorage.setItem('crucible.disabled', '1')` still works and still
means the same thing.

### What a visitor is told, and where it comes from

Two endpoints, both under the same path prefix as the snippet, so the
nginx rule you already wrote forwards them and no installed deployment
has to be reconfigured to have them:

| Endpoint | For |
| --- | --- |
| `GET <prefix>/privacy` | JSON. Facts, no prose — for a site that wants to print this on its own privacy page in its own language and design. `Access-Control-Allow-Origin: *`, so a page on the site's own origin can read it. |
| `GET <prefix>/privacy.html` | A ready-made page in Turkish. Link to it, frame it, or ignore it. |

**That page is not a privacy policy and nothing here is legal advice.**
It is a generated technical summary of what the measurement records,
derived from the settings in force. Nobody who wrote this software is a
lawyer; the defaults are conservative and their reasoning is written
down, but whether a deployment satisfies a particular law is not a
question this repository answers. The site's own policy is a separate
document belonging to whoever runs the site — `privacy.policy_url`
points the page at it, and when it is unset the page says so rather than
leaving the reader to assume.

To put it inside your own privacy page, add an anchor anywhere in the
page that already carries the snippet:

```html
<div data-crucible-privacy></div>
```

The script fills it with a frame carrying that page, and **draws nothing
when the anchor is absent** — every other page on the site is untouched.
`data-title` sets the frame's accessible name (in your language) and
`data-height` its height; both are optional, and your own CSS can size
the frame instead. A site with a strict `Content-Security-Policy` needs
`frame-src` for the beacon's origin — the origin it already allows for
the script.

Everything on that page is derived from what this build actually does:
the stored field list comes from the writer's own column list, and the
sentences about the address are chosen by the `privacy.ip_storage` mode
in force at that moment, read from the same live setting the writer
reads. Change the mode on the panel and the next request to either
endpoint says the new thing — no restart, and no second copy of the text
to update. A structural test refuses a second copy of that prose
anywhere in this repository, so "copy the paragraph into your own page"
is deliberately not the supported path: the JSON is.

#### Noticing that it changed

A disclosure derived from the mode in force is correct the moment it is
served and silent about being new. `privacy.ip_storage` moving from
masked to full means more personal data from the next request on, and
without something marking the change it happens underneath a visitor who
read the page yesterday. Three things carry it:

| Where | What it says |
| --- | --- |
| The ready-made page | The date the address setting was last written, in UTC, plus a line saying the page always describes the setting in force at that moment. In full mode it also opens with a summary saying this is the mode that stores more, above the section explaining the mechanism. |
| `effective_since` in the JSON | The same instant, RFC 3339. **Absent** — the key is not present at all — on a deployment that has never written the setting from the panel, which is the ordinary state: the mode then comes from the service's config file and nothing recorded a date for it. |
| `ETag` and `Last-Modified` on the JSON | So a site polling the endpoint asks "has this changed" in one conditional request rather than fetching and diffing. The tag is a hash of the answer, so it also moves when the operator's policy URL or contact changes; `Last-Modified` is the mode's own date. `If-None-Match` is honoured, lists and `W/` included. |

The date is when the row was **written**, not when the value changed:
saving the same mode again moves it, and the page says so in those words
for that reason. Which *way* the mode moved is deliberately not on the
page — the beacon cannot know it. The previous value is in the panel's
audit log, which this service must not be able to read, so a page
claiming a direction would be inventing a fact. A consumer that keeps
the last `effective_since` it saw has both values and can compute the
direction itself, which is the half of the problem that belongs to the
half that has the history.

### The three settings behind it

**Settings → Gizlilik**, and all three belong to the customer: no
developer password, because switching the disclosure off makes work for
them rather than for us, and none of them decides what personal data is
stored.

| Setting | Effect |
| --- | --- |
| `privacy.visitor_surface` | Default **on**. Off means both endpoints answer 404 and the embedded block draws nothing. |
| `privacy.policy_url` | The operator's own privacy page. Set, the disclosure links to it; empty, the disclosure says that no separate policy address was configured — because a page that silently omits the link is a page a visitor reads as the policy itself. |
| `privacy.contact` | An email address or a form page. Set, the disclosure offers it; empty, no contact section. |

The switch is live: nothing restarts, and event collection is not
affected by it. `crucible.optOut()` keeps working with the surface off —
the right to opt out does not depend on us publishing a page. The panel
says all of that beside the switch, because switching it off does not
remove the obligation, it moves it to the customer.

The two addresses are checked twice: when the panel stores one, so the
customer gets a sentence back, and again when the beacon renders one, so
a row written by an older build or edited by hand cannot put
`javascript:` into an href on a public page. Only `http` and `https`, no
credentials in the URL, and a mail address needs one `@` and a dotted
domain.

The page says there is no deletion request, and why. That is not a
policy choice: the visitor identifier is derived with a secret held only
in memory and replaced every `salt_period` (24h by default), so once it
rotates nothing can point at one visitor's rows — there is no set to
hand over and none to delete. Identifying you well enough to honour such
a request would mean collecting more, not less.

## Design notes

- **Language: Go.** Goroutines suit the high-concurrency connection model,
  and it ships as a single static binary — deployment is "point it at your
  backend and run it."
- **JA4 parsing: hand-rolled, no dependency.** The ClientHello wire format
  is simple structurally (no crypto needed to parse it), so
  `internal/ja4` implements it directly against the public JA4 spec using
  only the standard library. This keeps the dependency footprint at zero
  for the most security-sensitive piece of the pipeline and gives full
  control over exactly which fields feed the fingerprint. It **has now
  been cross-validated against two independent implementations**: FoxIO's
  own reference (`python/ja4.py` in
  [FoxIO-LLC/ja4](https://github.com/FoxIO-LLC/ja4), the JA4 spec's
  original authors) and Wireshark/tshark's native JA4 dissector (a
  separate codebase) — both against real ClientHello bytes from FoxIO's
  official test pcaps. See `internal/ja4/testdata/README.md` for exact
  provenance. That process found and fixed two real bugs against FoxIO
  (an empty-hash-segment special case, and the exact ALPN-sanitization
  rule) — both now pinned by dedicated unit tests. It also surfaced a
  **known, unresolved disagreement between FoxIO and Wireshark themselves**
  on those same two edge cases (non-ASCII ALPN handling; the
  empty-JA4_c-input special case); this package follows FoxIO since it
  wrote the spec, and both fixtures are pinned with the discrepancy
  documented inline rather than papered over — see
  `TestFingerprint_WiresharkCrossValidation` in
  `internal/ja4/foxio_reference_test.go`. 5 fixtures pass end-to-end
  against both references (3 of which all three implementations agree on
  exactly). Only the "t" (TLS-over-TCP) transport is implemented;
  QUIC/DTLS fingerprints are out of scope since the collector never
  terminates QUIC.
- **Full mode's JA4 capture and HTTP/2 both came with real, non-obvious
  gotchas** found only by writing a genuine end-to-end test (real TLS
  handshake, real multi-request client) rather than trusting source-reading
  alone:
  - `tls.ClientHelloInfo` doesn't expose raw ClientHello bytes, so full
    mode wraps the accepted connection (`snoopConn`) to capture them
    itself, retrieved inside the `GetConfigForClient` hook via
    `hello.Conn.(*snoopConn)` and threaded to the HTTP handler layer via
    `http.Server.ConnContext` + `tls.Conn.NetConn()`.
  - `http.Server`'s automatic HTTP/2 setup (triggered because
    `httpServer.TLSConfig` is deliberately left nil - see
    `shouldConfigureHTTP2ForServe` in Go's own `net/http` source) only
    configures **routing** for an already-negotiated h2 connection; it does
    **not** retroactively add `"h2"` to a `tls.Config` built independently
    and passed to `tls.NewListener`, which is what full mode does. Without
    `NextProtos: []string{"h2", "http/1.1"}` set explicitly on that config,
    the real ALPN handshake would never offer h2 to any client, silently
    defeating one of full mode's main reasons to exist. A first version of
    this test suite passed without that line; only asserting on
    `resp.ProtoMajor` caught it.
  - Symmetrically, `http.Transport` on the *client* side won't
    auto-negotiate HTTP/2 either once you set a custom `TLSClientConfig`
    (needed for `InsecureSkipVerify` against a self-signed test cert, or
    for any custom CA in real use) - `ForceAttemptHTTP2: true` is required
    to opt back in. This tripped up the test client, not `fullproxy`
    itself, but it's the same "conservative unless you opt in explicitly"
    behavior on both sides of the connection.
- **Cache: single in-memory store behind a `RateStore` interface.** Only
  `MemoryRateStore` exists today (no Redis), but callers depend on the
  interface so a distributed implementation can be added later without
  touching the proxy or flush code.
- **Locking: one `sync.RWMutex` over a plain map**, not sharded. Both are
  reasonable at small/medium scale per the project brief; a sharded map is
  the known follow-up if lock contention shows up under real load.
- **Config: a TOML file, not environment variables.** `internal/collector`
  parses it via [`BurntSushi/toml`](https://github.com/BurntSushi/toml) -
  chosen over `pelletier/go-toml/v2` mainly for its long track record as
  the de facto standard Go TOML library and its lower minimum Go version
  (1.18 vs 1.21), which keeps this project's toolchain requirement as low
  as possible for whatever's already on the target VPS; both are
  zero-transitive-dependency and otherwise a close call. Fields are decoded
  into a struct pre-populated with defaults (`toml.DecodeFile` only
  overwrites what's actually present in the file - verified empirically,
  not assumed), so a minimal config only needs to set what differs from
  the defaults. See `config.example.toml`.
- **Database: TimescaleDB via `pgx/v5`**, using `COPY` (`pgx.CopyFrom`) for
  the periodic batch flush rather than row-by-row `INSERT`s. IP addresses
  are handled as `netip.Addr` end-to-end (proxy → RateStore → storage) and
  map straight onto Postgres's `inet` column type through pgx's built-in
  codec — this was verified by reading pgx's `pgtype` source directly
  rather than assumed. pgx is pinned to v5.7.6 (rather than latest) because
  the latest release bumps the required Go version to 1.25; v5.7.6 only
  needs 1.23, which keeps the toolchain requirement lower for whatever the
  target VPS already has installed.
- **The known-bot JA4 list is fetched, never shipped.** This repository
  contains no copy of it, deliberately: the project is permissively
  licensed and anyone may take it, but that dataset belongs to somebody
  else, and a permissively
  licensed repository carrying third-party data under unstated terms
  hands that uncertainty to everyone who clones it. See `THIRD-PARTY.md`.

  The deployment fetches it instead, onto its own machine, under the
  source's own terms:

  ```bash
  collector -config collector.toml -update-bot-data
  ```

  Put that in cron, run it by hand, or drive it from somewhere else —
  the schedule is not this software's business. It writes a
  self-describing file to `bot_data.path` (source, timestamp, how many
  entries were filtered out), which the collector reads at startup for
  scoring and the read API reads to label fingerprints in its responses.
  Entries classified `browser` are dropped: they are legitimate
  reference data, and keeping them would make the panel call every
  ordinary visitor a known bot.

  **Never running it is a supported state**, and the honest cost of not
  redistributing: the known-bot signal is simply absent, every other
  signal still works, both services say so at startup, and the setup
  wizard reports it. Nothing goes quietly missing.

  The source is [The Bot Aquarium](https://thebotaquarium.com/fingerprint/archive)'s
  public archive (community-submitted, classification-tagged).
  `ja4db.foxio.io` — the JA4 spec authors' own database, and the
  intended primary source — requires an account for bulk access (every
  endpoint returns HTTP 403 without one), so it is not wired up.

## Running locally

Requires Go 1.26.12+ — the version in `go.mod`, a patch release on
purpose: govulncheck finds reachable standard-library vulnerabilities in
every earlier one it has been run against. An older toolchain does
not fail at some later feature; it refuses the module outright.

**New to the vocabulary?** [`SOZLUK.md`](SOZLUK.md) is a Turkish
glossary of every technical term this project uses — JA4, hypertable,
row-level security, crossover, the lot — with what each one means, where
it appears here, and what breaks without it.

**Deploying rather than developing?** There are two routes and this is
neither: [`KURULUM.md`](KURULUM.md) has the hand install (a VDS, systemd,
a reverse proxy) in section 4 onward, and the container route in section
1.5 — one image, five entry points, `docker compose up -d`. The container
route is the one to take if you are running a stack per customer.

This section brings the pipeline up on one machine for development. For
a server — roles, GRANTs, secrets, service files, TLS, first sign-in —
follow [`KURULUM.md`](KURULUM.md) instead, which is written for that and
does not assume the database is a throwaway container.

```bash
# 1. Start a local TimescaleDB. The container creates an empty database
#    owned by `postgres` and nothing else - no schema is loaded here.
docker compose up -d
docker compose ps --format '{{.Name}}: {{.Health}}' # wait for "healthy"

# 2. Install the product into it, the way a customer does: five roles,
#    every schema, the grants, the hardening, and a verification step
#    that refuses to finish if the role separation is not what it claims.
#
#    This replaced a `psql -f schema.sql` line, and the change is not
#    cosmetic. The old setup made `collector` the superuser and the owner
#    of every table, so the development database granted every service
#    everything - and three real holes lived behind that for months
#    (see internal/testdb). A development database that is more
#    privileged than production is a development database that lies.
SUPERUSER_DSN=postgres://postgres:postgres@localhost:5432/postgres \
  DB_NAME=analytics CONF_DIR=$(mktemp -d) PREFIX=$(mktemp -d) \
  LOG_DIR=$(mktemp -d) STATE_DIR=$(mktemp -d) ./release/install.sh

#    The integration suites connect as each of the five roles and expect
#    each password to be the role's own name. install.sh generates its own
#    and writes them into config files; for a throwaway database, overwrite:
for r in collector beacon_writer analytics_reader panel_user schema_admin; do
  psql postgres://postgres:postgres@localhost:5432/analytics \
    -c "ALTER ROLE $r PASSWORD '$r'"
done
export CA_SUPERUSER_DSN=postgres://postgres:postgres@localhost:5432/analytics

# 3. Copy the example config and fill in site_id / backend_addr /
#    timescale_dsn (and tls.cert_file/key_file if using mode = "full").
cp config.example.toml collector.toml
$EDITOR collector.toml

# 4. Run it (looks for ./collector.toml by default; override with -config).
go run ./cmd/collector

# 5. Optionally, run the read-only API alongside it, so a panel can pull
#    the collected statistics over HTTP. It's a separate process with its
#    own config - see "Read-only analytics API" above.
cp analytics-api.example.toml analytics-api.toml
go run ./cmd/analytics-api -hash-token   # generate a token + its hash
$EDITOR analytics-api.toml               # paste the hash, set the DSN
go run ./cmd/analytics-api

# 6. Optionally, run the client-side beacon too, for page-level analytics
#    the collector cannot see. Another separate process with its own
#    config - its schema is already there, step 2 applied every one.
cp beacon.example.toml beacon.toml
$EDITOR beacon.toml                      # set sites, DSN, trusted_proxies
go run ./cmd/beacon
go run ./cmd/beacon -snippet https://example.com mysite  # tag to embed
```

If you're pointing at an already-existing TimescaleDB instead, run the
same installer against it — `SUPERUSER_DSN` naming a superuser
connection and `DB_NAME` the database. It applies every schema in the
right order and is safe to re-run: existing roles keep their passwords
and existing configuration files are never overwritten.

One of those schemas is the health channel: one row per service, written on a timer,
carrying the build, the uptime, the counters and the last failure. It is
what lets the panel say "the collector is up and every write since
Tuesday has failed" - a sentence no liveness endpoint can produce.
Skipping it costs nothing but the health page; the services log a warning
once and carry on.

**If you already had this collector running before country/ASN
enrichment or ASN scoring existed**, re-run the installer from step 2
against the same database. Every schema file is self-migrating (see
"Optional: IP → country / ASN lookup" above), so this adds the new
columns (`country`/`asn`/`asn_org`/`is_known_bot_asn`) in place — no
drop, no data loss — and brings the grants up to date at the same time.

A database the installer never touched, with `asn_lookup.enabled = true`,
isn't fatal — the collector still starts and runs normally, since a
missing or unreadable range table is treated the same as any other
refresh failure (logged, not fatal — see "Optional: IP → country / ASN
lookup" above). It just means every lookup silently returns
`Found: false`, which is easy to mistake for "neither dataset covers this
IP" rather than "the collector cannot reach the tables." Check the logs
for `asnlookup: failed to persist country ranges` / `asnlookup: failed to
persist asn ranges` if lookups seem to never find anything.

That quiet failure is not hypothetical. Until an end-to-end run of the
installed package went looking, `release/sql/grants.sql` gave the
collector and the beacon **no privilege at all** on either range table,
so every installed deployment ran with the country and ASN columns
permanently empty and nothing anywhere said so. The grants are there
now, and `release/sql/verify.sql` asserts them — but the shape of the
failure is worth remembering: an optional feature that fails softly
fails invisibly.

### Configuration

Configuration is one TOML file per service (default path `collector.toml`,
override with `-config`) - see `config.example.toml` for a fully-commented template.
Only `network.backend_addr` and `storage.timescale_dsn` are required; every
other field has a default. `collector.toml` is gitignored since
`timescale_dsn` typically carries credentials.

| Field                              | Default             | Meaning                                                        |
| ----------------------------------- | -------------------- | --------------------------------------------------------------- |
| `site_id`                           | —                    | **Required.** Which site this collector fronts; stamped on every row so one database can hold several sites. `[a-zA-Z0-9_-]{1,64}` - see "Read-only analytics API" above. |
| `mode`                              | `"passthrough"`      | `"passthrough"` or `"full"` - see "What it does" above.         |
| `network.listen_addr`               | `:8443`              | Address the proxy accepts connections on.                       |
| `network.backend_addr`              | —                    | **Required.** `host:port` of the site to proxy to.               |
| `network.dial_timeout_seconds`      | `10`                 | Max time to connect to `backend_addr`.                           |
| `network.handshake_timeout_seconds` | `5`                  | Passthrough-only: max time waiting for a full ClientHello before giving up on fingerprinting (the connection is still proxied). |
| `tls.cert_file` / `tls.key_file`    | —                    | **Required when `mode = "full"`.** The backend's real TLS certificate/key. |
| `cache.window_size_seconds`         | `60`                 | Sliding-window width used for rate estimation.                   |
| `cache.ttl_seconds`                 | `300`                | How long an idle IP's state is kept before eviction.              |
| `cache.cleanup_interval_seconds`    | `60`                 | How often the idle-TTL sweep runs.                                |
| `storage.timescale_dsn`             | —                    | **Required.** Postgres connection string for TimescaleDB.         |
| `storage.flush_interval_seconds`    | `10`                 | How often summaries are batch-written to TimescaleDB.             |
| `limits.max_concurrent_connections` | `1000`               | Bounds the collector's own total concurrent connections/requests, summed across all IPs - see "Recommended deployment order" above. |
| `limits.max_requests_per_second`    | `500`                | Same, but an aggregate requests/second ceiling instead of a concurrency one. |
| `limits.overload_policy`            | `"fail_open"`        | `"fail_open"`, `"fail_closed"`, or `"throttle"` once a limit above is exceeded - see "Recommended deployment order" above. |
| `limits.throttle_queue_size`        | `200`                | Only used when `overload_policy = "throttle"`: bounds how many excess connections/requests can queue before falling back to `fail_closed`. |
| `asn_lookup.enabled`                | `false`              | Turns on the optional IP → country / ASN lookup, and with it automatic `traffic_snapshots` enrichment - see "Optional: IP → country / ASN lookup" below. |
| `asn_lookup.apply_to_scoring`       | `false`              | Turns on the ASN scoring signal (`asn_lookup.known_bot_asns` below) - see "Optional: IP → country / ASN lookup" below. |
| `asn_lookup.cache_max_entries`      | `50000`              | Only validated when `asn_lookup.enabled = true`. Size of the in-memory LRU result cache. |
| `asn_lookup.cache_ttl_seconds`      | `21600` (6h)         | Same; how long one resolved IP is cached before being re-checked against the range tables. |
| `asn_lookup.refresh_interval_seconds` | `604800` (1 week)  | Same; how often both datasets are re-fetched (downloaded, or re-read from `local_csv_path`) and re-parsed. |
| `asn_lookup.local_csv_path`         | `""`                 | If set, skip downloading entirely and read the four CSVs from this directory instead - no network access at all in that mode. The filenames follow the datasets in force, so with the defaults they are `user-country-ipv4/6.csv` and `origin-asn-ipv4/6.csv`; changing the dataset in the panel changes which files are read here too. |
| `asn_lookup.blocked_countries`      | `[]`                 | ISO 3166-1 alpha-2 codes (case-insensitive); a match rejects the connection/request outright, regardless of `limits.overload_policy` - see "Optional: IP → country / ASN lookup" below. |
| `asn_lookup.blocked_asns`           | `[]`                 | ASN numbers; same reject behavior as `blocked_countries`, checked independently. |
| `asn_lookup.known_bot_asns`         | `[]`                 | ASN numbers; only consulted when `apply_to_scoring = true`. A match adds a flat bonus to the bot-likelihood score instead of blocking - a separate list from `blocked_asns`, since a blocked ASN never reaches scoring. |
| `privacy.ip_storage`                | `"masked"`           | `"masked"` (IPv4 /24, IPv6 /64) or `"full"`. Empty means masked. Applied when the row is built, after the visitor id and the geography are derived from the whole address - see "Privacy model" above. |

## The management panel

`cmd/panel` is the fourth binary and the one a customer logs into. It has
its own config, its own Postgres role, and that role has **no access at
all** to the analytics tables - the panel reads traffic numbers over HTTP
from the read-only API, exactly as an external panel would. That is what
keeps the component the whole internet can reach from also being the
component with broad database rights.

```bash
cp panel.example.toml panel.toml
$EDITOR panel.toml                                 # panel_dsn is required
psql "$PANEL_DSN" -f internal/panel/schema.sql     # once, by hand
go build -ldflags "-X main.version=$(git describe --tags --always)" ./cmd/panel
./panel -config panel.toml
```

`panel_dsn` names a **different role in the same database** as the
analytics services — not a database of its own. What separates the panel
from the visitor records is the GRANTs, and the setup wizard proves that
separation by asking Postgres, over the panel's own connection, whether
the other roles can reach the analytics tables. From a separate database
those tables do not exist to ask about, the check reports "could not
look" rather than "looked and it is fine", and a check that could not
look blocks handover to the customer on purpose.
`KURULUM.md` §4 has the full role and GRANT list.

Everything the browser loads is compiled into that binary: the
stylesheet, htmx, every template and every Turkish string. **No CDN, no
npm, no build step** - deploying the panel is copying one file and one
config, which is also what lets it run somewhere with no outbound
network at all.

A few properties that are deliberate rather than incidental:

- **It refuses to start rather than starting broken.** A template that
  does not parse, a message key nothing defines, a stylesheet that did
  not get embedded, an unreachable database, an unknown time zone: each
  is reported by name at startup, on stderr *and* in the log tree,
  because the person who just typed the command is watching the
  terminal.
- **Times are rendered in the site's zone**, set by `timezone` in the
  config. An unknown name is an error, never a silent fall back to UTC -
  that would put every timestamp hours from the customer's clock while
  the config file said otherwise.
- **Pages are never cached; assets are cached for a year.** Panel HTML
  carries the customer's numbers and a session's CSRF token, so it goes
  out `no-store`. Assets are served from URLs containing a hash of their
  content, so a year is safe and a changed file is a changed URL.
- **The Content-Security-Policy allows neither `unsafe-inline` nor
  `unsafe-eval`.** There is not one inline `<script>`, `<style>` or
  `on…` attribute anywhere, and tests fail on the source if one appears.
- `hsts` is off by default and deliberately not tied to
  `secure_cookies`: this is the kind of software somebody runs on a
  spare machine first and puts a certificate on afterwards, and a wrong
  HSTS locks them out of a panel with no HTTPS to fall back to.

### First run, and the developer wizard

A freshly installed deployment has no accounts, so there is nowhere to
sign in. Its front page says exactly that and prints the command that
gets you in:

```bash
panel -config panel.toml -dev-link
```

That mints a **one-time** link, prints it to stdout, and stores only its
hash. Opening it starts a developer session and lands on the setup
wizard. Eight steps: what this is, the database and schema, the sites, what
the customer will see, what the services loaded from their config files,
retention, the final check, and the handover.

The rules that shape it:

- **It verifies more than it configures.** Database roles, the schema,
  TLS, the collector's backend - the panel cannot set any of those and
  should not be able to. Those steps read the real state and report it
  rather than showing a field that writes nothing.
- **Each step commits what it changes, immediately.** No draft in the
  session, no "finish" that applies everything at once. Stopping halfway
  leaves a half-configured deployment, which is true and visible.
- **Retention asks for the developer password**, every time, because
  log retention carries legal weight: access logs contain addresses.
  Analytics retention is not on this step at all - it lives in the
  services' config files, so changing how long visit records are kept
  means reaching the server.
- **The final check runs real queries**, on a button, not on page load.
  Required failures block handover; recommended ones do not. Beside it
  is the list of things the panel can never do, each row saying *why*,
  with the steps that have no verifier kept visibly separate from the
  ones that do. These live in `internal/panel/preflight`, which takes a
  database pool and does not import the panel at all — a test asserts
  that, because the checks inspect a *deployment*, and anything that
  wants to run one should not have to build a panel first.
- **Before anybody owns the deployment the link is approved on the
  spot** - there is nobody to ask, and installing the system is the job.
  The moment an account exists that stops, and the owner has to approve.
  The printed output says which of the two just happened.
- **Every redemption is in the append-only audit log**, filed under a
  visibly separate developer identity, with a bootstrap grant given its
  own action so "granted because nobody owned this yet" is never
  flattened into "granted".

The last step is **handover**. With every required check passing, the
installer enters the owner's email address and the panel mints a
one-time invitation link, shown once - only its SHA-256 is stored.
Whoever opens it sets their own password, and the account is created and
made owner of the sites the link was minted for in one transaction. With
several sites the page asks which. A link can be withdrawn, and one an
account minted dies with that account's authority. Losing the link
means minting another:

```bash
panel -config panel.toml -owner-link musteri@example.com
```

Once somebody has an account, that command asks for the developer
password, records the invitation, and shows it to whoever owns every
site, who can withdraw it.

The last resort lives in the same place. When the only owner has lost
their password, phone and recovery codes there is nobody left to approve
a developer session, so the way back in is a command on the server:

```bash
panel -config panel.toml -recover-account sahip@example.com
```

It asks for the developer password and prints one code that works once
and ends after 24 hours. It is recorded and shown in the panel like the
invitation. Neither command is a new power - a shell on the server can
already write to the database - they are the way to do it that leaves a
trace.

Handover is refused while a required check is failing, and the refusal
names them. Handing over a deployment whose schema is unapplied makes
the customer's first experience an error page, and the person who could
have fixed it has just walked away.

### The owner's wizard

The customer's first ten minutes, and the mirror image of the technical
one: it configures and never verifies, because **it must never require a
technical step**. Those were done before they arrived. Four steps - what
the site is called, which time zone the numbers are read in, the snippet
to embed, and how to add colleagues.

Where it needs a technical value it shows what the developer configured
rather than an empty field. If `beacon_url` is unset the snippet step
says where to get the snippet instead of printing one built from a
guessed address, which would look right and measure nothing.

### The technical door

The owner's panel carries an unassuming link to the technical wizard.
The first click does not open it; it warns:

> This section was completed by your developer. If you want to go
> through it again anyway, confirm below.

Neither hidden nor plainly linked, and both alternatives are wrong.
Hiding it is wrong because **the server is theirs** — a capable owner
should not have to ask us to see their own retention policy. Leaving it
open is wrong because the common case is somebody curious clicking
through a menu, and reconfiguring a working installation is a support
call at best.

The confirmation lives in the session, not on the account: the warning
is about this visit, and what it warns about does not get less true with
familiarity. It is also not the authorisation — every request still
checks that the principal owns something (owners and the operator, never
an admin or a viewer), and the settings with legal weight still ask for
the developer password separately.

The wizard's own text is translated. The check results and the
manual-step list are still Turkish only: they live beside the rule that
produces them rather than in the language packs, and moving them is
recorded as open work in `PLAN.md`.

### The site page

Signing in lands on the list of sites this account can reach; a site's
name is the link to its numbers.

Six cards by default. Four a customer recognises from any analytics tool
— visitors, pageviews, sessions, bounce rate — and two that are the
reason for running two collectors at once: **human traffic** and **bot
traffic**, counted from connections rather than from JavaScript, so they
include every visitor whose browser never ran the snippet.

A few things about that page are deliberate:

- **The numbers arrive over HTTP.** The panel's database role cannot
  read the analytics tables, so the page calls the read-only API exactly
  as an external dashboard would. A structural test refuses any direct
  reference to those tables from the panel's HTTP tree.
- **Every number has a breakdown under it.** Six sections beneath the
  cards answer the question a figure raises: which pages, from where,
  which campaign, on what device, from which country, and which custom
  events. Eight rows each, with the full paginated list one click away.
- **Which of those a customer sees is a setting, not a decision this
  project makes for them.** The person who bought a website does not
  know what a TLS fingerprint is and has no reason to; the installer
  asks what they want and turns those on. A block that is off is not
  merely hidden - its call is never made, so the saving reaches the
  database rather than stopping at the template.
- **The period is whole days in the panel's timezone.** Sessions are
  counted inside the range, so one that began before it is truncated —
  "the last seven days" measured from the current instant produces
  numbers that cannot be added to the neighbouring period and do not
  match what a customer means by last week. This is what makes the
  timezone setting more than cosmetic.
- **The group with no value is a named row, never a gap.** A visit with
  no referrer, a browser nothing recognised, an unresolved country: the
  API flags those rather than dropping them, so the groups still add up
  to the site's total. The panel gives each one a word of its own -
  "Direct" is not the same fact as "Unknown" - and styles it as the
  different kind of thing it is.
- **A share is a share of the number above it.** Both the summary and
  the breakdowns take the API's default bot filter, so a row's
  percentage counts the same population as the card. A missing total
  renders as a dash, never as 0%.
- **Campaigns are the one breakdown that does not cover the whole
  site.** Its endpoint excludes untagged traffic in SQL, so those rows
  do not add up to the pageview count - which is correct and looks
  broken, so the section says so.
- **An empty card says which kind of empty.** The snippet was never
  installed, or it is installed and nobody visited in this period, or
  the API could not be reached. They are three different facts and one
  "no data" sentence would present an unfinished setup step as though it
  were a measurement.
- **A failure is never drawn as zero.** A card reading "0 visitors"
  because a call timed out is not a missing number, it is a wrong one,
  and the reader has no way to tell.
- **The visible set is per site, and unset means the default.** Every
  deployment that predates the setting draws the full page; a page that
  emptied itself on upgrade would be the worst reading of "not
  configured". Saying "none" is therefore a value of its own rather than
  an empty list - a collector-only deployment needs to turn the beacon
  sections off, and its customer should not be handed six tables that
  all say the snippet was never installed.
- **Numbers stop at the site boundary.** The panel's API token reads
  every site — it serves all of them — so the only thing between one
  customer and another is the panel's own access check. An account with
  no membership gets a 404 rather than a 403, because a 403 would
  confirm the site exists.

Six breakdowns is not all of them: the API serves close to thirty,
including the fingerprint, ASN, score-distribution and cross-source
views. Those are deliberately not on this page - they belong to the
developer-facing layer, which adds columns to these same sections rather
than pages beside them.

### Settings that used to need SSH

Some of what a deployment needs to change while it is running started
life in a config file, where changing it meant a shell, an editor and a
restart. Those are moving into the panel's settings table, and the two
that moved first were chosen from the repair catalogue's own evidence
rather than from what would be convenient:

- **`beacon.trusted_proxies`** — the networks whose forwarded headers
  are believed. Behind a proxy, an empty or wrong list does not merely
  lose the visitor's address: it makes every number derived from that
  address wrong at the same time — visitor counts, geography, and the
  join back to the collector's data. It is the most common real
  misconfiguration there is.
- **The admission limits**, per service, for both the collector and the
  beacon: the ceiling, the rate, the overload policy and the throttle
  queue. "The collector itself is the bottleneck" is a thing you fix
  during an incident, and an incident is the worst possible moment to be
  asked for a restart.

- **The blocklists and the known-bot ASN signal** — `blocked_countries`,
  `blocked_asns`, `known_bot_asns` and the `apply_to_scoring` flag that
  turns the last one on. Same reasoning, one step further: "we are being
  hit from there, block it" is the sentence a support call is actually
  made of, and until this it meant SSH, an edit and a restart — the
  longest possible path while an attack is in progress.
- **The log level**, in both services, along with the temporary raise to
  debug that switches itself off again. It was live in the beacon and
  discarded in the collector, which built its controls and threw them
  away; the process a support call most often needs verbose was the one
  that could not be turned up without a restart.

The limits are **per service and not shared**, because one number could
not honestly mean both: the collector sees every connection to the site,
the beacon only the visitors whose browser ran the snippet.

A deployment that blocks nothing — the default — does not pay for the
feature: the servers ask whether anything is blocked at all before
resolving a connection's country, and that question is one atomic load.

Not everything can be live, and the panel says which. Buffer sizes,
cache windows and `asn_lookup.enabled` are fixed when the process builds
its channels and tables, so they are marked as needing a restart rather
than accepted and quietly ignored. `storage.flush_interval_seconds`
could be made live and deliberately is not: it is a performance knob, not
something an incident reaches for.

**A value resolves in three layers, each narrower than the last:** the
stored row if there is one, else the config file, else the built-in
default. The file never stops being the fallback — which is what makes
an unreachable settings table a non-event rather than a silent reset of
somebody's tuning.

Reading them needs one grant, deliberately minimal, and a deployment may
simply not give it:

```sql
GRANT SELECT ON panel_settings TO collector;   -- and to the beacon's role
```

Without it nothing breaks: each process runs on its config file exactly
as before, and says so in its log. With it, a change takes effect within
one polling interval and no restart.

#### One setting went the other way

Everything above moved *out* of the config files. Analytics retention
moved *into* them, and the reasoning is worth stating because it is the
opposite of the rest of this section.

How long visit records are kept is the only setting here with legal
rather than operational weight. Every other value in the panel decides
performance, accuracy or disk; this one decides how long a person's
browsing is held by somebody they have never heard of. KVKK's
proportionality rule is its direct subject.

It used to be a panel setting behind the developer password. That is a
strong lock, and it was on the door of a room the customer was still
standing in: the value was visible over HTTP, editable over HTTP, and one
leaked password away from being somebody else's decision. So it is a
config-file value now, in each service's `[retention]` section, and
changing it means reaching the server.

```toml
[retention]
days = 90                             # the default; 1..730
per_site = { "musteri-a" = 30 }       # beacon.toml: the one who asked for less
interval_hours = 1
```

The ceiling is **730 days**, down from ten years. Ten was chosen as the
point past which "keep it" and "keep it forever" stop differing, which is
a statement about arithmetic rather than about the law this runs under; a
product whose ceiling is a decade invites a deployment nobody can defend.
Two years rather than one because the honest use for old analytics is
"the same month last year", and a ceiling of 365 makes that comparison
impossible on the last day it is needed.

A file asking for more is **refused at startup** rather than clamped or
ignored. That matters most for a deployment upgrading from an older
build, where 3650 was legal: the previous behaviour for an out-of-range
value was to fall back to 90 days silently, so a deployment believing it
kept five years would have kept three months and found out from a
customer.

Per-site retention survived the move, in the file, because "this customer
asked for thirty days" is a real request. The hypertable keeps whatever
the longest site needs; shorter sites are trimmed by row. A collector
serves one site, so its `days` is that site's figure: each one reports it
in its heartbeat row and the table is kept as long as the longest says.

#### Moving what a file already says

An existing deployment's tuning has to survive the move. One command
copies it in:

```bash
panel -config panel.toml -migrate-settings collector \
      -migrate-from /etc/crucible-analytic/collector.toml
```

It **never overwrites a value somebody already set in the panel**, it
reports what it skipped and why, and every value it moves is recorded in
the audit log with the file and the line it came from — so a year later
a migrated value is distinguishable from one somebody chose.

It is a shell command rather than something a service does at startup,
and that is not an accident: the collector's database role may only read
that table. A service that could write it could change the retention
period and the IP storage mode, which sit behind the developer password
precisely because they carry legal weight.

Do not delete the file afterwards. It is still the fallback; it has
simply stopped being where the value is changed. Once the panel has a
value, editing the file does nothing.

### Letting a developer back in

Once a deployment has an owner, a developer link is inert until that
owner approves it. `/erisim` is where they do — reachable from the
navigation, and announced by a banner that follows them onto every page
while something is waiting, because the request will not arrive while
they happen to be looking at the front page.

Each waiting request shows the reason, when it was asked, how long the
owner has to decide, and how long the session lasts if they say yes.
Approving makes the link usable **once**. Denying is final: it can never
be approved afterwards, so a decision somebody already made cannot be
quietly reversed — the developer has to ask again, and the owner sees a
fresh request.

Three things about this page are deliberate and easy to get wrong:

- **A developer cannot approve developer access.** A redeemed link
  carries superadmin authority, because a developer has to reach every
  site to do the work — so "does this principal own something" answers
  *yes* for them. If that were the question this page asked, an approved
  developer could approve the next request, and the next, and the owner
  would be asked exactly once, ever. The page asks whether the reader is
  a signed-in **person** first, and only then about ownership.
- **The panel does not know who asked, and says so above the first
  request.** A request is minted by somebody with a shell on the server;
  the reason is a sentence that person typed and nothing verified. The
  page states that before the reason rather than after, because somebody
  deciding whether to let a stranger into their customers' data should
  know how much was checked before they read the text.
- **An install-time grant is shown as spent, not as approved.** Those
  links carry an approval — during installation there was nobody to ask
  — and they die the instant an account exists. Since this page cannot
  be reached without an account existing, every one of them on it is
  already dead, and drawing it as "approved" would say somebody can
  still walk in.

Asking, approving, denying and *failing to redeem* are all in the audit
log. The last one is recorded only when the token matches a request this
deployment actually issued: the redemption URL is public, and filing an
entry for every string presented would let a stranger write rows into a
table the panel is deliberately not allowed to delete from.

### Signing in

The customer's door: email and password, an optional second factor, and
the account page behind it.

- **Every failure says the same thing.** One sentence, one status, and
  the password is verified even for an address with no account — because
  skipping that answers "does this address have an account here" in
  about eighty milliseconds, from anywhere.
- **The throttle runs before the password, not after.** Two independent
  counters: per account, and per address. Checking after a failure would
  still pay the argon2id cost per guess, which is the cost the attacker
  had budgeted for anyway.
- **A password alone is not a session** when a second factor is set.
  The half-finished state opens the code form and nothing else.
- **`?next=` is validated, not sanitised.** A sign-in form that will
  redirect anywhere is a phishing springboard on the customer's own
  domain. Anything that is not plainly a path inside this panel becomes
  the site list.
- **Changing a password or removing the second factor costs the current
  password**, so a stolen session does not become a stolen account.
- **Two-factor enrolment writes nothing until a code proves it.** The
  secret lives in the session and the QR is served from its own
  same-origin, `no-store` endpoint — never embedded in the page, where
  it would land in view-source, the cache, and every screenshot.

Every new account is shown eight single-use recovery codes. Somebody who
loses both the phone and the codes gets one new code from the operator,
through the member list; a deployment's only owner in that position has
nobody to approve the operator, which is why the manual asks for a second
owner. Changing a password, or turning the second factor on or off, ends
that account's sessions on every other device.

### Roles

`owner`, `admin`, `viewer`, with a capability table in
`internal/panel/roles.go` that is the whole authorisation model in one
place. A viewer sees the numbers and no controls, and the chrome says
why — a page full of missing buttons with no explanation is a support
call about a feature working as designed.

**Hiding a link is not authorisation.** The navigation is filtered so
nobody is shown a door that will not open; every handler then asks for
its own capability again. Each permission test has a pair: the allowed
request, and the same one forged by somebody who may not make it.

Two refusals that are deliberately different codes: a site you have no
access to is **404** (a 403 would confirm it exists, and turn the URL
into a customer list), while a page your role does not open on a site
you *can* see is **403**.

Everybody new to a site joins by accepting an invitation, whether or not
they already have an account: the page shows a single-use link, and mails
it as well when mail is configured. Somebody with an account accepts it
while signed in.

### Languages

The panel ships Turkish and English. **Adding a language is one file and
a rebuild** - drop a `.toml` in `internal/panel/ui/messages/` and the
loader finds it. There is no list in Go to update, and the test suite
carries a language this repository does not ship precisely to prove
that.

Read `messages/tr.toml` first: it is the base pack and carries the full
explanation. Briefly, each file has three sections - `[dil]` (code,
endonym, text direction), `[bicim]` (the locale's date and unit data)
and `[metin]` (the sentences).

Three rules are asymmetric on purpose:

- **A setting's words live with the setting.** Its name, help and reason
  are in `internal/panel/settings.go`, in the base language; every other
  pack says them under `[metin.ayar."<key>"]`, and a test fails for one
  that is missing or names a setting that is gone.
- **The base pack owns the key set.** A template naming a key it does
  not define stops the binary from starting.
- **A translation may be incomplete.** Missing keys fall back to the
  base language, are reported once at startup with the exact list, and
  fail a test. That way an untranslated sentence costs a build rather
  than taking down a deployment whose readers do not speak that language
  at all.

Formatting follows the language, not just the words: `1.234.567` and
`%45,7` in Turkish, `1,234,567` and `45.7%` in English; `17 Ağustos
2026` against `August 17, 2026`. Plural forms come from real CLDR rules
(`golang.org/x/text/feature/plural`), so a pack supplies only the forms
its language has - Turkish supplies one, English two, Russian four - and
a language that does not inflect after a numeral never has to know the
mechanism exists.

Which language a reader gets, in order: the deployment's `language`
setting, then the browser's `Accept-Language`, then the base language.
The panel deliberately has no `?lang=` switch - a page that renders
differently for the same address makes every screenshot in a support
ticket ambiguous.

`<html>` carries `lang` and `dir` from the pack, and the stylesheet uses
logical properties (`margin-inline-start`, `text-align: start`)
throughout. That is groundwork for a right-to-left language, not a
claim of support: no RTL pack has been written or tested, and doing one
properly means reviewing the layout with it in front of you.

## Getting back in

An owner who has forgotten their password, or lost the phone their
second factor lives on, does not have to reach anybody. Eight
single-use recovery codes are generated when the account is created and
shown once; one of them, on the sign-in page's "I cannot get in" link,
sets a new password.

**No email is involved and nothing needs configuring.** That is the
point rather than a limitation: a mail server is a configuration burden
with a silent failure mode, since mail leaving a fresh VPS without SPF,
DKIM and DMARC lands in spam or is rejected outright — and a password
reset that vanishes quietly is the worst failure available, because the
person waits while the panel says "sent".

The details that matter:

- **A code proves who you are; it does not skip your second factor.** An
  account that still has one is sent to the second-factor page as usual.
  The form offers to clear it, for somebody who has genuinely lost their
  phone, and that is a choice the person makes rather than something the
  code does by itself.
- **A wrong code and an unknown address answer identically.** The page
  is reachable without signing in, so any difference between the two
  would tell anybody on the internet which addresses have accounts here.
- **It shares the sign-in throttle**, by address. Two forms into one
  account count against one budget.
- **A mistyped new password does not spend a code**; the form-level
  checks happen before the credential is touched.
- **Somebody who lost the codes too** is not stuck: an operator
  regenerates the set from the member list and passes one on. There is
  no second kind of link and no second flow — the same form redeems it.

Codes are stored as SHA-256 digests, like every other high-entropy
credential here. The account page shows how many are left and warns
before they run out.

## System health

One read-only page at `/saglik`, for the question that comes before
opening a terminal: what is broken, and is it broken enough to matter.

An owner sees it, and so does a developer — unlike the mail page, where a
developer is refused. The difference is what each hands over: configuring
outgoing mail is close to becoming any user, and a byte count is a byte
count. It is also the developer's own diagnostic tool.

### Every section fails on its own

That is the whole design. A health page whose sections all go dark
together says nothing at the moment it is read, which is the only moment
it is read. Each source is gathered separately, each failure is written
into its own field, and none of them returns early:

| Section | Source | What it says when that source is unavailable |
|---|---|---|
| Services | `service_heartbeat` in the panel's own database | The table could not be read, and which schema file is missing |
| Schema | `schema_version`, against this build's fingerprint | The recorded version could not be read |
| Setup checks | The same preflight checks the install wizard runs | The checks could not be run |
| Upgrade | The request row the applier watches | The request could not be read |
| Data sources | The IP range refresh log | The log could not be read |
| Storage | A second query, same database | The table information could not be read |
| Read API | An authenticated request to the API | It could not be reached, the transport error, and what that does and does not affect |

Nothing on the page is a number about a visitor. Traffic counts live
behind the read-only API and on the site pages, and putting one here
would give the panel's role a route to the analytics it is specifically
not allowed to have.

### The setup checks outlive the wizard

The install wizard's own first rule is that it verifies more than it
configures. But its checks were rendered in exactly two templates, both
under `/kurulum/` — so an installation whose operator finished the wizard
never saw them again, and a check added in a later version was a check
every existing customer was invisible to.

The health page lists the ones that are **not** satisfied, with a count
of the ones that are. Passing checks are not listed: "we looked and it
was fine" does not earn a line, and a wall of green makes the one red
line harder to find. Skipped checks *are* listed, because "we did not
look" is a fact worth acting on, and it is exactly what a newly shipped
check reports on a deployment that has never been told about it.

There is no stored state behind this, and that is the point. A new check
appears by itself when a build ships with it and disappears by itself
when somebody fixes it. A notification has to be created, delivered,
marked read and cleaned up, and each of those is somewhere it can be
wrong; an unmet check is simply true until it is not.

The count exists because an empty list means two different things — "all
clear" and "nothing ran" — and a page that renders those identically has
handed the reader the job of guessing which one it is.

One check the wizard runs is deliberately absent here: the HTTP probe of
each service's `/healthz`. Measured against the real database, the check
run costs 17 ms with no probes and 5,007 ms with one unreachable
service, because the probes run in turn with a five second timeout each.
The wizard can afford that once, at install. This page cannot: it
re-renders itself every five seconds while an upgrade is running, and an
unreachable service is the state somebody opens it in. It is not a speed
trade either — the heartbeat rows above answer the same question better,
since `/healthz` says a process is up right now and a heartbeat row says
the last write succeeded and when.

The rest of the run is bounded at five seconds, against a normal run of
17 ms. That number does not decide how fast the page is; it decides what
a wedged database produces. Above the bound, one section says it could
not be read and the others render. Without it, the request would hold
until the panel's own deadline - fifty-five seconds, after which every
panel request is answered with a page saying it did not finish in time.
(Before that deadline existed the reader got nothing at all: measured,
0 bytes after 74 seconds, and an access-log line saying 200.)

### Why a heartbeat row rather than another `/healthz`

`/healthz` on the beacon and the API says "this process is up right now",
which is what a load balancer needs. It cannot say "the last write
succeeded, at 14:02" — and the failure that costs a customer a week of
data is a collector that is up, answering, and has failed every write
since Tuesday.

The collector also has no HTTP server and should not get one: it is the
process that touches attacker bytes. So each service writes a row instead,
once a minute, carrying its build, its uptime, its counters and its last
failure. A service that cannot write the row logs once and carries on —
monitoring must never be able to break the thing it monitors.

The last failure is the newest ERROR line the service logged, read from
its own copy of the log on every beat rather than reported by each place
that can fail. That difference is measured: until Z6 the row had a method
for it that no service called, and the last-failure line was empty on
every installation there had been. The counters include *Log lines lost*
(lines that never reached `panel_logs`) on every row, and the read API's
*Errors* and *Requests past deadline* — kept apart, because a query that
fails is a fault and a query that is slow is a range to narrow. A request
the client gave up on is neither.

The panel writes a row too, and not for its own page's sake: after a
release the upgrader restarts every service the machine runs and waits
for each one's row, and a service that never writes one reads as a service that never
came back. Until V4b's fix the panel wrote none, and every release on a
deployment with the restarter on was rolled back (PLAN §V4b).

Four services write to one table, so "only your own row" comes from
row-level security keyed on `current_user` rather than from a `GRANT`,
which cannot express it. Each service asks the database which role it is
rather than being told in a config file: that is the value the policy
compares against, so there is nowhere else for it to come from.

### Sizes, not row counts

The storage section reports disk usage. The panel's role cannot count
rows in `traffic_snapshots` or `beacon_events` — that is the isolation
working, not a gap — so the page says which of the two it is showing.
Row counts come from the read API, on the site pages.

### The upgrade button, and the sixth binary behind it

The page shows two numbers L1 put there: the schema version the database
carries, and the one this build expects. When they differ there is a
button, and pressing it does not run any DDL.

It writes a row. `panel_upgrade_requests` is a queue of one, and the
split in its row-level security is the design:

```
panel_user     INSERT and SELECT. It asks, and it reads the answer.
schema_admin   SELECT and UPDATE. It answers, and it cannot ask.
```

**The panel holds no privilege that can change the shape of the
database**, and that is not an oversight to be worked around by the
upgrade feature — it is the thing the upgrade feature had to be designed
not to break. `release/sql/grants.sql` contains no `ALTER`, no `CREATE`
and no `OWNER` for any of the four service roles. A panel that migrated
its own database would have to undo all of it.

So a sixth binary, `cmd/upgrader`, running as its own system account
against its own configuration file — the only one in the deployment
carrying a DSN that can run DDL, and one the panel's account cannot read.
systemd runs it from a timer every thirty seconds, it looks once, and it
exits: a machine at rest holds no process with DDL rights on an open
connection, and a crash mid-migration is a unit that failed rather than a
service in an unknown state.

It refuses a request whose fingerprint is not the schema it carries. A
deployment can end up with a new panel and an old upgrader — somebody
upgrades packages one at a time — and refusing is recoverable in one
command where applying the wrong schema is not.

**Pressing it while the site is serving traffic is safe, and that is
measured rather than claimed.** `internal/applier`'s
`TestNoServiceStopsWhileTheSchemaIsApplied` runs all four services' real
query patterns, as their real roles, while the real applier applies the
real schema, and times every query:

| | |
|---|---|
| The upgrade itself | 35–86 ms |
| Worst query during it | 2.3–9.9 ms |
| Worst query at rest | 5.0–83.5 ms |

The worst query during an upgrade is *faster* than the worst query when
nothing is happening. The reason is in the schema files rather than in
the applier — every `CREATE` is `IF NOT EXISTS`, so a re-apply finds its
work already done and takes no heavy lock. That property belongs to the
SQL, which is exactly why it needs a test: the next schema file is one
`ALTER TABLE` away from ending it, and the test holds a 2-second absolute
ceiling plus a comparison against the same machine's own idle worst case.

Both halves were mutation-tested with a real `ACCESS EXCLUSIVE` lock held
for one second and for three. Only the probes touching the locked table
stalled, which is what tells you the measurement is real rather than a
uniform slowdown.

The lock that governs the button is a setting and lives in settings; the
action lives beside the fact it changes. The division is the honest one:
policy is configuration, and an operator who wants the button off sets
`upgrade_locked`, which is itself behind the developer password.

## What the system records about itself

Two tables, and they answer different questions. Keeping them apart is
what stops diagnostic detail from crowding out the record that has to
survive.

| Table | Question | Kept |
|---|---|---|
| `panel_audit_log` | who did what | a long time; nothing in this schema may delete a row |
| `panel_operations` | what happened while they did it | short; usually read within the hour |
| `panel_logs` | what the services logged | short; WARN and above by default |

### Log lines a customer can read

The log tree on disk (`<dir>/<service>/<day>/<category>.log`) stays the
operator's record and is the better one in every way that matters to an
operator: complete, cheap, and readable with `grep` on a machine somebody
is already logged into. It is also unreachable to a customer, who has no
shell and is not going to get one.

`panel_logs` is the subset the panel can show them, and it is allowed to
lose lines the tree keeps. That is deliberate, and it is the whole shape
of the thing:

**The database is never in the request path.** The proxy touches attacker
bytes and forwards them to the customer's own website. A log write that
waited on PostgreSQL would put a database round-trip between a visitor and
the site they are visiting, so a database that got slow would become a
website that got slow.

So: a buffered channel, one background writer, and lines dropped when the
buffer is full. Dropping is correct, because the alternative is worse in
exactly the situation that matters — a service under load, producing more
log lines than usual, is the service you least want to block. Measured
with a buffer of one and 5000 records: 2.7 ms. The same code made to wait
took 1.88 seconds.

What must not happen is dropping *silently*. Dropped lines are counted and
the count is reported like every other counter, so "the panel's log is
missing an hour" is a question with an answer: *Log lines lost*, on each
service's row of the health page and on the panel's own. Until Z6 that
sentence was a plan — the count existed and nothing read it.

A log table also becomes the largest table in the database if nothing
stops it, which is the disk-full failure arriving by a second road. Three
things bound it: only WARN and above is kept by default; the per-site
verbose switch that raises it to DEBUG expires on its own; and it has its
own retention, far shorter than the analytics tables'.

Four services write to this table, and, as with the heartbeat, "only under
your own name" comes from row-level security keyed on `current_user`
rather than from a `GRANT`. A compromised beacon must not be able to write
lines signed `collector` — forging entries in the record an operator reads
to find out what an attacker did is the one place a forgery pays.

### The operation record

Every setting change opens an operation before the work starts, and the
id it gets is attached to every log line the work produces. That ordering
is the point: an id assigned by the database would not exist until the
first write, by which time the interesting lines have gone out without it.

A record carries the actor, the audit entry it belongs to, the value
before and after, each step and how it went, and — on a failure — the
whole error chain and whether anything was left behind.

That last field is the one the table exists for. "Something went wrong
while I was setting it" is only answerable if a half-applied change is
recorded *as* half-applied, so it has three states rather than two:

- `true` — applied, then undone
- `false` — applied, still standing
- `null` — nothing had been applied, so there was nothing to undo

Collapsing `null` into `false` would claim a change was left behind when
none was ever made.

The outcome is three-valued for the same kind of reason. A refusal — a
missing capability, a wrong password, a value out of bounds — is the
system working as designed, and burying refusals among genuine faults is
how a real one gets missed in a list of them.

The error chain is stored whole rather than as its last link, because the
links say different things: the outer one names what the panel was doing
and the inner one names why the database said no. "Permission denied for
table X" tells somebody what to fix; "could not save the setting" tells
them what they already knew.

### Housekeeping

All four tables are bounded, and the panel sweeps them hourly:
`panel_logs` after 14 days, `panel_operations` after 30, login attempts
after 90, developer access requests after 30. The audit log is not
swept — it is the record that has to survive.

These are constants rather than settings. The log tree's retention is
settable because an operator has a real reason to want a year of security
logs; nobody has a reason to want a year of the panel's own diagnostic
chatter, and a settable retention on a table that can hold personal data
is mostly a way to extend how long that data is kept.

The operation sweep is keyed on when an operation *started*, not when it
finished, because an operation that never finished has no finish time —
and in SQL that would mean it is never swept at all, so every operation
interrupted by a restart would sit there permanently.

**Not yet built:** the page that shows any of this. Every service writes
its lines and every setting change is recorded, but reading it back today
means querying the database. The panel-side log view and the streaming
window for a running operation are a later phase.

## Outgoing email

Optional, and it is worth being exact about what "optional" means here:
every flow that can use email works without it. An invitation is a link
the installer copies; a password reset runs on recovery codes. Email adds
a second copy of a link somebody is already looking at, and never the
only copy.

The owner configures it at `/posta`. An admin cannot, and neither can a
developer session — whoever controls the outgoing mail server receives
every password-reset link the panel sends, so this is close enough to
"may become any user" that a redeemed developer link is refused before
ownership is even considered.

### What the page is actually for

SMTP fails in a handful of specific ways that all surface as
"authentication failed". The page names which one it was, and says what
to do about it:

| What the page says | What it means |
|---|---|
| The server could not be reached | Usually a blocked outbound port — most hosts block 25, some block 587 |
| The port and the encryption setting do not match | 587 wants STARTTLS, 465 wants TLS from the first byte. The page offers the other one |
| The certificate could not be verified | A self-signed mail server. There is no setting that turns verification off |
| The certificate belongs to another name | Shared hosting: put the name in the certificate in the server box, not your own domain |
| No encryption was offered, so the password was not sent | Reported as itself, because "wrong password" would be false |
| The server only accepts OAuth | Basic SMTP auth is off for the tenant. No password will work, and yours was not sent; an administrator has to turn SMTP AUTH on |
| The server offers no password sign-in on this port | Not your password either: it was not sent |
| The server did not answer the password in time | After a few wrong tries servers delay every answer, the right password's too. Wait a minute |
| The sender or the recipient was refused, or just "the request" | The last one when the server's reply does not say which: Postfix objects to a sender while being asked about the recipient |
| The server did not accept it for now | A temporary refusal, such as greylisting. Try again |

Passwords go by `PLAIN`, `LOGIN` or `CRAM-MD5`, whichever the server
offers, and only over an encrypted connection. `XOAUTH2` is recognised and
not spoken. Each of these cases runs every night against a real Postfix
and Dovecot (`internal/mail/realserver_test.go`).

The connection test connects, encrypts and authenticates without sending
anything. A separate button sends a real message to an address you type.

### The password

It cannot be hashed: it has to be handed to somebody else's server on
every send. So it is encrypted instead, with `secret_key` from
`panel.toml` — 32 bytes, generated by `release/install.sh`, or by hand:

```
openssl rand -hex 32
```

What that protects against is precise: a copy of the database without the
configuration file. A nightly dump, a restore into a staging box, a
decommissioned replica. It does **not** protect against an attacker who
has the panel process or its filesystem — they have the key too.

The same key encrypts the second-factor secret of every panel account,
which has to be read back too: the panel works out the same code the phone
does. A copy of the database therefore signs nobody in. Passwords are
argon2id, second-factor secrets are sealed, and the session table holds a
SHA-256 of each session token rather than the token. Replacing `secret_key`
makes the stored secrets unreadable: whoever uses a second factor signs in
with a recovery code and turns it on again, and the sign-in page says so.

With no `secret_key` second-factor secrets are stored in the clear, which
the Health page reports. The mail page still works and says so; an account with no
password (a local relay) can still be saved, and one with a password is
refused rather than stored in the clear.

The password never reaches the browser. The type the page renders has no
password field on it at all, which is checked by a test that reads the
field names out of the source.

### DKIM

Not checked, and the page says so rather than leaving it as an absence.
The panel sends mail and never receives any, so it cannot read the
headers of a message it sent; and whether a domain publishes a DKIM
record cannot be asked either, because the selector is chosen by the
provider. Every real provider signs already. SPF and DMARC *are* looked
up and reported — never enforced, because a record added a minute ago is
not visible yet, and a wizard that says "failed" about one teaches people
to click past the checks that are reliable.

## The developer password

A short list of settings changes what personal data this deployment
stores, or for how long: `privacy.ip_storage`, `logs.retention_days`,
`logs.important_retention_days`, `campaign.drop_params`,
`campaign.extra_params`, `campaign.store_click_ids`.

The visitor-data retention was on that list and is no longer a panel
setting at all — see below.

Changing any of them from the panel needs a second password, separate
from the one the operator logged in with. The panel password answers
"who are you"; this one answers "may you make this particular change",
and its answer has to come from somebody with access to the server
rather than to the panel.

It lives in the config file, only as an argon2id hash:

```bash
/opt/crucible-analytic/bin/devpass     # prompts twice, no echo
```

```toml
[developer_gate]
password_hash = "$argon2id$v=19$m=19456,t=2,p=1$..."
```

Putting a plaintext password in a `password` key is refused at startup
rather than ignored, and a mistyped hash is refused too - otherwise it
would behave exactly like a permanently wrong password, with nothing
anywhere to say why.

The customer still sees these settings. All of them, with their current
values and the reason each one is guarded - what is withheld is the
control, not the information. A setting nobody can see is a setting
nobody can ask about, and it would leave a customer unable to account for
their own deployment. What they get is the value, an explanation, and a
lock. What they do not get is a password field: putting one in front of
somebody who cannot have the password invites them to go looking for it,
and every attempt would spend part of a failure budget that belongs to
the operator.

Five properties are worth knowing before relying on it:

- **It is asked every single time.** Verifying produces an
  authorization that names one setting and expires in seconds, so
  nothing can hold one to skip the next prompt. There is no session.
- **With no hash configured, the gate is shut.** Those settings keep
  their defaults and cannot be changed from the panel at all. Since the
  defaults are the privacy-preserving values, failing closed costs
  nothing that should be free. The setup wizard reports this
  (`config.developer_password`) rather than leaving it to be discovered
  by being refused.
- **Every attempt is recorded**, granted or refused, in the append-only
  audit log - which the panel's database role may INSERT into but not
  UPDATE or DELETE.
- **Only the operator may attempt it.** A customer is refused on who
  they are, before any argon2 work and without touching the shared
  failure counter - otherwise five guesses from a customer would lock
  the operator out of a deployment they are responsible for.
- **Repeated failures stop being answered.** One verification is
  deliberately ~19 MiB of argon2 work, so verifications are serialised
  behind a bounded queue and a run of wrong answers closes the gate for
  a while. Without that, the gate would be a denial-of-service amplifier
  aimed at the machine the collector runs on.

## Security

**[`PRENSIPLER.md`](PRENSIPLER.md)** (Turkish) is the short list of rules
every change is held to, each with the tests that hold it.

**[`SECURITY.md`](SECURITY.md)** is the security document: how to report
a vulnerability, the design in one page, and the results of an audit
against the OWASP Top 10 (2021), the CWE Top 25 and the ASVS
requirements that apply to a self-hosted admin panel.

It lists three things, and the second is the useful one:

- **what was fixed** — eight findings, each with a test, two of them in
  dependencies and reported by `govulncheck` as *reachable*;
- **what was checked and found correct** — thirteen classes, written
  down because "we found nothing" and "we did not look" are different
  facts and only one of them should reassure anybody;
- **what is open** — three limitations, each also stated on the page it
  affects, because a limitation the software knows about and the
  customer does not is worse than the limitation.

It also records the deployment this software assumes: a database not
reachable from the internet, TLS terminated in front of the panel,
config files readable only by the service user, and a `0700` log
directory.

## Testing

```bash
go test -race ./...

# Vet under every tag, not just the default one. Test files behind a
# build tag do not compile in the untagged build, so a suite can rot
# against an API that changed months ago and nothing says a word. That
# is not hypothetical - it happened here, to internal/api's integration
# test, and this line is what would have caught it.
go vet ./... && go vet -tags "integration loadtest" ./...

# Dependencies, which reading cannot audit. This is not optional
# housekeeping: the two highest-severity findings in the security audit
# were both here, both reachable, and one of them defeated this
# project's own "every query is parameterised" rule one layer below
# where the rule is enforced.
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

This needs no external dependencies - no Docker, no network access,
nothing running. Two further suites exist for real, live-dependency
verification, each gated behind its own build tag specifically so the
default suite above stays that way:

```bash
# Needs a real TimescaleDB: docker compose up -d first (see "Running
# locally"), plus internal/asnlookup/schema.sql applied (creates both
# tables) if you want that package's suite too, and
# internal/beacon/schema.sql for the beacon's.
go test -tags integration ./internal/storage/... ./internal/asnlookup/... ./internal/api/... ./internal/beacon/... -v

# No external dependency - just slower and more timing-sensitive than the
# default suite should be, since it fires dozens of genuinely concurrent
# connections at a real listening proxy.Server, or drives a realistic
# 100k-request cache access pattern.
go test -tags loadtest ./internal/loadtest/... ./internal/asnlookup/... -v

# Needs node, playwright and a chromium build. Drives a real browser
# against the real handler tree.
CA_BROWSER_TEST=1 go test -tags integration ./internal/panel/... -v

# Fuzzing the parsers that read bytes chosen by a stranger. The seed
# corpus runs as an ordinary unit test; -fuzz is what actually searches,
# and it runs until it finds something or you stop it. The pattern must
# be anchored: an unanchored FuzzParseClientHello also matches
# FuzzParseClientHelloFromRecords, and go test refuses to fuzz two at
# once rather than picking one.
go test -run XXX -fuzz 'FuzzParseClientHelloFromRecords$' -fuzztime 5m ./internal/ja4/
go test -run XXX -fuzz 'FuzzParseClientHello$'            -fuzztime 5m ./internal/ja4/

# Installing: database, five roles, the privilege matrix, and the
# verification that the matrix is what it claims. An installation that
# fails the verification does not finish.
sudo ./release/install.sh

# The release package: reproducible, and verified by a machine rather
# than by care. Two builds of the same commit produce the same bytes.
VERSION=$(git describe --tags --always) ./release/build.sh
release/verify.sh dist/crucible-analytic-$VERSION   # also runs inside build.sh

# The package tests build it twice, from two directories, and require
# identical checksums; systemd's own verdict on the units; and the
# install script against a real database, including four deliberately
# broken isolation properties it has to refuse. Minutes and a database,
# so nightly rather than a gate.
CA_SUPERUSER_DSN=postgres://postgres:postgres@localhost:5432/postgres \
  go test -tags release -timeout 30m ./release/

# Static analysis, against the committed baseline of triaged findings.
# This is what CI gates on; `gosec` alone always exits non-zero, because
# the repository always has its baselined items.
gosec -fmt=json -quiet -no-fail -severity=medium -out=gosec.json ./...
go run ./internal/sast/cmd/sastdiff -report gosec.json
```

Fuzzing runs nightly rather than on every change, because what it finds
is a function of time spent rather than of pass or fail. A crash is
written to `testdata/fuzz/` and becomes a permanent regression case from
then on, so a finding is worth committing.

### The SAST baseline

`gosec`'s first run on this repository produced 28 findings of which
exactly one was real — an `http.Server` with no timeouts, which turned
out to leave the TLS handshake entirely unbounded. Gating on a raw count
like that means being wrong 27 times for every time it is right, and a
red build that is usually wrong is one people learn to click past.

So the gate is not "zero findings", it is **"nothing the baseline does
not already know about"**. `.sast-baseline.json` holds each triaged
finding with the reason it is not a defect; a test refuses the file if
any reason is missing, and refuses a reason too short to be an argument.

`internal/sast` exists rather than gosec's own `--exclude-rules` because
that mechanism suppresses a rule for a whole *file*. That was measured
rather than assumed: with a rule suppressed for a file, a genuinely new
finding of the same rule in the same file reported nothing (2 findings
became 0). A finding here is keyed by rule, file, and a hash of the
flagged code — never the line number — which gets all three cases right:
lines shifting is silent, editing the flagged line brings it back for
triage, and a new finding in an already-baselined file is reported.

To add a finding after triaging it, append an entry with its fingerprint
(printed by `sastdiff`) and a reason. To rebuild from scratch,
`sastdiff -init` writes every reason empty and the test suite refuses it
until a person fills them in.

The pinned version in CI (`v2.31.0`) is deliberate: an unpinned scanner
rewrites what the baseline means underneath a gate. `nightly.yml` runs
`@latest` against the same baseline to report when a newer gosec sees
something the pinned one does not — a decision for a person, not a
broken build. PLAN.md's group H has the full triage.

The browser suite is not decoration. `httptest.ResponseRecorder` cannot
tell you whether Chromium *refused* the stylesheet under the
Content-Security-Policy, whether htmx actually started, whether the
Turkish text decoded, or whether a second request for an asset came back
`304`. Each of those fails silently, and from the server's side the
response was `200` with correct bytes. The browser test found one such
defect the moment it was written: htmx injects an inline `<style>` at
startup, the policy refused it, and nothing anywhere said so - the panel
now turns that injection off via `<meta name="htmx-config">` and carries
the four rules in its own stylesheet.

Coverage includes a hand-rolled ClientHello parser exercised against
independently-built byte fixtures (including truncation and multi-record
fragmentation) *and* against 5 real ClientHellos from FoxIO's official test
pcaps, cross-checked against both FoxIO's own reference implementation and
Wireshark's independent JA4 dissector (`internal/ja4/foxio_reference_test.go`
- both known FoxIO/Wireshark discrepancies are traced to their actual root
cause in Wireshark's own GitLab issue tracker, not left as an unexplained
difference), sliding-window math with injected timestamps (no sleeps), and
end-to-end proxy tests for *both* modes that perform a **real** TLS
handshake (self-signed cert generated in-test, stdlib only): passthrough's
asserts byte-for-byte passthrough and a correctly-shaped extracted JA4;
full mode's asserts real backend responses (including one explicitly
against a plain HTTP/1.1-only backend built from `net.Listen` +
`http.Server` with no TLS and no h2c involved at all -
`TestServer_WorksAgainstPlainHTTP11OnlyBackend`), a correctly-shaped JA4,
that HTTP/2 actually gets negotiated, and - the core point of full mode -
that N requests over one connection produce N separate `RecordRequest`
calls, not one (`internal/fullproxy/server_test.go`).

Both proxy packages also have real-network geo-blocking tests (a fake
`Resolver` stands in for a loaded `*asnlookup.Resolver`, but the
connection/TLS/HTTP handling around it is exactly the same real machinery
the other end-to-end tests use): a blocklist match closes the connection
before ever dialing the backend in passthrough mode
(`TestServer_GeoBlockedConnectionIsRejectedBeforeBackendDial`), returns
`403` without ever calling `RecordRequest` in full mode
(`TestServer_GeoBlockedRequestGets403AndIsNotRecorded`), and a configured
but non-matching blocklist proxies normally in both
(`TestServer_NonMatching*`) - proving GeoBlocklist being non-nil doesn't
itself change behavior, only an actual match does.
`internal/limiter/geoblock_test.go` covers `GeoBlocklist` itself in
isolation: case-insensitive country matching, ASN matching, that an
unresolved lookup (`""`/`0`) never matches a rule, and that a nil
blocklist is always a no-op.

`go test -tags integration ./internal/storage/... ./internal/asnlookup/...`
confirms both packages' pgx `netip.Addr` ↔ `inet` encoding round-trips
correctly against a real TimescaleDB - read back through a raw query, not
just the same path that wrote it, for `ip_country_ranges` and
`ip_asn_ranges` independently (including an ASN organization name
containing a literal comma, the same real-data shape `parseASNCSV` is
tested against) - and that `internal/storage/schema.sql`'s
`create_hypertable` call actually took effect, not just that a plain table
would have accepted the same writes. It also covers `traffic_snapshots`'s
own `country`/`asn`/`asn_org`/`is_known_bot_asn` columns both ways: a row
with real values round-trips correctly, and a row built the way
`BuildRows` produces one with no resolver (`asn_lookup.enabled = false`)
reads back as `''`/`0`/`''`/`false` rather than `NULL` or some other
encoding surprise. It also proves the point of `site_id`: two sites'
rows written for the *same* IP at the *same* timestamp - so that every
other column collides and only `site_id` can separate them - stay cleanly
filterable.

`internal/api` is covered at two levels. Against a fake store,
`server_test.go` pins the security boundary: every `/api/` route rejects a
missing or wrong token, every per-site route rejects a token whose grant
doesn't cover that site (asserted per route, since one route forgetting
the check would leak another customer's data), `/api/v1/sites` doesn't
leak the names of sites a token can't read, non-`GET` methods are refused,
malformed parameters are `400`, and a database error is genericised rather
than echoed to the client. Against a real TimescaleDB,
`integration_test.go` proves the SQL is valid and - most importantly -
that **every** query is site-scoped, seeding two sites with identical IPs
and timestamps and checking that none of `summary`, `timeseries`,
`top-ips`, `countries`, `asns`, `ja4`, `score-distribution`, `snapshots`
or the per-IP detail leaks one into the other. The route-coverage lists
are deliberately exhaustive rather than sampled, so an endpoint added
later that forgets its site filter fails the suite instead of quietly
shipping.

Both were backed up by running the real binaries end to end: a real
collector fronting a real backend, writing to a real TimescaleDB, with the
real API binary serving queries over HTTP using a token generated by its
own `-hash-token` flag (cross-checked against `sha256sum`). That run is
also what caught the cumulative-request-count defect described above -
the unit and integration tests had both passed, because they shared the
same wrong premise about sampling regularity that the code did.

`internal/scoring/scoring_test.go` and `storage.BuildRows`/`Flusher`'s own
tests cover the ASN scoring component the same way JA4's was already
covered: a matching ASN adds exactly `maxASNScore`, a non-matching one
adds nothing, `asn == 0` (unresolved) never matches even against an
attacker-controlled `knownBotASNs` map, a `nil` `knownBotASNs` is a
complete no-op (not a panic), and rate + JA4 + ASN combine and clamp at
`MaxScore` together. Beyond the unit level, a real running collector
binary confirms the actual wiring: same IP, same fixture-resolved ASN,
`known_bot_asns` configured to match it - `bot_score` came back `20`
(exactly `maxASNScore`, since the request rate was too low to contribute)
with `is_known_bot_asn = true` when `apply_to_scoring = true`, and `0`/
`false` for the identical setup with only `apply_to_scoring = false`
changed - ruling out the score having come from anywhere other than the
ASN check actually being consulted.

`go test -tags loadtest ./internal/loadtest/...` fires 30-100 genuinely
concurrent connections per scenario at a real `proxy.Server` and asserts on
aggregate outcomes, going beyond what the tightly-choreographed
single/double-connection scenarios in `internal/proxy` and
`internal/fullproxy`'s own limiter tests exercise: with
`max_concurrent_connections = 10`, `fail_closed` lets almost exactly 10
through and rejects the rest; `fail_open` proxies all of them but records
only around 10; `throttle` with a queue of 10 eventually serves around 15
(5 concurrent + 10 queued) out of 30; a `max_requests_per_second = 20`
ceiling lets roughly 20 of 100 simultaneous attempts through; and
`throttle` under that same 20/s ceiling drains its queue once a burst is
over, so a fresh connection three seconds later is served. That last one
failed until 2026-09-23: a queued caller counted each of its polls as a
new request, fifty a second, so the queue held the rate over the limit by
itself - and in passthrough mode, where a queued connection never learns
that its client left, nothing was admitted again until the collector was
restarted, and it could not be stopped cleanly either. Assertions allow
some slack for real scheduling variance rather than pinning to one exact
number.

`go test -tags loadtest ./internal/asnlookup/...` covers this package's
own load/scale behavior separately: a realistic 80/20 hot-set cache access
pattern (`TestLoadTest_TTLCache_HitRatioUnderRealisticAccessPattern`), a
stronger proof that `local_csv_path` makes zero network calls across all
four dataset files - not just a nil-client crash-avoidance check
(`TestLoadTest_LocalCSVPath_NeverContactsNetwork`), and a goroutine-leak
check across `Run`'s full start/refresh/cancel lifecycle
(`TestLoadTest_NewResolverAloneStartsNoBackgroundActivity`). A further
`TestScale_RealDatasetMemoryAndParseTime` and two `BenchmarkResolve_*`
benchmarks are gated behind an additional env var, since they need the
real, fully-downloaded datasets rather than small fixtures:

```bash
ASNLOOKUP_SCALE_TEST_DIR=/path/to/dir go test -tags loadtest ./internal/asnlookup/... -run TestScale -bench BenchmarkResolve -benchmem -v
```

Measured against the real, full `user-country`/`origin-asn` CSVs: 556,155
country ranges + 561,993 ASN ranges across all four files, parsed in ~1.5s
total and retaining ~135 MB of heap for all four in-memory tables combined
- the number a running collector with `asn_lookup.enabled = true` actually
holds, not an estimate. A warm `Resolve` (cache hit) takes ~103 ns/op with
zero allocations; a cold one (cache miss, genuinely falling through to
both the country and ASN binary searches) takes ~1.12 µs/op with 2
allocations.

`internal/beacon` is covered at three levels. Unit tests pin the parts
that face hostile input directly: that only allowlisted campaign
parameters survive a query string (a `session_token` in a URL must never
reach an analytics table), that a forwarded header from an *untrusted*
peer is ignored so a client cannot choose its own IP, that the visitor ID
separates two browsers behind one CGNAT address and *joins* two IPv6
addresses in one `/64` (privacy-extension rotation would otherwise invent
a new visitor daily), that field boundaries in the ID hash are
unambiguous, and that a real Cubot phone is not classified as a crawler
while Googlebot and an unknown `Foobot/1.0` both are.

Against a real TimescaleDB, `-tags integration` proves the COPY column
list actually matches `schema.sql` by reading a fully-populated row back
through a raw query, that the shutdown drain writes what it was holding,
that `Enqueue` drops rather than blocking on a full buffer, and - the one
that most needed a real database - that a payload carrying a NUL byte and
invalid UTF-8 does **not** fail the batch it shares with innocent rows.
It also runs the actual `beacon_events` ⋈ `traffic_snapshots` join, and
asserts an IP that sent no beacon event is not reported as having run
JavaScript.

Neither of those covers the snippet itself, so it was verified by
**driving `internal/beacon/beacon.js` in a real headless Chromium against
the real `cmd/beacon` binary and a real database**. A page load, a
`crucible('event', …)` call and a `history.pushState` navigation produced
exactly three rows: the referrer split to `www.google.com` with its search
terms dropped, `utm_*` kept but a `secret_token` parameter discarded, one
stable `visitor_id` across all three, and `is_bot_ua = true` - because
Playwright's Chromium is headless, which is precisely the "runs
JavaScript and is automated" population the beacon exists to make visible.

The read endpoints were verified the same way, end to end rather than
only against fixtures: two browser contexts (one keeping Playwright's
headless user agent, one overriding it with desktop Chrome) produced
4 pageviews, 1 custom event and 2 visitors, and every figure the API
then reported was checked against what the browser had actually done.
`bots=exclude|include|only` returned 2/4/2 pageviews and 1/2/1 visitors;
entry pages were the two pages the sessions started on and exit pages
the two they ended on, with the middle page in neither; campaigns
decoded back into their `utm_*` parameters; and **`/beacon/countries`
returned `TR` for events that carried no country of their own** -
recovered through the join to `traffic_snapshots`, which is the path a
recommended deployment always takes. On the crossover side, three
collector-side addresses of which one had run the snippet gave
`js_coverage: 0.33`, the two scrapers in `silent-ips` ranked by score,
and the headless context in `js-bots`.

`internal/api`'s route lists are deliberately exhaustive rather than
sampled - every one of the 35 routes is asserted to reject a missing
token, to reject a token whose grant doesn't cover the site, to refuse
non-`GET`, and to return JSON. The seven `/beacon/` breakdowns share one
handler wired from a map, so there is also a test that each route
reaches its *own* query: without it, pointing `/browsers` at the devices
breakdown would fail nothing.

## Explicitly out of scope for this phase

Out of scope **for `cmd/analytics-api` specifically** — these exist in
the project, in the panel, which is a separate process that talks to
this API over HTTP like any other caller: a dashboard UI, and human
login/session management (this API authenticates *callers* with tokens;
authenticating *people* belongs in the panel in front of it).

Out of scope for the project as it stands: exact cumulative request
totals (see "What the numbers
mean" above and `NOTES.md`), path-scanning detection by the collector
itself (the beacon reports paths from the client, which is a different
thing - it cannot see a scanner that never runs JavaScript),
header-consistency checks,
weighted multi-signal correlation, a Redis-backed `RateStore`
implementation, an HTTPS (as opposed to plaintext) backend for full mode,
and a richer country/ASN rule engine beyond the flat `blocked_countries`/
`blocked_asns` denylist and flat `known_bot_asns` scoring bonus - e.g. a
per-rule policy (always-allow a specific ASN regardless of load, throttle
a specific country at N req/s) rather than every blocklist match meaning
the same unconditional reject, or a tunable per-ASN scoring weight rather
than one flat bonus for every match. That richer version was deliberately
scoped out rather than built now; see `NOTES.md` for its design and the
open questions it would need to resolve. The `RateStore` interface and
scoring package are shaped to make these additive later, not to pre-build
them now.

## Releases and versioning

`v0.9.0+L3`: semantic version, with the phase it shipped in carried as
SemVer build metadata (which is ignored for ordering, deliberately - the
phase is a label, not a rank). `VERSIONING.md` has the scheme and the two
forms it rejects; `CHANGELOG.md` is the record.

**Versions are cut on completed phases, not on commits.** 130 commits
would make 130 versions, and a version is a promise about something
people install rather than a line in a history.

**0.9 rather than 1.0, and that is a statement about the API.** 1.0.0
promises not to break; the read-only JSON API on this page is a public
contract and several phases are still open. 1.0.0 comes when the plan's
phase table is complete - which is also, deliberately, where the licence
changes.

## Licence

Apache-2.0. See `LICENSE` for the terms and `NOTICE` for the attribution
that has to travel with a redistribution; `THIRD-PARTY.md` covers what
else is inside a build and under what terms.

**The copyright holder, and the person responsible for this software, is
Fırat Coşkun (kettipcimm@gmail.com), working under the project name
CrucibleLAB.** Named rather than left as a brand because three of the
things on this page — the licence grant, the contributor agreement, and
the security contact — are between somebody and somebody, and a brand
that is not a registered company is not a party to anything.

**Contributions are under a contributor licence agreement** — see
`CONTRIBUTING.md` and `CLA.md`. The reason is stated in the agreement
itself rather than buried: this project is Apache-2.0 today and may in
future be offered under different terms, and without the agreement that
decision would need every past contributor's written permission, which
in practice means it could never be made. Anyone who would rather their
work could never appear in a version offered commercially should not
sign, and that is a legitimate position.

**Running it as a service is allowed**, including as a paid one, and
including by a competitor. There is no clause preventing that, and its
absence is a decision: the people this is built for are the agencies and
developers who install it for a customer, and a licence that a client's
lawyer has to think about is friction aimed at the wrong person.

**Attribution is the part that is asked for**, and it is the reason this
is Apache-2.0 rather than MIT. Section 4 requires a redistributor to keep
the licence, state what they changed, and carry `NOTICE`'s attribution
text; MIT asks only that a copyright line travel with the source. Running
the software is not redistribution and requires none of it.

**No warranty and no liability**, in sections 7 and 8 — which matters
more here than in most projects, because the collector sits in the
traffic path of a live site and the beacon writes personal data. What a
deployment keeps, for how long, and under whose legal responsibility is
the deployment's own decision. See "Privacy model" above and
`SECURITY.md`.

**What ships is source code.** Not a deployment's collected analytics,
database, logs, binaries, config files or third-party datasets — none of
those are ours to publish, and several would carry real visitors'
personal data. `.gitignore` enforces this rather than trusting it.
