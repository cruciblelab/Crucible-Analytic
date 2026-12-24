// Package schemaver answers one question: does the schema in this
// database match the one this binary was built against.
//
// # The measurement this package exists because of
//
// Measured 2026-08-30 against a real TimescaleDB, before any of this was
// written, because whether an upgrade needs a restart depended on it.
//
// Case A - schema newer than the binary, one column the binary does not
// know about:
//
//	written=1  failed=0  err=<nil>
//
// The old binary writes perfectly. CopyFrom names its columns, every
// ADD COLUMN in this repository carries a default, and nobody minds.
//
// Case B - binary newer than the schema, one column missing:
//
//	NewWriter succeeded — Ping passed, startup silent
//	first write: column "asn_org" does not exist (SQLSTATE 42703)
//	written=0  failed=3  rows actually in the table: 0 of 3
//
// The process comes up looking healthy and loses every row it is handed.
// Ping proves the database answers; it proves nothing about shape.
//
// Those two results are the whole design:
//
//   - Migrating the schema needs no restart. Case A says the running
//     binaries carry on through it.
//   - The order is schema first, binary second. The reverse is Case B.
//   - Startup must stop being silent. That is L2; this package is what
//     L2 and L3 both read.
//
// # Why a number and a fingerprint
//
// They answer different questions and neither can do the other's job:
//
//	Version      "is the binary ahead of the database?"  must be ordered
//	Fingerprint  "is what is installed really this?"     must not lie
//
// An integer is ordered but can lie - somebody edits a schema and
// forgets to bump it, or bumps it and forgets to edit. A hash cannot
// lie but has no order: given two different hashes, neither is newer.
//
// So both, and the thing that keeps the integer honest is the mirror
// test in this package: it recomputes the fingerprint from the schema
// files on disk and fails when it disagrees with the constant below.
// You cannot change a schema without meeting that test, and the test
// asks for the version bump.
//
// # What this package deliberately does not do
//
// It does not read the filesystem. FingerprintOf takes the file contents
// as an argument, so the constant and the recomputation are genuinely
// two sides of a mirror rather than one function called twice. A package
// that hashed its own schema files at init would agree with itself
// forever and prove nothing.
//
// It also runs no DDL. Nothing in this repository's service binaries
// does - see internal/storage/writer.go and internal/panel/store.go -
// and this package reading a version does not change that.
package schemaver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Version is the schema this build expects.
//
// Bumped by hand, and the mirror test is what makes the hand reliable:
// change any schema.sql and TestTheFingerprintMatchesTheSchemaOnDisk
// fails until this and Fingerprint are both updated.
//
// It starts at 1 rather than 0 because 0 is what an unset integer column
// reads as, and "never recorded" and "version zero" must not look alike.
//
// # Version 7 is a change of rule, not a change of shape
//
// It is the one bump in this file that no schema.sql caused. Two files
// had their prose corrected on 2026-09-02 and, under the old rule of
// hashing raw bytes, that moved Fingerprint - which State.Matches
// compares, which the health page and the upgrade button both read.
// A corrected sentence would have put "your schema does not match" and
// a developer-password-gated upgrade in front of every installation.
//
// So the rule changed instead: FingerprintOf now hashes the DDL, with
// comments stripped (see StripComments). Future comment fixes cost
// nothing. Adopting the rule costs one hash change, which every existing
// database sees once - and a hash that moves needs a number to move with
// it or the mismatch has no order, which is this bump.
//
// Version 8 is an ordinary one: service_heartbeat gained a profile
// column (A2). Additive, so an older binary writing into it carries on
// unaffected - Case A above - and the heartbeat reporter degrades to the
// column list it has rather than refusing, because monitoring is the one
// writer that must survive the window this number exists to describe.
//
// Version 9 adds panel_release_requests - the queue behind the panel's
// update button, V2 - and forces row-level security on the three request
// queues.
//
// The second half is a fix rather than a feature, and additive is the
// wrong word for it: every table is owned by schema_admin, and
// PostgreSQL exempts an owner from row-level security unless the table
// FORCEs it. So the "one role asks, another answers" split those three
// tables exist to enforce was, measured on a real database, not enforced
// against the answering role at all. An older binary is unaffected -
// nothing it does needs the permission that was removed - but a database
// that has not applied this is a database where the split is a comment.
//
// # 10
//
// One table: panel_release_available, the row the upgrader writes when
// it asks the release source which version is current.
//
// Additive, and the panel only reads it. The write policy names
// schema_admin alone, deliberately: the panel must not be able to tell
// itself that a version exists, because the reason the upgrader is the
// one asking is that the upgrader is the one holding the signing key.
//
// # 17
//
// One table: panel_member_invites, the invitation that lets somebody
// with no account be added to a site (C9.1).
//
// Additive, and only the panel reads or writes it. An older binary is
// unaffected: it has never offered the feature and never queries the
// table. A deployment that has not applied this keeps the behaviour it
// has always had - adding a member requires an account that already
// exists - which is a missing feature rather than a broken one.
//
// # 18
//
// Two nullable columns and two CHECK constraints: an end date on
// panel_site_members and a number of days on panel_member_invites, so a
// membership can be temporary (C9.2).
//
// Additive, and both columns are NULL on every existing row, which is
// what "no end" means - so a deployment that applies this keeps every
// membership it had, unchanged. An older binary is unaffected: it names
// its columns and never selects these two.
//
// The constraints refuse an ownership that carries an end date. They
// cannot fail on an existing table, because no row can carry one yet.
//
// # 19
//
// One function: ca_set_compression, the fourth SECURITY DEFINER wrapper
// in internal/retention (O1). No table, no column, no row.
//
// Additive in the strictest sense - CREATE OR REPLACE of a name nothing
// had - and the two services are the only callers. An older binary is
// unaffected: it never calls it. A deployment that has not applied this
// keeps a dashboard whose long ranges are slow, which is the behaviour
// it already had.
//
// It is a schema version at all because the fingerprint covers every
// schema.sql in the repository, and this changed one. That is the point
// of the fingerprint: what counts as a schema change is decided by the
// files, not by whether the change felt like one.
//
// The same step also wraps two ALTER COLUMN statements - one per
// hypertable - in a test of whether they would change anything.
// TimescaleDB refuses ALTER COLUMN on a compressed hypertable even when
// the column already has the shape the statement asks for, so once
// compression is on, an unguarded one fails every upgrade after the
// first. Nothing about the resulting tables differs; the statements were
// already no-ops on any database that had applied them once.
// # 20
//
// Two tables: traffic_rollup and traffic_rollup_state (O2). The
// pre-aggregated answer to the four figures a long range asks for, at a
// quarter-hour bucket, plus the watermark saying how far it reaches.
//
// Additive, and both start empty. That is what makes the step safe in
// either direction: an empty rollup with no watermark means the read
// path answers entirely from the raw table, which is what it did before
// this version, so a deployment is never wrong between applying the
// schema and the first refresh - only as slow as it already was. An
// older binary is unaffected: it never selects either table.
//
// Plain tables rather than a continuous aggregate, and that is measured
// rather than preferred. Measured on 2.17.2 with a cluster started at
// timescaledb.license=apache, CREATE MATERIALIZED VIEW ... WITH
// (timescaledb.continuous) is refused outright - so it could not live in
// a schema file without failing every install and every upgrade on the
// other build. The reasoning is written out where the tables are, in
// internal/storage/schema.sql.
//
// # 24
//
// Two tables, four columns and a policy, and the reason they share a number is the
// rule written under Fingerprint below: no release tag carries 24, so
// nothing has ever run it.
//
//   - visitor_sketch and visitor_sketch_state (O3): the per-day
//     HyperLogLog sketches behind the unique-visitor figure, and the
//     watermark saying how far they reach. Both are created inside a
//     guard that returns early when timescaledb_toolkit is absent, so
//     the extension is a mode rather than a requirement - a deployment
//     without it applies this file successfully, gets neither table, and
//     the read path answers with an exact count as it always did.
//   - service_heartbeat.ip_token_key_state (5b): whether a service holds
//     an IP token key it could tokenise with. The channel the panel needs
//     to stop refusing full IP mode on every deployment there has ever
//     been; the whole of why is in internal/heartbeat/schema.sql.
//   - beacon_events.auto_reason (W2): why an event is counted as
//     automated beyond its User-Agent - the collector's signed verdict,
//     or a verdict header that did not hold. Nullable, no default, no
//     CHECK: the one shape of change a compressed hypertable takes.
//   - service_heartbeat's write policy (W3): a role may write its own row
//     and its instances', `role@instance`. A wider policy, not a new key:
//     changing the key was measured to break every running older binary's
//     ON CONFLICT, and an older binary writes the role's own row exactly
//     as before under this one.
//   - service_heartbeat.config (W4d): what a process says about the
//     configuration it loaded, for the setup wizard - which until then
//     said "panele bildirilmemiş" beside every value it listed. Only the
//     keys internal/configreport lists as not secret reach it.
//   - panel_owner_claims.sites (X2): the sites a handover link was minted
//     for. Without it the link granted whatever was configured on the day
//     it was opened, another customer's site included.
//   - panel_recovery_codes.expires_at (decision 5): when a code somebody
//     else handed over stops working. It used to be a key to the account
//     for as long as nobody used it.
//
// Additive in the sense that matters on an upgrade. ADD COLUMN is one of
// the four DDL forms measured in O1 as accepted on a compressed
// hypertable, and it rewrites nothing: the measurement was 0 bytes and
// 519 ms across eight compressed chunks. An older binary is unaffected -
// it never selects the column, and the heartbeat writer degrades to the
// column list the database has rather than refusing, because monitoring
// is the one writer that must survive this window.
const Version = 24

// Fingerprint is the SHA-256 of every schema.sql in this repository,
// canonically ordered. See FingerprintOf.
//
// # The rule, and the one case that looks like an exception
//
// Update it together with Version, never alone: a fingerprint that moved
// without the version moving is a schema change nobody can order.
//
// "Together" means the pair moves in one commit, not that the number
// always goes up. A version no release tag carries has never reached a
// database outside this tree, so it is still being assembled and may
// grow again - which is how 24 came to hold changes from seven
// phases. A version a tag *does* carry is frozen: somewhere there is a
// database recording that number, and State.Matches compares this value
// against it, so editing a released version's schema would put "your
// schema does not match" and a developer-password-gated upgrade in front
// of an installation that is in fact correct. Version 7's comment is
// what that costs when it happens by accident.
//
// The rule is not left as prose here.
// TestAReleasedSchemaVersionIsNeverEdited in internal/upgradepath reads
// both constants out of every release tag reachable from HEAD and
// refuses a tree whose version matches a released one with a different
// fingerprint. That package is where it belongs: it already asks git
// what each release looked like, and it already fails rather than skips
// when the tags are missing.
const Fingerprint = "8e51960e224a9fe3375e743717df40b3d0c5d02e8de54c7f168b9443a877e8c1"

// FingerprintOf hashes a set of schema files.
//
// The key is the path relative to the repository root, so a file that
// moves changes the fingerprint - moving a table between packages is a
// schema change, even when the SQL is byte-identical.
//
// Each file is reduced to its DDL first - see StripComments for why the
// prose is not part of the fact this value states.
//
// Sorted before hashing, because map iteration order is random in Go and
// a fingerprint that depended on it would differ between two runs over
// the same tree - the worst possible failure for a value whose whole job
// is to be comparable.
func FingerprintOf(files map[string]string) string {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	h := sha256.New()
	for _, p := range paths {
		ddl := StripComments(files[p])
		// Length-prefixed rather than separator-joined: two different
		// file sets can otherwise hash identically by moving bytes
		// across a separator, and a fingerprint with collisions anybody
		// can construct is not one to build a safety check on.
		fmt.Fprintf(h, "%d:%s\n%d:%s\n", len(p), p, len(ddl), ddl)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// State is what the database says about itself.
type State struct {
	// Recorded is false when the table exists but holds no row, and when
	// the table is not there at all. Both mean the same thing to a
	// reader - this database predates schema versioning - and they are
	// not worth two code paths.
	Recorded bool

	Version     int
	Fingerprint string
	AppliedBy   string
}

// Matches reports whether the database carries exactly what this build
// expects.
//
// Fingerprint, not version: the version is a label for people and the
// fingerprint is the fact. A database whose version says 1 and whose
// fingerprint is somebody else's schema is not a match, however
// reassuring the number looks.
func (s State) Matches() bool {
	return s.Recorded && s.Fingerprint == Fingerprint
}

// Ahead reports whether this build expects a newer schema than the one
// installed - the direction that loses data (Case B above).
//
// An unrecorded state counts as behind: a database that has never had a
// version written is, by construction, older than the first build that
// writes one.
func (s State) Ahead() bool {
	return !s.Recorded || s.Version < Version
}

// Behind reports whether the database is newer than this build. Safe
// (Case A) but worth saying out loud, because it means somebody
// downgraded a binary without downgrading a schema.
func (s State) Behind() bool {
	return s.Recorded && s.Version > Version
}

// ErrNoTable is returned when schema_version itself is absent, which is
// what every installation made before this package looks like.
var ErrNoTable = errors.New("schemaver: schema_version table is not there")

// Querier is the read this package needs, and nothing else. Narrow on
// purpose: a package that took a *pgxpool.Pool could grow a write.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Read asks the database what it is.
//
// A missing table is not an error the caller must handle specially - it
// is ErrNoTable, and the honest answer to "what version is this" for a
// database installed before versioning existed.
func Read(ctx context.Context, q Querier) (State, error) {
	var st State
	err := q.QueryRow(ctx, `
		SELECT version, fingerprint, applied_by
		FROM schema_version WHERE id = 1`).Scan(&st.Version, &st.Fingerprint, &st.AppliedBy)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// Table there, row not. Treated as unrecorded rather than as an
		// error: it is the state a half-applied install leaves behind,
		// and the page that shows it should say "unknown", not "broken".
		return State{}, nil
	case err != nil:
		// 42P01 is undefined_table. Matched on the code rather than on
		// the message, which is localised and has changed between
		// PostgreSQL releases.
		if strings.Contains(err.Error(), "42P01") {
			return State{}, ErrNoTable
		}
		return State{}, fmt.Errorf("schemaver: read: %w", err)
	}

	st.Recorded = true
	return st, nil
}
