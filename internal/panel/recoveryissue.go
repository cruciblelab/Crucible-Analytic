package panel

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/cruciblelab/crucible-analytic/internal/devgate"
)

// C7.2's second net (B3h): the operator issues a one-time recovery code
// for a member who has lost both their phone and their codes.
//
// # Why it is here now
//
// It was decided with the codes themselves (C7.2, 2026-08-26: "the
// operator link, the second net for somebody who has lost their codes
// too") and written up as done: the commit said "the operator
// regenerates the codes and hands one over", KURULUM said "regenerate
// their codes from the member list", and the second-factor page told
// people to ask the site's owner to reset their second factor. None of it
// existed - GenerateRecoveryCodes had one caller, the account page, for
// the person themselves - and somebody who lost both could not get back
// in at all. Measured on 2026-09-28.
//
// # One code, not a set
//
// "Hands one over" is taken literally. A set of eight shown to the
// operator leaves seven live credentials to somebody else's account in
// whatever the operator copied them into, long after the person is back
// in - and the operator's own access ends with the developer session,
// while the codes would not. One code, used once, leaves nothing behind:
// the person signs in with it, has no codes left, and is sent to the
// account page that says so and mints their own.
//
// # Who, and behind what
//
// The operator: superadmin authority, which in practice is a developer
// session - no path in the product creates a superadmin account, and a
// developer session exists only once an owner has approved it (or the
// owner's standing policy admits it). Not the site's owner: the code
// opens the account, and the account may belong to other sites too; an
// owner of one who could mint it could walk into the others.
//
// And behind the developer password, asked every time, like every other
// operation that mints something a session could not take back: a
// session somebody else is holding - a shared machine, a stolen cookie -
// must not be able to print a working credential for another person's
// account. It is the reason the account page asks for the current
// password before issuing one's own.

// # And at the server, for whoever nobody can reach from the panel
//
// A developer session needs an owner's approval. The one person that
// leaves out is a sole owner who lost everything: nobody is left to
// approve (PLAN decision 5, #26). IssueRecoveryCodeFromShell is their way
// back, and it opens nothing a shell on the server could not already
// write into this table. What it adds is that the ordinary way there asks
// for the developer password, ends after a day, and is on a page the
// owner reads (handedkeys.go).

// IssuedCodeTTL is how long a code somebody else handed over works. It is
// a key to the account in whatever it was sent through, and making
// another one costs a command.
const IssuedCodeTTL = 24 * time.Hour

// RecoveryIssueGateAction is the developer password's action for issuing
// somebody else's recovery code.
const RecoveryIssueGateAction = "recovery:issue"

var (
	// ErrIssueNeedsOperator is a request from somebody without the
	// operator's authority.
	ErrIssueNeedsOperator = errors.New("panel: only the operator may issue a recovery code for somebody else")
	// ErrIssueNeedsPassword is a request without the developer password.
	ErrIssueNeedsPassword = errors.New("panel: issuing somebody's recovery code needs the developer password")
	// ErrAccountDisabled is a code asked for an account that is switched
	// off. Said only at the server: the sign-in pages never tell.
	ErrAccountDisabled = errors.New("panel: that account is disabled")
)

// Issued is somebody's one-time recovery code, in the clear - the only
// time it exists in readable form.
type Issued struct {
	Email     string
	Code      string
	ExpiresAt time.Time
}

// IssueRecoveryCode replaces one member's unused recovery codes with a
// single fresh one, for the operator to hand over.
//
// The member must hold a live membership of this site: the operator acts
// from a site's member list, and a site's list is not a way to reach
// somebody who does not belong to it. The old codes stop working the
// moment this commits, which is the point - one of them may be why the
// person is asking.
//
// The audit entry is written inside the same transaction: a code minted
// for another person's account with no record of who minted it cannot
// commit.
func (s *Store) IssueRecoveryCode(ctx context.Context, siteID string, actor Principal,
	auth devgate.Authorization, userID int64) (Issued, error) {

	if !actor.Superadmin {
		return Issued{}, ErrIssueNeedsOperator
	}
	if !auth.Authorizes(RecoveryIssueGateAction) {
		return Issued{}, ErrIssueNeedsPassword
	}

	var out Issued
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT u.email FROM panel_users u
			  JOIN panel_site_members m ON m.user_id = u.id
			 WHERE m.site_id = $1 AND u.id = $2 AND `+liveMembership("m")+`
			   FOR UPDATE OF u`, siteID, userID).Scan(&out.Email)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("panel: find the member: %w", err)
		}
		if err := issueCode(ctx, tx, userID, &out); err != nil {
			return err
		}
		entry := AuditEntry{
			ActorKind: actor.Kind, ActorLabel: actor.Label,
			Action: ActionRecoveryCodesIssued, SiteID: siteID, Target: out.Email,
			Detail: map[string]any{"for": out.Email, "count": 1, "self": false},
		}
		if actor.UserID != 0 {
			id := actor.UserID
			entry.ActorID = &id
		}
		_, err = recordIn(ctx, tx, entry)
		return err
	})
	if err != nil {
		return Issued{}, err
	}
	return out, nil
}

// issueCode replaces an account's unused codes with one that ends.
//
// created_by names an account, and the operator has none: a developer
// session is not a row in panel_users. It stays NULL, the end date marks
// the code as handed over, and the caller's audit entry says who by.
func issueCode(ctx context.Context, tx pgx.Tx, userID int64, out *Issued) error {
	code, err := newRecoveryCode()
	if err != nil {
		return err
	}
	if err := clearUnusedCodes(ctx, tx, userID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO panel_recovery_codes (user_id, sha256, expires_at)
		VALUES ($1, $2, now() + $3::interval)
		RETURNING expires_at`,
		userID, hashToken(code), seconds(IssuedCodeTTL)).Scan(&out.ExpiresAt); err != nil {
		return fmt.Errorf("panel: store the issued recovery code: %w", err)
	}
	out.Code = code
	return nil
}

// IssueRecoveryCodeFromShell is IssueRecoveryCode for somebody at the
// server's shell: any account, by its address, with the same password.
//
// One record on every site the account belongs to, because each of those
// sites' owners has a stake in who can open it; an account that belongs
// to none gets one record of its own.
func (s *Store) IssueRecoveryCodeFromShell(ctx context.Context, auth devgate.Authorization,
	email string) (Issued, error) {

	if !auth.Authorizes(RecoveryIssueGateAction) {
		return Issued{}, ErrIssueNeedsPassword
	}
	var out Issued
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var userID int64
		var disabled bool
		err := tx.QueryRow(ctx,
			`SELECT id, email, disabled FROM panel_users WHERE email = $1 FOR UPDATE`,
			NormalizeEmail(email)).Scan(&userID, &out.Email, &disabled)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("panel: find the account: %w", err)
		}
		if disabled {
			return ErrAccountDisabled
		}
		if err := issueCode(ctx, tx, userID, &out); err != nil {
			return err
		}
		rows, err := tx.Query(ctx,
			`SELECT m.site_id FROM panel_site_members m WHERE m.user_id = $1 AND `+liveMembership("m"), userID)
		if err != nil {
			return fmt.Errorf("panel: the account's sites: %w", err)
		}
		sites, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return fmt.Errorf("panel: the account's sites: %w", err)
		}
		if len(sites) == 0 {
			sites = []string{""}
		}
		for _, site := range sites {
			if _, err := recordIn(ctx, tx, AuditEntry{
				ActorKind: PrincipalDeveloper, ActorLabel: shellLabel,
				Action: ActionRecoveryCodesIssued, SiteID: site, Target: out.Email,
				Detail: map[string]any{"for": out.Email, "count": 1, "self": false},
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Issued{}, err
	}
	return out, nil
}
