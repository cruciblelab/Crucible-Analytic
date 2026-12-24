//go:build integration

// The last resort at the server's shell (PLAN decision 5, #26), against a
// real database and a real gate.

package panel

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/devgate"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

func setCodeExpiry(t *testing.T, s *Store, userID int64, at time.Time) {
	t.Helper()
	tag, err := s.pool.Exec(context.Background(),
		`UPDATE panel_recovery_codes SET expires_at = $2 WHERE user_id = $1 AND used_at IS NULL`, userID, at)
	if err != nil || tag.RowsAffected() == 0 {
		t.Fatalf("moving the code's expiry: %v (%d rows)", err, tag.RowsAffected())
	}
}

// A sole owner who lost the password, the phone and the codes gets back in
// with a code printed at the server, and every site they belong to has the
// record of it.
func TestTheServerLetsALockedOutOwnerBackIn(t *testing.T) {
	ns := "panel-soncare"
	s := newTestStore(t, ns)
	ctx := context.Background()
	owner := mustUser(t, s, ns, "sahip", false)
	first, second := "site-"+ns, "iki-"+ns
	for _, site := range []string{first, second} {
		if err := s.AddMember(ctx, site, owner.ID, RoleOwner, Grant{}); err != nil {
			t.Fatal(err)
		}
	}
	old, err := s.GenerateRecoveryCodes(ctx, owner.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	gate := testGate(t, s)
	hash, err := HashPassword(goodPassword + "-yeni")
	if err != nil {
		t.Fatal(err)
	}
	peer := netip.MustParseAddr("203.0.113.31")

	// The refusals first: none of them may cost the owner a code.
	for name, c := range map[string]struct {
		auth  devgate.Authorization
		email string
		want  error
	}{
		"without the password":           {devgate.Authorization{}, owner.Email, ErrIssueNeedsPassword},
		"with another action's password": {authorizeAction(t, gate, UpgradeGateAction), owner.Email, ErrIssueNeedsPassword},
		"for an address with no account": {authorizeAction(t, gate, RecoveryIssueGateAction), "yok-" + ns + "@example.com", ErrNotFound},
	} {
		if _, err := s.IssueRecoveryCodeFromShell(ctx, c.auth, c.email); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if n, _ := s.CountRecoveryCodes(ctx, owner.ID); n != RecoveryCodeCount {
		t.Fatalf("the refusals left the owner %d codes, want %d", n, RecoveryCodeCount)
	}

	issued, err := s.IssueRecoveryCodeFromShell(ctx, authorizeAction(t, gate, RecoveryIssueGateAction), " "+owner.Email+" ")
	if err != nil {
		t.Fatal(err)
	}
	if left := time.Until(issued.ExpiresAt); left < IssuedCodeTTL-time.Minute || left > IssuedCodeTTL+time.Minute {
		t.Errorf("the code lives %v, want %v", left, IssuedCodeTTL)
	}
	if _, err := s.UseRecoveryCode(ctx, owner.Email, old[0], hash, true, peer); !errors.Is(err, ErrRecoveryInvalid) {
		t.Errorf("an old code still opens the account: %v", err)
	}
	for _, site := range []string{first, second} {
		entries, _, err := s.Audit(ctx, AuditFilter{SiteID: site, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, e := range entries {
			if e.Action == ActionRecoveryCodesIssued && e.Target == owner.Email && e.ActorLabel == shellLabel {
				found++
			}
		}
		if found != 1 {
			t.Errorf("%s has %d records of the code issued at the server, want 1", site, found)
		}
	}
	got, err := s.UseRecoveryCode(ctx, owner.Email, issued.Code, hash, true, peer)
	if err != nil || got.User.ID != owner.ID || got.Remaining != 0 {
		t.Errorf("the server's code: %+v, %v", got, err)
	}
}

// An account that belongs to nothing still leaves a record.
func TestACodeForAnAccountWithoutASiteIsRecorded(t *testing.T) {
	ns := "panel-soncare-sitesiz"
	s := newTestStore(t, ns)
	user := mustUser(t, s, ns, "uye", false)
	if _, err := s.IssueRecoveryCodeFromShell(context.Background(),
		authorizeAction(t, testGate(t, s), RecoveryIssueGateAction), user.Email); err != nil {
		t.Fatal(err)
	}
	if n := issuedEntries(t, s, user.Email); n != 1 {
		t.Errorf("%d records, want 1", n)
	}
}

// A disabled account is refused at the server, where saying so gives
// nothing away: the code would be refused at the sign-in page without a word.
func TestTheServerSaysAnAccountIsDisabled(t *testing.T) {
	ns := "panel-soncare-kapali"
	s := newTestStore(t, ns)
	ctx := context.Background()
	user := mustUser(t, s, ns, "uye", false)
	if _, err := s.pool.Exec(ctx, `UPDATE panel_users SET disabled = TRUE WHERE id = $1`, user.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.IssueRecoveryCodeFromShell(ctx,
		authorizeAction(t, testGate(t, s), RecoveryIssueGateAction), user.Email); !errors.Is(err, ErrAccountDisabled) {
		t.Errorf("err = %v, want ErrAccountDisabled", err)
	}
}

// A code somebody else handed over is a key to the account in whatever it
// was written into. It stops working after a day; the ones a person made
// for themselves do not.
func TestAHandedOverCodeExpiresAndOnesOwnDoNot(t *testing.T) {
	ns := "panel-kod-suresi"
	s := newTestStore(t, ns)
	ctx := context.Background()
	site := "site-" + ns
	member := mustUser(t, s, ns, "uye", false)
	if err := s.AddMember(ctx, site, member.ID, RoleViewer, Grant{}); err != nil {
		t.Fatal(err)
	}
	gate := testGate(t, s)
	hash, err := HashPassword(goodPassword + "-yeni")
	if err != nil {
		t.Fatal(err)
	}
	peer := netip.MustParseAddr("203.0.113.32")

	for name, issue := range map[string]func() (Issued, error){
		"from the site's member list": func() (Issued, error) {
			return s.IssueRecoveryCode(ctx, site, operator(), authorizeAction(t, gate, RecoveryIssueGateAction), member.ID)
		},
		"at the server": func() (Issued, error) {
			return s.IssueRecoveryCodeFromShell(ctx, authorizeAction(t, gate, RecoveryIssueGateAction), member.Email)
		},
	} {
		issued, err := issue()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		setCodeExpiry(t, s, member.ID, time.Now().Add(-time.Second))
		if n, err := s.CountRecoveryCodes(ctx, member.ID); err != nil || n != 0 {
			t.Errorf("%s: an expired code is counted as one left (%d, %v)", name, n, err)
		}
		if _, err := s.UseRecoveryCode(ctx, member.Email, issued.Code, hash, false, peer); !errors.Is(err, ErrRecoveryInvalid) {
			t.Errorf("%s: an expired code opened the account: %v", name, err)
		}
	}

	own, err := s.GenerateRecoveryCodes(ctx, member.ID, member.ID)
	if err != nil {
		t.Fatal(err)
	}
	var dated int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM panel_recovery_codes
		WHERE user_id = $1 AND used_at IS NULL AND expires_at IS NOT NULL`, member.ID).Scan(&dated); err != nil || dated != 0 {
		t.Errorf("%d of a person's own codes have an end date (%v)", dated, err)
	}
	if _, err := s.UseRecoveryCode(ctx, member.Email, own[0], hash, false, peer); err != nil {
		t.Errorf("a person's own code: %v", err)
	}
}

// The first owner is invited from the shell while there is nobody to ask.
// After that a new owner is the developer password's business, every time,
// and never happens without a record.
func TestANewOwnerFromTheServerNeedsThePasswordOnceSomebodyExists(t *testing.T) {
	ns := "panel-kabuk-sahip"
	s := newTestStore(t, ns)
	ctx := context.Background()
	gate := testGate(t, s)
	email := "yeni-" + ns + "@example.com"
	claims := func() (n int) {
		t.Helper()
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM panel_owner_claims WHERE email = $1`, email).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	t.Cleanup(func() {
		_, _ = testdb.Admin(t).Exec(context.Background(), `DELETE FROM panel_owner_claims WHERE email = $1`, email)
	})

	mustUser(t, s, ns, "sahip", false)
	if any, err := s.HasAccounts(ctx); err != nil || !any {
		t.Fatalf("HasAccounts = %v, %v", any, err)
	}
	for name, auth := range map[string]devgate.Authorization{
		"no password":               {},
		"another action's password": authorizeAction(t, gate, RecoveryIssueGateAction),
	} {
		if _, _, err := s.CreateOwnerClaimFromShell(ctx, auth, email, nil); !errors.Is(err, ErrOwnerLinkNeedsPassword) {
			t.Errorf("%s: %v, want ErrOwnerLinkNeedsPassword", name, err)
		}
	}
	if n := claims(); n != 0 {
		t.Fatalf("the refusals left %d invitations", n)
	}
	if _, _, err := s.CreateOwnerClaimFromShell(ctx, authorizeAction(t, gate, OwnerLinkGateAction), email, []string{"site-" + ns}); err != nil {
		t.Fatal(err)
	}
	var recorded int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM panel_audit_log
		 WHERE action = $1 AND target = $2 AND actor_kind = 'developer' AND actor_label = $3`,
		ActionOwnerClaimMinted, email, shellLabel).Scan(&recorded); err != nil || recorded != 1 {
		t.Errorf("%d records of the invitation (%v), want 1", recorded, err)
	}
}

// What the operator handed out is on a list the owner reads, and an owner
// who did not ask for it ends it there.
func TestTheOwnerSeesAndEndsWhatTheServerHandedOut(t *testing.T) {
	ns := "panel-verilenler"
	s := newTestStore(t, ns)
	ctx := context.Background()
	gate := testGate(t, s)
	owner := mustUser(t, s, ns, "sahip", false)
	invited := "davetli-" + ns + "@example.com"
	t.Cleanup(func() {
		_, _ = testdb.Admin(t).Exec(context.Background(), `DELETE FROM panel_owner_claims WHERE email LIKE '%' || $1 || '%'`, ns)
	})

	mine := func() map[HandedKeyKind]HandedKey {
		t.Helper()
		keys, err := s.HandedKeys(ctx, 100)
		if err != nil {
			t.Fatal(err)
		}
		out := map[HandedKeyKind]HandedKey{}
		for _, k := range keys {
			if k.Email == owner.Email || k.Email == invited {
				out[k.Kind] = k
			}
		}
		return out
	}
	open := func() int {
		t.Helper()
		n, err := s.CountOpenHandedKeys(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := open()

	// Neither of these was handed out by the operator.
	if _, err := s.GenerateRecoveryCodes(ctx, owner.ID, owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CreateOwnerClaim(ctx, "kendi-"+ns+"@example.com", "", nil, principalOf(owner), 0); err != nil {
		t.Fatal(err)
	}
	if got := mine(); len(got) != 0 || open() != before {
		t.Fatalf("a person's own codes and invitations are listed as the operator's: %+v", got)
	}
	if until, err := s.IssuedCodeUntil(ctx, owner.ID); err != nil || !until.IsZero() {
		t.Errorf("a person's own codes read as somebody else's: %v, %v", until, err)
	}

	issued, err := s.IssueRecoveryCodeFromShell(ctx, authorizeAction(t, gate, RecoveryIssueGateAction), owner.Email)
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := s.CreateOwnerClaimFromShell(ctx, authorizeAction(t, gate, OwnerLinkGateAction), invited, nil)
	if err != nil {
		t.Fatal(err)
	}
	keys := mine()
	if len(keys) != 2 || !keys[HandedCode].Open || !keys[HandedOwnerLink].Open || open() != before+2 {
		t.Fatalf("listed %+v with %d open, want both open", keys, open()-before)
	}
	if until, err := s.IssuedCodeUntil(ctx, owner.ID); err != nil || until.IsZero() {
		t.Errorf("the account is not told about the code made for it: %v, %v", until, err)
	}

	for _, k := range keys {
		if err := s.WithdrawHandedKey(ctx, k.Kind, k.ID, owner); err != nil {
			t.Fatalf("withdrawing %s: %v", k.Kind, err)
		}
		if err := s.WithdrawHandedKey(ctx, k.Kind, k.ID, owner); !errors.Is(err, ErrNotFound) {
			t.Errorf("withdrawing %s twice: %v, want ErrNotFound", k.Kind, err)
		}
	}
	if open() != before || mine()[HandedCode].Open || mine()[HandedOwnerLink].Open {
		t.Error("something withdrawn is still open")
	}
	hash, err := HashPassword(goodPassword + "-yeni")
	if err != nil {
		t.Fatal(err)
	}
	peer := netip.MustParseAddr("203.0.113.33")
	if _, err := s.UseRecoveryCode(ctx, owner.Email, issued.Code, hash, false, peer); !errors.Is(err, ErrRecoveryInvalid) {
		t.Errorf("a withdrawn code opened the account: %v", err)
	}
	if _, _, err := s.RedeemOwnerClaim(ctx, token, hash, []string{"site-" + ns}, peer); !errors.Is(err, ErrClaimInvalid) {
		t.Errorf("a withdrawn invitation made an owner: %v", err)
	}
	for _, action := range []string{ActionRecoveryCodeWithdrawn, ActionOwnerClaimWithdrawn} {
		var n int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM panel_audit_log WHERE action = $1 AND actor_id = $2`,
			action, owner.ID).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s: %d records (%v), want 1", action, n, err)
		}
	}
	// A person's own code is not the operator's to be listed or ended here.
	if _, err := s.GenerateRecoveryCodes(ctx, owner.ID, owner.ID); err != nil {
		t.Fatal(err)
	}
	var own int64
	if err := s.pool.QueryRow(ctx, `SELECT min(id) FROM panel_recovery_codes WHERE user_id = $1 AND used_at IS NULL`,
		owner.ID).Scan(&own); err != nil {
		t.Fatal(err)
	}
	if err := s.WithdrawHandedKey(ctx, HandedCode, own, owner); !errors.Is(err, ErrNotFound) {
		t.Errorf("a person's own code was withdrawn by the owner page: %v", err)
	}
}

// Two links for one address, and the first is used: the second opens
// nothing any more, so it is neither offered to the owner as open nor a
// page that takes a password and then fails.
func TestAnOwnersLinkEndsWhenTheAddressHasAnAccount(t *testing.T) {
	ns := "panel-ikinci-baglanti"
	s := newTestStore(t, ns)
	ctx := context.Background()
	mustUser(t, s, ns, "ilk", false)
	auth := authorizeAction(t, testGate(t, s), OwnerLinkGateAction)
	email, site := "yeni-"+ns+"@example.com", "site-"+ns
	t.Cleanup(func() {
		_, _ = testdb.Admin(t).Exec(context.Background(), `DELETE FROM panel_owner_claims WHERE email = $1`, email)
	})
	var tokens [2]string
	for i := range tokens {
		var err error
		if tokens[i], _, err = s.CreateOwnerClaimFromShell(ctx, auth, email, []string{site}); err != nil {
			t.Fatal(err)
		}
	}
	hash, err := HashPassword(goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	peer := netip.MustParseAddr("203.0.113.34")
	if _, _, err := s.RedeemOwnerClaim(ctx, tokens[0], hash, []string{site}, peer); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LookupOwnerClaim(ctx, tokens[1]); !errors.Is(err, ErrClaimInvalid) {
		t.Errorf("the page still offers the second link: %v", err)
	}
	if _, _, err := s.RedeemOwnerClaim(ctx, tokens[1], hash, []string{site}, peer); !errors.Is(err, ErrClaimInvalid) {
		t.Errorf("the second link: %v, want ErrClaimInvalid", err)
	}
	keys, err := s.HandedKeys(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, k := range keys {
		if k.Email != email {
			continue
		}
		seen++
		if k.Open {
			t.Errorf("listed as open: %+v", k)
		}
	}
	if seen != 2 {
		t.Errorf("%d links listed, want both", seen)
	}
}
