package panel

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Member is one user's membership of one site.
type Member struct {
	SiteID    string
	UserID    int64
	Role      Role
	Email     string
	Name      string
	Disabled  bool
	CreatedAt time.Time
	CreatedBy *int64
	// Expires is when this membership ends, nil when it does not.
	Expires *time.Time
	// Expired is whether it already has, decided by the database rather
	// than by comparing Expires against the panel's clock. The queries
	// that grant access ask the same server the same way, and two
	// clocks answering one question is how a page comes to list somebody
	// who cannot sign in - or hide somebody who can.
	Expired bool
}

// liveMembership is the condition every query that decides access adds.
//
// Written once and referenced, rather than spelled out at each site: the
// whole phase rests on the expiry being enforced by the reads
// themselves, and a rule enforced in four places is a rule with four
// chances of being enforced in three.
//
// Qualified by table alias rather than bare, so a query that joins a
// second table carrying an expires_at cannot silently start filtering on
// the wrong one.
func liveMembership(alias string) string {
	return `(` + alias + `.expires_at IS NULL OR ` + alias + `.expires_at > now())`
}

// endedMembership is the exact negation of liveMembership, and it is
// written as its negation rather than as the condition somebody would
// write by hand.
//
// This is the guard on the failure the whole feature is exposed to: the
// page's label and the access decision are two different queries, so if
// their conditions ever stop being complements the panel starts lying.
// The direction that matters is the quiet one - a row shown under "this
// access has ended" while the reading query still grants it. Nobody
// looks at a person they believe is already out.
//
// Deriving one from the other makes that divergence unwriteable rather
// than unlikely. TestTheTwoHalvesOfExpiryAreExactComplements asks
// PostgreSQL itself, because the subtlety here is NULL and three-valued
// logic rather than anything Go can see.
func endedMembership(alias string) string { return `NOT ` + liveMembership(alias) }

// SiteAccess is a site as it appears in one user's own site list.
type SiteAccess struct {
	SiteID string
	Role   Role
	// ViaSuperadmin marks a site reachable because the principal is the
	// operator rather than because anyone granted them a membership.
	// Surfaced in the UI so it is obvious when you are looking at a
	// customer's data as staff.
	ViaSuperadmin bool
}

// Sites lists what a principal may see.
//
// A superadmin gets the union of every site anyone has a membership for
// and every site passed in as known - the caller supplies the latter
// from the analytics API, because a site can be collecting data before
// anyone has been given a membership on it, and the operator needs to
// see that it exists in order to grant one.
func (s *Store) Sites(ctx context.Context, p Principal, known []string) ([]SiteAccess, error) {
	if p.Superadmin {
		return s.allSites(ctx, known)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT m.site_id, m.role FROM panel_site_members m
		WHERE m.user_id = $1 AND `+liveMembership("m")+`
		ORDER BY m.site_id`, p.UserID)
	if err != nil {
		return nil, fmt.Errorf("panel: list sites: %w", err)
	}
	defer rows.Close()

	sites := []SiteAccess{}
	for rows.Next() {
		var sa SiteAccess
		if err := rows.Scan(&sa.SiteID, &sa.Role); err != nil {
			return nil, fmt.Errorf("panel: scan site access: %w", err)
		}
		sites = append(sites, sa)
	}
	return sites, rows.Err()
}

// allSites deliberately does not filter expired memberships: this list
// is site discovery for the operator, not an authorization decision. A
// site whose only membership has run out still exists, and hiding it
// would leave nobody able to see that it needs a new owner.
func (s *Store) allSites(ctx context.Context, known []string) ([]SiteAccess, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT site_id FROM panel_site_members ORDER BY site_id`)
	if err != nil {
		return nil, fmt.Errorf("panel: list all sites: %w", err)
	}
	defer rows.Close()

	seen := map[string]bool{}
	sites := []SiteAccess{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("panel: scan site: %w", err)
		}
		seen[id] = true
		sites = append(sites, SiteAccess{SiteID: id, ViaSuperadmin: true})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Sites that have data but no members yet. Without these the
	// operator could never grant the first membership on a new site,
	// because they could not see that it existed.
	for _, id := range known {
		if id != "" && !seen[id] {
			sites = append(sites, SiteAccess{SiteID: id, ViaSuperadmin: true})
		}
	}
	return sites, nil
}

// AccessFor resolves what a principal may do on one specific site.
//
// This is the single choke point every per-site handler goes through -
// see Server.siteHandler - so no handler can reach a site's data without
// an authorization decision having been made about it.
func (s *Store) AccessFor(ctx context.Context, p Principal, siteID string) (Access, error) {
	access := Access{Principal: p, SiteID: siteID}

	var role Role
	err := s.pool.QueryRow(ctx,
		`SELECT m.role FROM panel_site_members m
		  WHERE m.site_id = $1 AND m.user_id = $2 AND `+liveMembership("m"),
		siteID, p.UserID).Scan(&role)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// No membership, or one that has run out - the same answer, and
		// deliberately the same code path. A membership whose end date
		// has passed is not a membership with a flag on it; it is
		// somebody who is no longer a member, and the choke point every
		// per-site handler goes through has to say so without waiting
		// for anything to notice.
		//
		// For a superadmin no membership is normal and access still
		// follows; for anyone else Access.Can will now deny everything,
		// since roleCapabilities[""] is empty.
		return access, nil
	case err != nil:
		return Access{}, fmt.Errorf("panel: resolve access: %w", err)
	}

	if !role.Valid() {
		// A row whose role this build does not recognize - a downgrade,
		// or a hand-edited database. Treated as no access rather than
		// as some default, so an unknown value can never be permissive.
		return access, nil
	}
	access.Role, access.Member = role, true
	if role == RoleOwner {
		every, err := s.OwnsEverySite(ctx, p.UserID)
		if err != nil {
			return Access{}, err
		}
		access.OwnsEverySite = every
	}
	return access, nil
}

// DeploymentAccess resolves what a principal may do with the deployment
// as a whole, rather than with one site: the Access a deployment-wide
// decision is made against (Access.SpeaksForDeployment, W1).
//
// The operator as AccessFor builds them. An account that owns every
// site is given the owner's role, because it holds that role on every
// site there is - which is the only sense in which a role can belong to
// the deployment. Anybody else gets no role: the zero answer, under which
// Can refuses everything and AccessTo reads every setting as read-only or
// shared. A developer or system principal that is not Superadmin is
// never asked about memberships it cannot have.
func (s *Store) DeploymentAccess(ctx context.Context, p Principal) (Access, error) {
	access := Access{Principal: p}
	if p.Superadmin || p.Kind != PrincipalUser {
		return access, nil
	}
	every, err := s.OwnsEverySite(ctx, p.UserID)
	if err != nil {
		return Access{}, err
	}
	if every {
		access.Role, access.OwnsEverySite = RoleOwner, true
	}
	return access, nil
}

// OwnsEverySite reports whether this account holds a live owner
// membership on every site the deployment knows (H10).
//
// "Every site the deployment knows" is two lists, and a deployment-wide
// setting reaches both:
//
//   - every site anybody holds a membership for, live or ended - the list
//     the operator's own site list is built from (allSites). A site whose
//     only owner's membership ran out is still somebody's site, and the
//     account that lost it is not its owner any more;
//   - every site on the beacon's allowlist (beacon.sites), member or not.
//     A site the operator has set up for a customer who has not been
//     invited yet is exactly the one another customer must not be able to
//     switch off by editing that list.
//
// A site known only to a collector's config file is not here: the panel
// cannot read that file and must not gain a way to.
//
// False for an account that owns nothing, rather than vacuously true for
// an empty list - and so for account zero, the developer and system
// principals, which no membership names. Asked of the database in one
// statement, against the same liveMembership every access decision uses.
func (s *Store) OwnsEverySite(ctx context.Context, userID int64) (bool, error) {
	return ownsEverySite(ctx, s.pool, userID)
}

// everySiteOwnedBy is OwnsEverySite as an SQL condition on an account id:
// one rule for "does this account" and "is there one" (deploymentHasOwner).
func everySiteOwnedBy(user string) string {
	return `(
		SELECT coalesce(bool_and(EXISTS (
			SELECT 1 FROM panel_site_members m
			 WHERE m.site_id = sites.site_id AND m.user_id = ` + user + `
			   AND m.role = 'owner' AND ` + liveMembership("m") + `)), false)
		FROM (
			SELECT site_id FROM panel_site_members
			UNION
			SELECT jsonb_array_elements_text(value) FROM panel_settings
			 WHERE scope = 'global' AND site_id = '' AND key = '` + string(KeyBeaconSites) + `'
			   AND jsonb_typeof(value) = 'array'
		) AS sites)`
}

// deploymentHasOwner is the SQL condition for "some account can answer for
// the whole deployment" (Access.SpeaksForDeployment), counting only
// accounts that can sign in.
func deploymentHasOwner() string {
	return `EXISTS (SELECT 1 FROM panel_users u
	                 WHERE NOT u.disabled AND (u.is_superadmin OR ` + everySiteOwnedBy("u.id") + `))`
}

func ownsEverySite(ctx context.Context, q rowQuerier, userID int64) (bool, error) {
	var every bool
	err := q.QueryRow(ctx, `SELECT `+everySiteOwnedBy("$1"), userID).Scan(&every)
	if err != nil {
		return false, fmt.Errorf("panel: does this account own every site: %w", err)
	}
	return every, nil
}

// Members lists a site's members, with the account details the UI needs.
func (s *Store) Members(ctx context.Context, siteID string) ([]Member, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT m.site_id, m.user_id, m.role, u.email, u.display_name, u.disabled,
		       m.created_at, m.created_by, m.expires_at,
		       `+endedMembership("m")+` AS expired
		FROM panel_site_members m
		JOIN panel_users u ON u.id = m.user_id
		WHERE m.site_id = $1
		-- Expired memberships are returned rather than filtered, and the
		-- page puts them in their own list. Somebody whose access ran out
		-- is not an answer to "who can see this site", but a row that
		-- exists and that nothing can display is a row nobody can explain
		-- - and "why did Ali lose access" is a question the panel should
		-- be able to answer.
		--
		-- Owners first, then admins, then viewers, so the person
		-- responsible for the site is at the top of the list rather
		-- than wherever their name happens to sort.
		ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END, u.email`,
		siteID)
	if err != nil {
		return nil, fmt.Errorf("panel: list members: %w", err)
	}
	defer rows.Close()

	members := []Member{}
	for rows.Next() {
		var m Member
		var displayName string
		if err := rows.Scan(&m.SiteID, &m.UserID, &m.Role, &m.Email, &displayName, &m.Disabled,
			&m.CreatedAt, &m.CreatedBy, &m.Expires, &m.Expired); err != nil {
			return nil, fmt.Errorf("panel: scan member: %w", err)
		}
		m.Name = displayName
		if m.Name == "" {
			m.Name = m.Email
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

// Grant is who is giving somebody access to a site, and for how long.
//
// A value rather than two arguments because the two travel together
// everywhere and neither is meaningful without the other: an expiry
// nobody granted has no author, and a grant with no end is a decision
// somebody made rather than a field left out.
type Grant struct {
	// By is the person doing it. nil is the deployment itself - the
	// first-run setup, the installer, an owner claim - which has no role
	// to check and no authority that could have been taken away since.
	By *int64
	// Until ends the membership. nil is the old behaviour: it does not
	// end.
	Until *time.Time
}

// AddMember grants a role, or changes it if a membership already exists.
//
// The actor is checked against their live authority inside the
// transaction that does the writing, because this call can lower a role
// as well as raise one and the two need different questions asked. See
// mayActOnMember.
//
// Re-granting resets the end date to whatever this grant says, including
// back to "no end". A membership that has run out and is given again has
// to start again; carrying the old date forward would produce an access
// that was dead the moment it was handed over.
//
// No page calls this for an account that is not already on the site: see
// RegrantMember, and the test in internal/invariants that holds it.
func (s *Store) AddMember(ctx context.Context, siteID string, userID int64, role Role, g Grant) error {
	return s.grantMember(ctx, siteID, userID, role, g, true)
}

// RegrantMember is AddMember for somebody already on the site: their role
// and end date are given afresh. ErrNotFound when they are not.
//
// The members page reaches a new person through an invitation, whether or
// not their address already has an account. An account proves its address
// only by being signed in to it: whoever opened one under somebody else's
// address would otherwise receive every site that person is added to.
func (s *Store) RegrantMember(ctx context.Context, siteID string, userID int64, role Role, g Grant) error {
	return s.grantMember(ctx, siteID, userID, role, g, false)
}

func (s *Store) grantMember(ctx context.Context, siteID string, userID int64, role Role, g Grant, create bool) error {
	if !role.Valid() {
		return fmt.Errorf("panel: invalid role %q", role)
	}
	if g.Until != nil && role == RoleOwner {
		// The schema refuses this as well. Named here so the refusal
		// arrives as a decision rather than as a constraint violation
		// nobody upstream can tell apart from a broken query.
		return ErrOwnershipCannotExpire
	}
	actor := g.By
	return s.inTx(ctx, func(tx pgx.Tx) error {
		st, err := lockMembership(ctx, tx, siteID, userID)
		if err != nil {
			return err
		}
		if err := mayActOnMember(ctx, tx, actor, siteID, st.current, role); err != nil {
			return err
		}
		if st.current == "" && !create {
			return ErrNotFound
		}
		// Re-granting is the third way to demote somebody, and until this
		// was written it was the way that skipped both other checks: an
		// administrator typing an owner's address with "viewer" beside it
		// left the site with no owner at all. Measured, on a real
		// database, before it was fixed.
		if role != RoleOwner && st.lastOwnerIs(userID) {
			return ErrLastOwner
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO panel_site_members (site_id, user_id, role, created_by, expires_at)
			VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (site_id, user_id) DO UPDATE
			   SET role = EXCLUDED.role, expires_at = EXCLUDED.expires_at`,
			siteID, userID, string(role), actor, g.Until); err != nil {
			return fmt.Errorf("panel: add member: %w", err)
		}
		return nil
	})
}

// ErrLastOwner is returned when removing or demoting the only owner a
// site has.
var ErrLastOwner = errors.New("panel: a site must keep at least one owner")

// ErrNotPermitted is returned when the person making a membership change
// is not allowed to make that particular change - as distinct from not
// being allowed on the page at all, which never gets this far.
var ErrNotPermitted = errors.New("panel: not permitted to change that membership")

// RemoveMember revokes a membership, refusing to remove the last owner.
//
// Both checks happen inside one transaction. Counting owners and then
// deleting in two separate statements would let two administrators each
// see "there are 2 owners" and each remove one, leaving a site nobody
// can administer - a small race, but the kind that only shows up in
// production and cannot be undone from the UI afterwards.
func (s *Store) RemoveMember(ctx context.Context, siteID string, userID int64, actor *int64) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		st, err := lockMembership(ctx, tx, siteID, userID)
		if err != nil {
			return err
		}
		if err := mayActOnMember(ctx, tx, actor, siteID, st.current, ""); err != nil {
			return err
		}
		if st.lastOwnerIs(userID) {
			return ErrLastOwner
		}
		tag, err := tx.Exec(ctx, `DELETE FROM panel_site_members WHERE site_id = $1 AND user_id = $2`, siteID, userID)
		if err != nil {
			return fmt.Errorf("panel: remove member: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// SetMemberRole changes an existing membership's role, with the same
// last-owner protection as removal: demoting the only owner leaves a
// site without one just as surely as deleting them.
func (s *Store) SetMemberRole(ctx context.Context, siteID string, userID int64, role Role, actor *int64) error {
	if !role.Valid() {
		return fmt.Errorf("panel: invalid role %q", role)
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		st, err := lockMembership(ctx, tx, siteID, userID)
		if err != nil {
			return err
		}
		if err := mayActOnMember(ctx, tx, actor, siteID, st.current, role); err != nil {
			return err
		}
		if role != RoleOwner && st.lastOwnerIs(userID) {
			return ErrLastOwner
		}
		// Promoting somebody to owner clears their end date rather than
		// failing on the constraint. Making somebody responsible for a
		// site is a deliberate act by another owner, and refusing it
		// because the person happened to arrive on a temporary grant
		// would be the panel making them start over for no reason. Every
		// other role keeps whatever end date it had: a role change is not
		// a new grant, and silently extending one would be a way to give
		// somebody permanent access without saying so.
		tag, err := tx.Exec(ctx, `
			UPDATE panel_site_members
			   SET role = $3,
			       expires_at = CASE WHEN $3 = 'owner' THEN NULL ELSE expires_at END
			 WHERE site_id = $1 AND user_id = $2`,
			siteID, userID, string(role))
		if err != nil {
			return fmt.Errorf("panel: set member role: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// membershipState is what one locked read tells a membership write: who
// owns this site, and what the person being changed holds today.
type membershipState struct {
	// current is the target's role, empty when they are not a member.
	current Role
	owners  []int64
}

// lastOwnerIs reports whether removing or demoting userID would leave
// the site with nobody who owns it.
func (st membershipState) lastOwnerIs(userID int64) bool {
	return len(st.owners) == 1 && st.owners[0] == userID
}

// lockMembership takes the row locks every membership write needs and
// reads both facts those writes depend on.
//
// One statement rather than two, and the same statement on every path.
// Two transactions that lock the same rows in different orders deadlock;
// here every writer asks for the owner rows and its own target together,
// so the shared rows are always taken in the same scan order. It also
// closes a gap the previous shape had: promoting somebody to owner took
// no lock at all, so a promotion and a demotion could both believe they
// were leaving an owner standing.
//
// Unlike every read that decides access, this one does not filter
// expired memberships, and must not: a writer that cannot see a row that
// has run out cannot give that person access again. The owner census is
// unaffected either way, because the schema forbids an ownership from
// carrying an end date at all.
func lockMembership(ctx context.Context, tx pgx.Tx, siteID string, userID int64) (membershipState, error) {
	rows, err := tx.Query(ctx, `
		SELECT user_id, role FROM panel_site_members
		 WHERE site_id = $1 AND (role = 'owner' OR user_id = $2)
		 FOR UPDATE`, siteID, userID)
	if err != nil {
		return membershipState{}, fmt.Errorf("panel: lock memberships: %w", err)
	}
	defer rows.Close()

	st := membershipState{owners: []int64{}}
	for rows.Next() {
		var id int64
		var role Role
		if err := rows.Scan(&id, &role); err != nil {
			return membershipState{}, fmt.Errorf("panel: scan membership: %w", err)
		}
		if role == RoleOwner {
			st.owners = append(st.owners, id)
		}
		if id == userID {
			st.current = role
		}
	}
	return st, rows.Err()
}

// mayActOnMember decides whether actor may make this change, against the
// authority actor holds right now rather than when the page was drawn.
//
// next is the role being granted, or empty for a removal.
//
// Asked here rather than only in the handler for the reason the
// invitation gives: a decision read before the write and applied after it
// is a decision about a state that may no longer exist. The handler asks
// too, because that is where the sentence the customer reads comes from -
// but the handler's answer is the message and this one is the rule.
func mayActOnMember(ctx context.Context, tx pgx.Tx, actor *int64, siteID string,
	current, next Role) error {

	if actor == nil {
		// The deployment itself. Not a person, so there is no role to
		// read and nothing that could have been revoked; every path that
		// does have a person passes their id.
		return nil
	}
	access, ok := liveAccess(ctx, tx, *actor, siteID)
	if !ok {
		return ErrNotPermitted
	}
	if !access.CanManageMember(current) {
		return ErrNotPermitted
	}
	if next != "" && !access.CanAssign(next) {
		return ErrNotPermitted
	}
	return nil
}

// liveAccess reads one person's authority over one site inside a
// transaction, from the rows as they stand there.
//
// Built rather than fabricated: a Principal assembled by hand is one
// field away from being a fabricated superadmin, so both fields come from
// the database - and a disabled account gets no authority at all,
// whatever its session still believes.
func liveAccess(ctx context.Context, tx pgx.Tx, userID int64, siteID string) (Access, bool) {
	var superadmin bool
	var current *string
	err := tx.QueryRow(ctx, `
		SELECT u.is_superadmin,
		       (SELECT m.role FROM panel_site_members m
		         WHERE m.user_id = u.id AND m.site_id = $2
		           AND `+liveMembership("m")+`)
		  FROM panel_users u
		 WHERE u.id = $1 AND NOT u.disabled`, userID, siteID).
		Scan(&superadmin, &current)
	if err != nil {
		return Access{}, false
	}
	access := Access{Principal: Principal{UserID: userID, Superadmin: superadmin}, SiteID: siteID}
	if current != nil {
		access.Role = Role(*current)
		access.Member = true
	}
	return access, true
}

// inTx runs fn in a transaction, rolling back on error.
func (s *Store) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("panel: begin transaction: %w", err)
	}
	// Rollback after a successful Commit is a no-op that returns
	// ErrTxClosed, so this is safe to defer unconditionally and removes
	// every early-return path's chance of leaking the transaction.
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("panel: commit: %w", err)
	}
	return nil
}
