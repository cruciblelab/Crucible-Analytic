//go:build integration

package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/devgate"
	"github.com/cruciblelab/crucible-analytic/internal/panel"
)

// A way in made at the server is not the owner's doing, so the owner meets
// it on whatever page they are on and can end it there. The person whose
// account it opens meets it too: in a deployment shared by customers they
// may be the only one who can.
func TestTheOwnerMeetsAndEndsWhatTheServerHandedOut(t *testing.T) {
	srv, store := setupSoleTenantServer(t)
	ctx := context.Background()
	const site = "verilen-anahtar"
	owner := makeUser(t, store, "verilen-sahip", false)
	admin := makeUser(t, store, "verilen-yonetici", false)
	for id, role := range map[int64]panel.Role{owner.ID: panel.RoleOwner, admin.ID: panel.RoleAdmin} {
		if err := store.AddMember(ctx, site, id, role, panel.Grant{}); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	base := srv.Renderer.Catalogs().Base()
	forOwner, forHolder := shown(base.T("erisim.verilen.afis.baslik")), shown(base.T("hesap.verilen_kod.baslik"))
	page := server.URL + DevAccessRequestsPath
	ownerClient, adminClient := signedIn(t, server.URL, owner.Email), signedIn(t, server.URL, admin.Email)

	sees := func(when string, ownerSees, adminSees bool) {
		t.Helper()
		for _, path := range []string{"/", AccountPath, memberPath(site)} {
			_, body := get(t, ownerClient, server.URL+path)
			if strings.Contains(body, forOwner) != ownerSees || strings.Contains(body, forHolder) {
				t.Errorf("%s: %s tells the owner %v (want %v), and about their own account %v (want false)",
					when, path, !ownerSees, ownerSees, strings.Contains(body, forHolder))
			}
		}
		for _, path := range []string{"/", AccountPath} {
			_, body := get(t, adminClient, server.URL+path)
			if strings.Contains(body, forHolder) != adminSees || strings.Contains(body, forOwner) {
				t.Errorf("%s: %s tells the person whose account it is %v, want %v", when, path, !adminSees, adminSees)
			}
		}
	}
	sees("before", false, false)

	result := srv.Gate.Verify(ctx, devgate.Request{
		Actions: []string{panel.RecoveryIssueGateAction}, Password: testDevPassword,
		Actor: "test", ActorKind: string(panel.PrincipalDeveloper),
	})
	issued, err := store.IssueRecoveryCodeFromShell(ctx, result.For(panel.RecoveryIssueGateAction), admin.Email)
	if err != nil {
		t.Fatal(err)
	}
	sees("while the code is open", true, true)

	status, body := get(t, ownerClient, page)
	if status != http.StatusOK || !strings.Contains(body, admin.Email) || !strings.Contains(body, shown(base.T("erisim.verilen.geri_al"))) {
		t.Fatalf("the access page (%d) does not list the code with a way to end it", status)
	}
	if strings.Contains(body, issued.Code) || strings.Contains(body, panel.FormatRecoveryCode(issued.Code)) {
		t.Error("the page shows the code itself")
	}

	keys, err := store.HandedKeys(ctx, 50)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"islem": {"geri_al"}}
	for _, k := range keys {
		if k.Email == admin.Email {
			form.Set("tur", string(k.Kind))
			form.Set("istek", strconv.FormatInt(k.ID, 10))
		}
	}
	// The admin holds a valid token and still may not decide.
	_, own := get(t, adminClient, server.URL+AccountPath)
	if status, _ := postWithToken(t, adminClient, page, csrfFrom(t, own), form); status != http.StatusForbidden {
		t.Errorf("an admin's withdrawal answered %d, want 403", status)
	}
	if status, body := post(t, ownerClient, page, form); status != http.StatusOK ||
		!strings.Contains(body, shown(base.T("erisim.verilen.geri_alindi"))) {
		t.Fatalf("withdrawing answered %d: %s", status, messageOf(body))
	}
	if status, body := post(t, ownerClient, page, form); status != http.StatusBadRequest ||
		!strings.Contains(body, shown(base.T("erisim.verilen.artik_yok"))) {
		t.Errorf("withdrawing it again answered %d: %s", status, messageOf(body))
	}
	sees("after the owner ended it", false, false)

	resp, _ := postNoFollow(t, newClient(t, server.URL), server.URL+RecoveryPath, url.Values{
		"eposta": {admin.Email}, "kod": {issued.Code},
		"yeni_parola": {"baska-bir-parola-2026"}, "yeni_parola_tekrar": {"baska-bir-parola-2026"},
	})
	if resp.StatusCode == http.StatusSeeOther {
		t.Error("the withdrawn code still opens the account")
	}
}
