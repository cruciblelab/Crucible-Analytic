//go:build integration

package panel

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/sealed"
)

func storedTOTP(t *testing.T, s *Store, id int64) User {
	t.Helper()
	u, err := s.UserByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestStore_RealDB_TheSecondFactorIsSealedWhenItIsStored(t *testing.T) {
	ns := "panel-totpseal"
	s := newTestStore(t, ns)
	ctx := context.Background()
	key, secret := mailKey(t), newSecret(t)

	user := mustUser(t, s, ns, "user", false)
	if err := s.SetTOTPSecret(ctx, key, user.ID, secret); err != nil {
		t.Fatal(err)
	}
	got := storedTOTP(t, s, user.ID)
	if strings.Contains(got.StoredTOTP, secret) || !sealed.IsSealed(got.StoredTOTP) {
		t.Fatalf("stored %q; the column holds the secret itself", got.StoredTOTP)
	}
	if opened, err := OpenTOTP(key, got); err != nil || opened != secret {
		t.Fatalf("opened %q, %v; want what was stored", opened, err)
	}

	// Off is off, not a sealed nothing that reads as "on".
	if err := s.SetTOTPSecret(ctx, key, user.ID, ""); err != nil {
		t.Fatal(err)
	}
	if storedTOTP(t, s, user.ID).HasTOTP() {
		t.Error("turning it off left the account asking for a code")
	}

	// One account's row pasted into another's is not that account's
	// factor: somebody who can write the column cannot hand an account an
	// authenticator they hold.
	other := mustUser(t, s, ns, "other", false)
	got.ID = other.ID
	if _, err := OpenTOTP(key, got); !errors.Is(err, ErrTOTPUnreadable) {
		t.Errorf("another account's sealed secret opened: %v", err)
	}

	// No key, no sealing: stored as it always was, and Health says so.
	if err := s.SetTOTPSecret(ctx, sealed.Key{}, other.ID, secret); err != nil {
		t.Fatal(err)
	}
	if opened, err := OpenTOTP(sealed.Key{}, storedTOTP(t, s, other.ID)); err != nil || opened != secret {
		t.Errorf("without a key: %q, %v", opened, err)
	}
}

// The rows a deployment already has. The panel turns them over by itself,
// and nobody is signed out for it: a session is stamped with the secret,
// not with how it is stored.
func TestStore_RealDB_ClearSecondFactorsAreSealedAndNobodyIsSignedOut(t *testing.T) {
	ns := "panel-totpconvert"
	s := newTestStore(t, ns)
	ctx := context.Background()
	key, lostKey := mailKey(t), mailKey(t)
	clearSecret, sealedSecret := newSecret(t), newSecret(t)

	// What another suite left behind is counted out, not in.
	if _, err := s.SealTOTPSecrets(ctx, mailKey(t)); err != nil {
		t.Fatal(err)
	}
	left, err := s.TOTPStates(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	states := func() TOTPStates {
		t.Helper()
		st, err := s.TOTPStates(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		return TOTPStates{Enrolled: st.Enrolled - left.Enrolled, Clear: st.Clear - left.Clear, Unreadable: st.Unreadable - left.Unreadable}
	}

	old := mustUser(t, s, ns, "old", false)
	done := mustUser(t, s, ns, "done", false)
	lost := mustUser(t, s, ns, "lost", false)
	none := mustUser(t, s, ns, "none", false)
	for _, row := range []struct {
		key    sealed.Key
		id     int64
		secret string
	}{{sealed.Key{}, old.ID, clearSecret}, {key, done.ID, sealedSecret}, {lostKey, lost.ID, newSecret(t)}} {
		if err := s.SetTOTPSecret(ctx, row.key, row.id, row.secret); err != nil {
			t.Fatal(err)
		}
	}
	before := map[int64]string{done.ID: storedTOTP(t, s, done.ID).StoredTOTP, lost.ID: storedTOTP(t, s, lost.ID).StoredTOTP}
	stamp := credentialStamp(key, storedTOTP(t, s, old.ID))

	if st := states(); st != (TOTPStates{Enrolled: 3, Clear: 1, Unreadable: 1}) {
		t.Errorf("before: %+v", st)
	}
	if n, err := s.SealTOTPSecrets(ctx, sealed.Key{}); err != nil || n != 0 {
		t.Errorf("without a key it changed %d rows, %v", n, err)
	}
	if n, err := s.SealTOTPSecrets(ctx, key); err != nil || n != 1 {
		t.Fatalf("sealed %d rows, %v; want the one in clear", n, err)
	}

	now := storedTOTP(t, s, old.ID)
	if opened, err := OpenTOTP(key, now); !sealed.IsSealed(now.StoredTOTP) || err != nil || opened != clearSecret {
		t.Errorf("the clear secret became %q, opening as %q, %v", now.StoredTOTP, opened, err)
	}
	if credentialStamp(key, now) != stamp {
		t.Error("sealing the secret ends the account's sessions")
	}
	for id, was := range before {
		if got := storedTOTP(t, s, id).StoredTOTP; got != was {
			t.Errorf("account %d was rewritten from %q to %q", id, was, got)
		}
	}
	if storedTOTP(t, s, none.ID).HasTOTP() {
		t.Error("an account with no second factor was given one")
	}
	if n, err := s.SealTOTPSecrets(ctx, key); err != nil || n != 0 {
		t.Errorf("a second pass changed %d rows, %v", n, err)
	}
	if st := states(); st != (TOTPStates{Enrolled: 3, Unreadable: 1}) {
		t.Errorf("after: %+v", st)
	}
}

// Changing the second factor still ends the other sessions, sealed or not.
func TestStore_RealDB_ANewSecondFactorIsANewStamp(t *testing.T) {
	ns := "panel-totpstamp"
	s := newTestStore(t, ns)
	ctx := context.Background()
	key := mailKey(t)
	user := mustUser(t, s, ns, "user", false)

	seen := map[string]string{credentialStamp(key, user): "no second factor"}
	for _, name := range []string{"the first", "the second"} {
		if err := s.SetTOTPSecret(ctx, key, user.ID, newSecret(t)); err != nil {
			t.Fatal(err)
		}
		stamp := credentialStamp(key, storedTOTP(t, s, user.ID))
		if was, dup := seen[stamp]; dup {
			t.Errorf("%s has the stamp of %s", name, was)
		}
		seen[stamp] = name
	}
}

// A row changed between being read and being sealed keeps what the person
// just did. Turning it off at that moment must not be undone by the pass.
func TestStore_RealDB_SealingDoesNotUndoAChangeMadeMeanwhile(t *testing.T) {
	ns := "panel-totpmeanwhile"
	s := newTestStore(t, ns)
	ctx := context.Background()
	user := mustUser(t, s, ns, "user", false)
	if err := s.SetTOTPSecret(ctx, sealed.Key{}, user.ID, newSecret(t)); err != nil {
		t.Fatal(err)
	}
	read := storedTOTP(t, s, user.ID)
	if err := s.SetTOTPSecret(ctx, sealed.Key{}, user.ID, ""); err != nil {
		t.Fatal(err)
	}
	if changed, err := s.sealTOTP(ctx, mailKey(t), read); err != nil || changed {
		t.Errorf("sealed a row that had changed: %v, %v", changed, err)
	}
	if storedTOTP(t, s, user.ID).HasTOTP() {
		t.Error("the second factor came back after its owner turned it off")
	}
}

// The secret waiting for its first code is in the session row, and that
// row is in the database too.
func TestPanel_RealDB_APendingSecretIsSealedInTheSession(t *testing.T) {
	tp := newTestPanel(t, "panel-totppending")
	key, secret := mailKey(t), newSecret(t)
	tp.sessions.key = key
	tp.route(t, "/start", func(w http.ResponseWriter, r *http.Request) { tp.sessions.PutPendingTOTP(r.Context(), secret) })
	tp.route(t, "/read", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(tp.sessions.PendingTOTP(r.Context()))) })
	tp.route(t, "/raw", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(tp.sessions.mgr.GetString(r.Context(), keyPendingTOTP)))
	})

	tp.get(t, "/start")
	if raw, _ := tp.get(t, "/raw"); raw == "" || strings.Contains(raw, secret) {
		t.Errorf("the session row holds %q", raw)
	}
	if got, _ := tp.get(t, "/read"); got != secret {
		t.Errorf("read back %q, want the secret", got)
	}
	// The key changed in the middle of enrolling: nothing is pending, and
	// the person starts again.
	tp.sessions.key = mailKey(t)
	if got, _ := tp.get(t, "/read"); got != "" {
		t.Errorf("read back %q with another key", got)
	}
}
