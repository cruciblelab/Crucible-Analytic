package panel

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/cruciblelab/crucible-analytic/internal/sealed"
)

// How an account's authenticator secret is kept.
//
// The panel has to work out the same six digits the phone does, so it has
// to be able to read the secret back: it cannot be a digest. It is sealed
// with secret_key instead, which is in panel.toml and never in the
// database, so a copy of the database - a dump, a replica, a disk
// snapshot - does not produce anybody's codes.
//
// Three states a stored value can be in, and only two of them open:
//
//   - sealed, and the key opens it;
//   - clear, on a deployment with no secret_key, or one whose rows have
//     not been turned over yet (SealTOTPSecrets);
//   - sealed with a key this panel does not have. The account still has a
//     second factor, and nobody can check a code against it. It is never
//     treated as absent: a changed file must not be a way round it.

// ErrTOTPUnreadable means an account's second factor is stored and this
// panel's secret_key does not open it.
var ErrTOTPUnreadable = errors.New("panel: the stored second-factor secret cannot be opened with this secret_key")

// totpLabel binds a sealed secret to its column and its account, so a
// value copied from one row into another does not open there. Changing it
// makes every stored secret unreadable.
func totpLabel(userID int64) string {
	return "panel_users.totp_secret:" + strconv.FormatInt(userID, 10)
}

// OpenTOTP returns an account's authenticator secret, "" when it has none.
func OpenTOTP(key sealed.Key, u User) (string, error) {
	if !sealed.IsSealed(u.StoredTOTP) {
		return u.StoredTOTP, nil
	}
	secret, err := key.Open(totpLabel(u.ID), u.StoredTOTP)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrTOTPUnreadable, err)
	}
	return secret, nil
}

// SetTOTPSecret enables two-factor authentication, or disables it when
// secret is empty.
//
// It takes the secret itself and seals it here, for SaveMailAccount's
// reason: a caller that had to seal is a caller that can forget. With no
// key it is stored in clear, as it was before 2026-12-25, and Health says
// so. Refusing instead would leave those deployments with no second factor
// at all, which protects less.
func (s *Store) SetTOTPSecret(ctx context.Context, key sealed.Key, userID int64, secret string) error {
	stored := secret
	if secret != "" && key.IsSet() {
		var err error
		if stored, err = key.Seal(totpLabel(userID), secret); err != nil {
			return fmt.Errorf("panel: sealing a second-factor secret: %w", err)
		}
	}
	return s.exec(ctx, "set totp secret", `UPDATE panel_users SET totp_secret = $2 WHERE id = $1`, userID, stored)
}

// SealTOTPSecrets seals the secrets that are stored in clear and returns
// how many it sealed: rows from before 2026-12-25, from before the
// deployment had a key, or from a restored backup.
//
// Who is signed in stays signed in; see credentialStamp.
func (s *Store) SealTOTPSecrets(ctx context.Context, key sealed.Key) (int, error) {
	if !key.IsSet() {
		return 0, nil
	}
	users, err := s.ListUsers(ctx)
	if err != nil {
		return 0, err
	}
	sealedNow := 0
	for _, u := range users {
		if !u.HasTOTP() || sealed.IsSealed(u.StoredTOTP) {
			continue
		}
		changed, err := s.sealTOTP(ctx, key, u)
		if err != nil {
			return sealedNow, err
		}
		if changed {
			sealedNow++
		}
	}
	return sealedNow, nil
}

// sealTOTP seals one account's clear secret, if it is still the one that
// was read. Without that condition an account whose owner turned the
// second factor off a moment ago would have it back.
func (s *Store) sealTOTP(ctx context.Context, key sealed.Key, u User) (bool, error) {
	box, err := key.Seal(totpLabel(u.ID), u.StoredTOTP)
	if err != nil {
		return false, fmt.Errorf("panel: sealing a second-factor secret: %w", err)
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE panel_users SET totp_secret = $2 WHERE id = $1 AND totp_secret = $3`, u.ID, box, u.StoredTOTP)
	if err != nil {
		return false, fmt.Errorf("panel: storing a sealed second-factor secret: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// TOTPStates counts the accounts with a second factor by how its secret
// is stored.
type TOTPStates struct{ Enrolled, Clear, Unreadable int }

// TOTPStates reads them. The unreadable are found by trying: a stored
// value and one that opens look the same until somebody's code fails.
func (s *Store) TOTPStates(ctx context.Context, key sealed.Key) (TOTPStates, error) {
	users, err := s.ListUsers(ctx)
	if err != nil {
		return TOTPStates{}, err
	}
	var st TOTPStates
	for _, u := range users {
		if !u.HasTOTP() {
			continue
		}
		st.Enrolled++
		if !sealed.IsSealed(u.StoredTOTP) {
			st.Clear++
		} else if _, err := OpenTOTP(key, u); err != nil {
			st.Unreadable++
		}
	}
	return st, nil
}
