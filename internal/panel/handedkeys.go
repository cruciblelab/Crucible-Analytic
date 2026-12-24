package panel

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
)

// What the operator handed out: an owner's invitation or a one-time code
// for an account, made at the server's shell or in a developer session.
//
// Both are ways into the deployment that an owner did not make. The rule
// is that a developer's own access waits for the owner's yes; these cannot
// wait for it, because they exist for the day no owner can say it. So they
// are shown instead: every open one to whoever speaks for the deployment,
// with a button that ends it, and to the person whose account it opens.

// HandedKeyKind is what was handed out.
type HandedKeyKind string

const (
	// HandedOwnerLink is an invitation to become an owner.
	HandedOwnerLink HandedKeyKind = "davet"
	// HandedCode is a one-time recovery code for an existing account.
	HandedCode HandedKeyKind = "kod"
)

// HandedKey is one of them, without the key.
type HandedKey struct {
	Kind      HandedKeyKind
	ID        int64
	Email     string
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
	UsedFrom  *netip.Addr
	// Open is whether it still opens something, by the condition
	// WithdrawHandedKey acts on.
	Open bool
}

// operatorClaim is an invitation no account made; mintedByOperator is the
// same reading of the label in Go. waitingCode is a handed-over code nobody
// has used yet; openClaim is the same for an invitation (ownerclaim.go).
const (
	operatorClaim = `created_by IS NULL AND created_label NOT LIKE '%@%'`
	waitingCode   = `used_at IS NULL AND expires_at > now()`
)

// HandedKeys lists what the operator handed out, newest first.
func (s *Store) HandedKeys(ctx context.Context, limit int) ([]HandedKey, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT 'davet' AS kind, id, email, created_at, expires_at, used_at, used_from, `+openClaim+` AS open
		  FROM panel_owner_claims WHERE `+operatorClaim+`
		 UNION ALL
		SELECT 'kod', c.id, u.email, c.created_at, c.expires_at, c.used_at, c.used_from,
		       c.used_at IS NULL AND c.expires_at > now()
		  FROM panel_recovery_codes c JOIN panel_users u ON u.id = c.user_id
		 WHERE c.expires_at IS NOT NULL
		 ORDER BY created_at DESC, id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("panel: list what the operator handed out: %w", err)
	}
	keys, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (HandedKey, error) {
		var k HandedKey
		err := row.Scan(&k.Kind, &k.ID, &k.Email, &k.CreatedAt, &k.ExpiresAt, &k.UsedAt, &k.UsedFrom, &k.Open)
		return k, err
	})
	if err != nil {
		return nil, fmt.Errorf("panel: list what the operator handed out: %w", err)
	}
	return keys, nil
}

// CountOpenHandedKeys counts the ones still waiting, for the banner.
func (s *Store) CountOpenHandedKeys(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM panel_owner_claims WHERE `+operatorClaim+` AND `+openClaim+`)
		     + (SELECT count(*) FROM panel_recovery_codes WHERE `+waitingCode+`)`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("panel: count what the operator handed out: %w", err)
	}
	return n, nil
}

// IssuedCodeUntil is when the open code the operator made for this account
// ends, or the zero time when there is none.
func (s *Store) IssuedCodeUntil(ctx context.Context, userID int64) (time.Time, error) {
	var until *time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT max(expires_at) FROM panel_recovery_codes WHERE user_id = $1 AND `+waitingCode,
		userID).Scan(&until)
	if err != nil {
		return time.Time{}, fmt.Errorf("panel: is there a code made for this account: %w", err)
	}
	if until == nil {
		return time.Time{}, nil
	}
	return *until, nil
}

// WithdrawHandedKey ends one before it is used. Its end date moves to now
// and the row stays, so the page still says it existed.
//
// Only what the operator handed out: a person's own recovery code has no
// end date and an account's own invitation has a name on it, and neither
// matches here whatever id a form carries.
func (s *Store) WithdrawHandedKey(ctx context.Context, kind HandedKeyKind, id int64, by User) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		entry := AuditEntry{ActorKind: PrincipalUser, ActorID: &by.ID, ActorLabel: by.Email}
		var err error
		switch kind {
		case HandedOwnerLink:
			entry.Action = ActionOwnerClaimWithdrawn
			entry.Detail = map[string]any{"claim_id": id}
			err = tx.QueryRow(ctx, `
				UPDATE panel_owner_claims SET expires_at = now()
				 WHERE id = $1 AND `+operatorClaim+` AND `+openClaim+`
				RETURNING email`, id).Scan(&entry.Target)
		case HandedCode:
			entry.Action = ActionRecoveryCodeWithdrawn
			err = tx.QueryRow(ctx, `
				WITH ended AS (
					UPDATE panel_recovery_codes SET expires_at = now()
					 WHERE id = $1 AND `+waitingCode+`
					RETURNING user_id)
				SELECT u.email FROM ended JOIN panel_users u ON u.id = ended.user_id`, id).Scan(&entry.Target)
		default:
			return ErrNotFound
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("panel: withdraw what the operator handed out: %w", err)
		}
		_, err = recordIn(ctx, tx, entry)
		return err
	})
}
