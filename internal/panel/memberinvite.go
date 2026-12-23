package panel

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Inviting a colleague: the gap the panel has been admitting to.
//
// Adding a member has always required an account that already existed,
// and the page said so in as many words - "davet e-postası henüz
// eklenmedi". So the only way anybody got an account was an owner claim
// minted at a shell, which is right for the person who owns the
// deployment and absurd for the third person in a marketing team.
//
// # Why this is its own table and its own token, and why neither is new
//
// The shape is panel_owner_claims': a row, a SHA-256, an expiry, a
// single atomic redemption. That pattern is written four times in this
// schema already (API tokens, developer access, owner claims, recovery
// codes) and a fifth spelling of it would be a fifth thing to get
// wrong. What differs is what is being granted - one site, one role,
// decided by somebody who already has authority over that site.
//
// # What the invitee cannot do
//
// Choose their role, their site, or their address. All three live on the
// row and are read from it at redemption; nothing the accepting form
// sends is consulted for any of them. The one thing they choose is their
// password, and their display name.
//
// *İstemciye güvenme, sadece sunucuya güven.*
//
// # The hole this closes that a first draft would not have
//
// Authority is asked for twice: when the invitation is minted, and again
// when it is used. Without the second, an admin mints an owner
// invitation, is demoted, and the link still produces an owner - a
// privilege escalation that survives the demotion that was supposed to
// end it. See RedeemMemberInvite, and RevokeMemberInvitesBy for the
// other half.

// DefaultMemberInviteTTL is how long an invitation stays usable.
//
// A week, the same as an owner claim and for the same reason: this link
// travels by mail or by message to somebody who is not sitting at a
// terminal waiting for it, and it has to survive a weekend without
// becoming a standing key.
const DefaultMemberInviteTTL = 7 * 24 * time.Hour

// MaxOpenInvitesPerSite bounds how many invitations one site may have
// outstanding.
//
// A product limit rather than a security one, and the number is chosen
// for the page: a list of five hundred unaccepted invitations is not a
// list anybody reads, and a site that has reached fifty has a problem
// that minting a fifty-first does not solve.
//
// It is not a rate limit, and it is not pretending to be one. Whoever
// can mint these already holds CapManageMembers on the site and can
// already reach the password-reset flow, so the deployment's mail server
// is not newly exposed by this feature. A real throttle belongs with
// that older surface rather than bolted onto the newer one.
const MaxOpenInvitesPerSite = 50

// ErrTooManyInvites is returned when a site is already at the cap.
var ErrTooManyInvites = errors.New("panel: too many open invitations")

// ErrInviteInvalid covers every way redeeming can fail: unknown,
// expired, withdrawn, already used, or minted by somebody who has since
// lost the authority to have minted it.
//
// One error for all of them, like ErrClaimInvalid: telling a guesser
// that a guess was once real is telling them something.
var ErrInviteInvalid = errors.New("panel: that invitation link is not valid")

// ErrOwnershipCannotExpire is returned when somebody tries to give an
// ownership an end date. The schema refuses it as well; this is so the
// refusal has a name before it reaches a constraint violation.
var ErrOwnershipCannotExpire = errors.New("panel: an ownership cannot be temporary")

// MemberInvite is one invitation to one site.
type MemberInvite struct {
	ID           int64
	SiteID       string
	Role         Role
	Email        string
	CreatedAt    time.Time
	CreatedLabel string
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	UsedAt       *time.Time
	// GrantDays is how long the membership lasts once accepted, zero
	// when it does not end.
	//
	// Days rather than a date because the clock starts at acceptance:
	// somebody inviting a contractor for a month means a month of work,
	// not a month minus however long the invitation sat in an inbox.
	GrantDays int
}

// openInvitation is the one condition that decides whether an invitation
// can still be accepted, and every query that asks uses it.
//
// It replaced a Go method on MemberInvite that asked the same question
// against the panel process's own clock. Two clocks answering one
// question is how a page comes to show a link as dead that the database
// would still take, or the reverse - and the method is gone rather than
// left unused, because a predicate sitting in the drawer is a predicate
// somebody reaches for.
//
// Deliberately not parameterised by alias: every query that uses it
// reads panel_member_invites and nothing else, so there is no second
// table for a bare column name to resolve against.
const openInvitation = `(used_at IS NULL AND revoked_at IS NULL AND expires_at > now())`

const memberInviteColumns = `id, site_id, role, email, created_at, created_label,
	expires_at, revoked_at, used_at, coalesce(grant_days, 0)`

func scanMemberInvite(row pgx.Row) (MemberInvite, error) {
	var i MemberInvite
	err := row.Scan(&i.ID, &i.SiteID, &i.Role, &i.Email, &i.CreatedAt,
		&i.CreatedLabel, &i.ExpiresAt, &i.RevokedAt, &i.UsedAt, &i.GrantDays)
	return i, err
}

// CreateMemberInvite mints an invitation and returns the raw token.
//
// The token is returned once and never again: only its SHA-256 is
// stored. Losing it means minting another, which the members page offers
// beside the invitation it replaces.
//
// The caller has already been asked whether it may assign this role -
// see Access.CanAssign - and RedeemMemberInvite asks again.
// grantDays is how long the membership should last once accepted; zero
// means it does not end. An ownership cannot be temporary, here as in the
// schema: refusing it at both ends means the constraint over there is
// never the first thing that says so.
func (s *Store) CreateMemberInvite(ctx context.Context, siteID string, email string,
	role Role, by Principal, ttl time.Duration, grantDays int) (string, MemberInvite, error) {

	if siteID == "" {
		return "", MemberInvite{}, errors.New("panel: an invitation needs a site")
	}
	if !role.Valid() {
		return "", MemberInvite{}, fmt.Errorf("panel: %q is not a role", role)
	}
	if grantDays < 0 {
		return "", MemberInvite{}, fmt.Errorf("panel: %d is not a number of days", grantDays)
	}
	if grantDays > 0 && role == RoleOwner {
		return "", MemberInvite{}, ErrOwnershipCannotExpire
	}
	email = NormalizeEmail(email)
	if email == "" {
		return "", MemberInvite{}, errors.New("panel: an invitation needs an email address")
	}
	if !UsableEmail(email) {
		return "", MemberInvite{}, ErrEmailUnusable
	}
	if ttl <= 0 {
		ttl = DefaultMemberInviteTTL
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", MemberInvite{}, fmt.Errorf("panel: draw invitation token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)

	var actorID any
	if by.UserID != 0 {
		actorID = by.UserID
	}

	// Minting replaces any open invitation to the same address on the
	// same site, in the same transaction that creates the new one.
	//
	// Two live links to one person is the state nobody wants: the
	// invitee has two, neither page says which is current, and
	// withdrawing "the invitation" leaves the other one working. It is
	// also what makes "I lost the link" answerable without a second
	// button - inviting them again is the answer.
	var invite MemberInvite
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var open int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM panel_member_invites
			 WHERE site_id = $1 AND email <> $2
			   AND `+openInvitation, siteID, email).Scan(&open); err != nil {
			return fmt.Errorf("panel: count invitations: %w", err)
		}
		if open >= MaxOpenInvitesPerSite {
			return ErrTooManyInvites
		}
		if _, err := tx.Exec(ctx, `
			UPDATE panel_member_invites SET revoked_at = now()
			 WHERE site_id = $1 AND email = $2
			   AND used_at IS NULL AND revoked_at IS NULL`, siteID, email); err != nil {
			return fmt.Errorf("panel: replace invitation: %w", err)
		}
		var err error
		var days any
		if grantDays > 0 {
			days = grantDays
		}
		invite, err = scanMemberInvite(tx.QueryRow(ctx, `
			INSERT INTO panel_member_invites
			  (sha256, site_id, role, email, created_by, created_label, expires_at, grant_days)
			VALUES ($1, $2, $3, $4, $5, $6, now() + $7::interval, $8)
			RETURNING `+memberInviteColumns,
			hashToken(token), siteID, string(role), email, actorID, by.Label,
			fmt.Sprintf("%d seconds", int(ttl.Seconds())), days))
		if err != nil {
			return fmt.Errorf("panel: create invitation: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", MemberInvite{}, err
	}
	return token, invite, nil
}

// LookupMemberInvite reads an open invitation by its raw token.
//
// Read-only, for rendering the page that asks for a password. It proves
// nothing on its own - RedeemMemberInvite re-checks everything inside
// the transaction that consumes it - because a check here and a write
// later is a gap two tabs can both fit through.
//
// # Whose clock decides
//
// The database's, here as at redemption. This used to compare the
// invitation's expiry against the panel process's own clock, which is
// the same shape of divergence C9.3 removed from the membership expiry:
// the page deciding with one clock and the write deciding with another.
// Nothing dangerous came of it - redemption is gated in SQL, so a
// panel running fast could only refuse a link that still worked, never
// accept one that did not - but "the page is wrong in the harmless
// direction" is a thing to have measured rather than a thing to hope for,
// and one clock is simpler than two.
func (s *Store) LookupMemberInvite(ctx context.Context, token string) (MemberInvite, error) {
	if token == "" {
		return MemberInvite{}, ErrInviteInvalid
	}
	invite, err := scanMemberInvite(s.pool.QueryRow(ctx, `
		SELECT `+memberInviteColumns+`
		  FROM panel_member_invites
		 WHERE sha256 = $1 AND `+openInvitation, hashToken(token)))
	if errors.Is(err, pgx.ErrNoRows) {
		return MemberInvite{}, ErrInviteInvalid
	}
	if err != nil {
		return MemberInvite{}, fmt.Errorf("panel: read invitation: %w", err)
	}
	return invite, nil
}

// ErrInviteNeedsAccount is returned when an invitation to an address that
// already has an account is accepted by anybody but that account.
//
// Not folded into ErrInviteInvalid: the link is good and the person is
// one sign-in away from using it, which the page says.
var ErrInviteNeedsAccount = errors.New("panel: that address has an account; sign in with it to accept")

// Redemption is what accepting an invitation produced.
type Redemption struct {
	User   User
	Invite MemberInvite
	// Codes are the new account's recovery codes, in the clear and for the
	// only time they exist that way. Empty when an account that already
	// existed accepted: it has its own.
	Codes []string
}

// RedeemMemberInvite turns an invitation into an account and a membership,
// in one transaction.
//
// Only for an address without an account. One that has an account accepts
// through AcceptMemberInvite, signed in: this link is printed on the
// inviter's screen, so holding it proves nothing about the address. It
// used to grant the existing account the membership either way, and the
// members page used to skip the invitation altogether - so whoever had
// opened an account under somebody else's address was handed every site
// that person was later invited to (measured, PLAN §X2).
//
// The recovery codes are minted here for the reason RedeemOwnerClaim
// gives: an account that starts without them has no way back in, and
// nobody notices until the day it matters.
func (s *Store) RedeemMemberInvite(ctx context.Context, token, displayName, passwordHash string,
	from netip.Addr) (Redemption, error) {

	if passwordHash == "" {
		return Redemption{}, ErrInviteInvalid
	}
	codes, err := newRecoveryCodes()
	if err != nil {
		return Redemption{}, err
	}
	got, err := s.redeemInvite(ctx, token, from, func(tx pgx.Tx, invite MemberInvite) (User, error) {
		// scanUser turns "no rows" into ErrNotFound, so that is what is
		// asked for here. Reading pgx.ErrNoRows instead would never match.
		_, err := scanUser(tx.QueryRow(ctx,
			`SELECT `+userColumns+` FROM panel_users WHERE email = $1`, invite.Email))
		if err == nil {
			return User{}, ErrInviteNeedsAccount
		}
		if !errors.Is(err, ErrNotFound) {
			return User{}, fmt.Errorf("panel: look up invited address: %w", err)
		}
		user, err := scanUser(tx.QueryRow(ctx, `
			INSERT INTO panel_users (email, display_name, password_hash, is_superadmin)
			VALUES ($1, $2, $3, FALSE)
			RETURNING `+userColumns,
			invite.Email, displayName, passwordHash))
		if err != nil {
			return User{}, fmt.Errorf("panel: create member: %w", err)
		}
		return user, storeRecoveryCodes(ctx, tx, user.ID, 0, codes)
	})
	if err != nil {
		return Redemption{}, err
	}
	got.Codes = codes
	return got, nil
}

// AcceptMemberInvite adds the invitation's site to the account that is
// signed in, when the invitation is for that account.
func (s *Store) AcceptMemberInvite(ctx context.Context, token string, userID int64,
	from netip.Addr) (Redemption, error) {

	return s.redeemInvite(ctx, token, from, func(tx pgx.Tx, invite MemberInvite) (User, error) {
		user, err := scanUser(tx.QueryRow(ctx,
			`SELECT `+userColumns+` FROM panel_users WHERE id = $1 AND NOT disabled`, userID))
		if errors.Is(err, ErrNotFound) || (err == nil && user.Email != invite.Email) {
			return User{}, ErrInviteNeedsAccount
		}
		if err != nil {
			return User{}, fmt.Errorf("panel: look up accepting account: %w", err)
		}
		return user, nil
	})
}

// redeemInvite consumes an invitation and grants its membership to the
// account that whose returns.
//
// # The order, and why it is this order
//
// Consume first. A row another transaction has already taken does not
// match the UPDATE, so the second caller gets no rows and stops before
// creating anything - which is how two tabs opened at once produce one
// member rather than two. Every refusal below rolls that back with the
// rest, so a refused attempt does not spend the link.
//
// # Authority is asked again here
//
// The role on the row was checked when it was minted. Between then and
// now the person who minted it may have been demoted or removed, and an
// invitation that still grants what they could no longer grant is a
// privilege escalation that outlives the demotion.
func (s *Store) redeemInvite(ctx context.Context, token string, from netip.Addr,
	whose func(pgx.Tx, MemberInvite) (User, error)) (Redemption, error) {

	if token == "" {
		return Redemption{}, ErrInviteInvalid
	}
	var got Redemption
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var invite MemberInvite
		var inviterID *int64
		err := tx.QueryRow(ctx, `
			UPDATE panel_member_invites
			   SET used_at = now(), used_from = $2
			 WHERE sha256 = $1 AND `+openInvitation+`
			RETURNING `+memberInviteColumns+`, created_by`,
			hashToken(token), addrOrNull(from),
		).Scan(&invite.ID, &invite.SiteID, &invite.Role, &invite.Email, &invite.CreatedAt,
			&invite.CreatedLabel, &invite.ExpiresAt, &invite.RevokedAt, &invite.UsedAt,
			&invite.GrantDays, &inviterID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInviteInvalid
		}
		if err != nil {
			return fmt.Errorf("panel: consume invitation: %w", err)
		}
		if !inviterMayStillGrant(ctx, tx, inviterID, invite) {
			return ErrInviteInvalid
		}
		user, err := whose(tx, invite)
		if err != nil {
			return err
		}

		// DO NOTHING, not DO UPDATE. An invitation gives access; it is
		// not a way to take any away. Overwriting the role would mean an
		// administrator could invite the site's owner as a viewer and
		// demote them. Measured on a real database: the site was left
		// with no owner at all.
		//
		// The clock starts here, not when the invitation was minted. An
		// invitation that sat in an inbox for three days still grants the
		// number of days it promised.
		var until any
		if invite.GrantDays > 0 {
			until = time.Now().Add(time.Duration(invite.GrantDays) * 24 * time.Hour)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO panel_site_members (site_id, user_id, role, created_by, expires_at)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (site_id, user_id) DO NOTHING`,
			invite.SiteID, user.ID, string(invite.Role), inviterID, until); err != nil {
			return fmt.Errorf("panel: grant membership: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`UPDATE panel_member_invites SET used_by = $2 WHERE id = $1`,
			invite.ID, user.ID); err != nil {
			return fmt.Errorf("panel: record invitation use: %w", err)
		}
		got = Redemption{User: user, Invite: invite}
		return nil
	})
	if err != nil {
		return Redemption{}, err
	}
	return got, nil
}

// inviterMayStillGrant answers whether whoever minted an invitation could
// mint it again today.
//
// Read inside the redeeming transaction, against the rule the members page
// uses. An invitation the operator minted has nobody to ask: a developer
// session runs the deployment, and until this said so none of its
// invitations could ever be accepted.
func inviterMayStillGrant(ctx context.Context, tx pgx.Tx, inviterID *int64, invite MemberInvite) bool {
	if inviterID == nil {
		return mintedByOperator(invite.CreatedLabel)
	}
	access, ok := liveAccess(ctx, tx, *inviterID, invite.SiteID)
	return ok && access.CanAssign(invite.Role)
}

// mintedByOperator tells the two ways an invitation comes to name no
// account apart: minted from a shell or a developer session, or by a
// person whose account has since been deleted (ON DELETE SET NULL). The
// label is written by the server from the principal - an address for a
// person, a word for the operator - and an invitation nobody can be asked
// about is one nobody authorised.
func mintedByOperator(label string) bool { return !strings.Contains(label, "@") }

// OpenMemberInvites lists the invitations for one site that nobody has
// accepted yet.
//
// Shown under the members themselves so a second invitation to the same
// address is a deliberate choice rather than a surprise, and so
// withdrawing one is possible without a shell.
func (s *Store) OpenMemberInvites(ctx context.Context, siteID string) ([]MemberInvite, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+memberInviteColumns+`
		  FROM panel_member_invites
		 WHERE site_id = $1 AND `+openInvitation+`
		 ORDER BY created_at DESC`, siteID)
	if err != nil {
		return nil, fmt.Errorf("panel: list invitations: %w", err)
	}
	defer rows.Close()

	var out []MemberInvite
	for rows.Next() {
		invite, err := scanMemberInvite(rows)
		if err != nil {
			return nil, fmt.Errorf("panel: read invitation: %w", err)
		}
		out = append(out, invite)
	}
	return out, rows.Err()
}

// RevokeMemberInvite withdraws one invitation.
//
// Marked rather than deleted: "this was withdrawn on that date" is a
// fact somebody may need, and a row that vanishes cannot state it.
func (s *Store) RevokeMemberInvite(ctx context.Context, id int64, siteID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE panel_member_invites SET revoked_at = now()
		 WHERE id = $1 AND site_id = $2 AND used_at IS NULL AND revoked_at IS NULL`,
		id, siteID)
	if err != nil {
		return fmt.Errorf("panel: withdraw invitation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RevokeMemberInvitesBy withdraws every open invitation one person
// minted for one site.
//
// Called when they are demoted or removed. Redemption re-checks the
// inviter's authority anyway, so this is not what makes the rule true -
// it is what makes it visible. Without it the members page would keep
// listing invitations that are already dead, and the invitee would find
// out by clicking.
func (s *Store) RevokeMemberInvitesBy(ctx context.Context, userID int64, siteID string) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE panel_member_invites SET revoked_at = now()
		 WHERE created_by = $1 AND site_id = $2
		   AND used_at IS NULL AND revoked_at IS NULL`, userID, siteID)
	if err != nil {
		return 0, fmt.Errorf("panel: withdraw invitations: %w", err)
	}
	return tag.RowsAffected(), nil
}
