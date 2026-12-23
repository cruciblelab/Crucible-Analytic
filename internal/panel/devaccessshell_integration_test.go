//go:build integration

package panel

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// A deployment shared by two customers, each owning their own site, has
// nobody who may approve developer access. With the operator's opt-in the
// shell that made the link approves it, and only while that is so
// (PLAN §X3).
func TestTheShellApprovesOnlyWhenNobodyElseCan(t *testing.T) {
	sites := testdb.NewSiteCopy(t, "ca_x3_kabuk")
	store := newTestStoreAt(t, "x3kabuk", sites.DSN(testDatabaseURL))
	sites.Reaches(store.Pool())
	ctx := context.Background()

	first := inviteFixture(t, store, "x3-birinci", RoleViewer, false)
	second := inviteFixture(t, store, "x3-ikinci", RoleViewer, false)
	sites.Drop(inviteSite, first.ID)
	sites.Drop(inviteSite, second.ID)
	sites.Member("x3-a", first.ID, "owner", time.Time{})

	hasOwner := func(what string, want bool) {
		t.Helper()
		if got, err := store.DeploymentHasOwner(ctx); err != nil || got != want {
			t.Fatalf("%s: DeploymentHasOwner = %v (%v), want %v", what, got, err, want)
		}
	}
	request := func() (string, DevAccessRequest) {
		t.Helper()
		token, req, err := store.RequestDevAccess(ctx, "x3-kabuk-testi", 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = store.Pool().Exec(context.Background(), `DELETE FROM panel_dev_access WHERE id = $1`, req.ID)
		})
		return token, req
	}
	redeem := func(token string) (DevAccessGrant, error) {
		return store.RedeemDevAccess(ctx, token, netip.MustParseAddr("192.0.2.4"))
	}

	// One customer: their word, whatever the shell says.
	hasOwner("one owner of the only site", true)
	token, req := request()
	if err := store.ApproveDevAccessFromShell(ctx, req.ID); !errors.Is(err, ErrDevAccessDecided) {
		t.Errorf("the shell approved over an owner's head: %v", err)
	}
	if _, err := redeem(token); !errors.Is(err, ErrDevAccessInvalid) {
		t.Errorf("an unapproved link opened: %v", err)
	}

	// Two customers: nobody can.
	sites.Member("x3-b", second.ID, "owner", time.Time{})
	hasOwner("two customers", false)
	token, req = request()
	waiting, waitingReq := request()
	for _, id := range []int64{req.ID, waitingReq.ID} {
		if err := store.ApproveDevAccessFromShell(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	grant, err := redeem(token)
	if err != nil {
		t.Fatalf("the approved link does not open: %v", err)
	}
	if live, err := store.DevSessionLive(ctx, grant.ID); err != nil || !live {
		t.Errorf("the session is not live: %v (%v)", live, err)
	}
	var recorded int
	if err := store.Pool().QueryRow(ctx, `
		SELECT count(*) FROM panel_audit_log WHERE action = $1 AND target = $2
		   AND actor_kind = 'developer' AND actor_label = $3`,
		ActionDevAccessApproved, fmt.Sprintf("dev_access:%d", req.ID), devAccessShellLabel).Scan(&recorded); err != nil || recorded != 1 {
		t.Errorf("the approval left %d records (%v), want 1", recorded, err)
	}

	// Somebody can answer again: the link nobody approved ends with that,
	// and so does the session.
	sites.Member("x3-b", first.ID, "owner", time.Time{})
	hasOwner("one account owning both", true)
	if _, err := redeem(waiting); !errors.Is(err, ErrDevAccessInvalid) {
		t.Errorf("a shell-approved link opened after somebody could be asked: %v", err)
	}
	if live, err := store.DevSessionLive(ctx, grant.ID); err != nil || live {
		t.Errorf("a shell-approved session is still live (%v)", err)
	}

	// An account that cannot sign in is nobody to ask.
	if _, err := store.Pool().Exec(ctx, `UPDATE panel_users SET disabled = TRUE WHERE id = $1`, first.ID); err != nil {
		t.Fatal(err)
	}
	hasOwner("the only full owner is disabled", false)
}
