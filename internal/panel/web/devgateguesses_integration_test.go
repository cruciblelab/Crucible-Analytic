//go:build integration

package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/devgate"
	"github.com/cruciblelab/crucible-analytic/internal/panel"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// The developer password's failure counter is one for the whole
// deployment, so nobody the password could not serve may spend from it
// (PLAN §X3).
//
// They could: a viewer of one site posting six wrong passwords to the
// settings form shut the password for the operator on every page, and
// the owner of one site among others could do it from Health's buttons.
func TestNobodyElseCanSpendTheDevelopersGuesses(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	x2Cleanup(t)
	viewer := makeUser(t, store, "x3-izleyici", false)
	owner := makeUser(t, store, "x3-tek-site-sahibi", false)
	other := makeUser(t, store, "x3-obur-sahip", false)
	for _, m := range []struct {
		site string
		user panel.User
		role panel.Role
	}{{x2SiteA, viewer, panel.RoleViewer}, {x2SiteA, owner, panel.RoleOwner}, {x2SiteB, other, panel.RoleOwner}} {
		if err := store.AddMember(ctx, m.site, m.user.ID, m.role, panel.Grant{}); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()

	const wrong = "tahmin-edilen-parola"
	settingsForm := url.Values{"islem": {"kaydet"}, "anahtar": {string(panel.KeyPrivacyIPStorage)},
		"deger": {panel.IPStorageFull}, devgate.FormField: {wrong}}
	healthForms := map[string]url.Values{
		eylemYukselt:       {},
		eylemSurum:         {"surum": {"v9.9.9"}},
		eylemYedek:         {"kume-yapilandirma": {"1"}},
		eylemYenidenBaslat: {restartFormField: {"beacon"}},
	}
	for name, form := range healthForms {
		form.Set("eylem", name)
		form.Set(devgate.FormField, wrong)
	}

	open := func(after string) {
		t.Helper()
		// Straight at the gate, as the operator would arrive.
		if got := srv.Gate.Verify(ctx, devgate.Request{Actions: []string{panel.UpgradeGateAction},
			Password: testDevPassword}); !got.OK() {
			t.Fatalf("after %s the operator's own password is refused: %s", after, got.Decision)
		}
	}
	viewerClient := signedIn(t, server.URL, viewer.Email)
	page := server.URL + settingsPath(x2SiteA)
	for range 8 {
		status, body := post(t, viewerClient, page, settingsForm)
		if status == http.StatusOK {
			t.Fatalf("a viewer's guarded change answered 200: %q", messageOf(body))
		}
	}
	open("a viewer's eight guesses on the settings page")

	ownerClient := signedIn(t, server.URL, owner.Email)
	for range 8 {
		post(t, ownerClient, page, settingsForm)
	}
	open("a site owner's eight guesses on the settings page")
	for name, form := range healthForms {
		for range 8 {
			post(t, ownerClient, server.URL+HealthPath, form)
		}
		open("one customer's eight guesses on Health's " + name)
	}
}

// The record of a developer password attempt says where the person was,
// not where the proxy is, on every form that asks for it.
func TestADeveloperPasswordAttemptRecordsThePersonsAddress(t *testing.T) {
	srv, store := setupTestServer(t)
	resolver, err := Config{TrustedProxies: []string{"127.0.0.1/32", "::1/128"}}.ClientIPResolver()
	if err != nil {
		t.Fatal(err)
	}
	srv.ClientIP = resolver
	boss := makeUser(t, store, "x3-isletmeci", true)
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	c := signedIn(t, server.URL, boss.Email)
	const person = "203.0.113.77"
	c.Transport = forwardedFor{person}

	post(t, c, server.URL+HealthPath, url.Values{"eylem": {eylemYenidenBaslat},
		restartFormField: {"beacon"}, devgate.FormField: {"yanlis-parola-12"}})
	post(t, c, server.URL+SetupPathPrefix+"saklama", url.Values{
		"saklama-0": {"41"}, devgate.FormField: {"yanlis-parola-12"}})

	var rows, right int
	if err := testdb.Admin(t).QueryRow(context.Background(), `
		SELECT count(*), count(*) FILTER (WHERE host(ip) = $2) FROM panel_audit_log
		 WHERE actor_label = $1 AND action = $3`,
		boss.Email, person, panel.ActionDevPasswordRefused).Scan(&rows, &right); err != nil {
		t.Fatal(err)
	}
	if rows < 1 || right != rows {
		t.Errorf("%d of %d attempts carry the person's address", right, rows)
	}
}

type forwardedFor struct{ addr string }

func (f forwardedFor) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Forwarded-For", f.addr)
	return http.DefaultTransport.RoundTrip(r)
}

// The owner of the only site adds a second one and is still the owner of
// everything. The save itself used to take that away: the new site had no
// owner, so nobody owned every site, and the wizard they were standing in
// answered 403 to the next click.
func TestAddingASiteDoesNotCostTheOwnerTheirAuthority(t *testing.T) {
	srv, store := setupSoleTenantServer(t)
	ctx := context.Background()
	x2Cleanup(t)
	boss := makeUser(t, store, "x3-tek-sahip", false)
	if err := store.SetSetting(ctx, panel.KeyBeaconSites, "", []string{x2SiteA}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.AddMember(ctx, x2SiteA, boss.ID, panel.RoleOwner, panel.Grant{}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	c := signedIn(t, server.URL, boss.Email)
	post(t, c, server.URL+TechnicalDoorPath, url.Values{"onay": {"1"}})
	step := server.URL + SetupPathPrefix + "siteler"

	if st, body := post(t, c, step, url.Values{"siteler": {x2SiteA + "\n" + x2SiteB}}); st != http.StatusOK {
		t.Fatalf("saving the list answered %d: %q", st, messageOf(body))
	}
	if st, _ := get(t, c, step); st != http.StatusOK {
		t.Errorf("after adding a site the owner's own wizard answers %d", st)
	}
	if every, err := store.OwnsEverySite(ctx, boss.ID); err != nil || !every {
		t.Errorf("after adding a site OwnsEverySite = %v (%v)", every, err)
	}

	// A site another customer has been invited to is theirs.
	const promised = "x3-soz-verilen"
	t.Cleanup(func() {
		_, _ = testdb.Admin(t).Exec(context.Background(),
			`DELETE FROM panel_member_invites WHERE site_id = $1`, promised)
	})
	if _, _, err := store.CreateMemberInvite(ctx, promised, "x3-gelecek"+testEmailSuffix, panel.RoleOwner,
		panel.Principal{Kind: panel.PrincipalDeveloper, Superadmin: true, Label: panel.DeveloperLabel}, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := store.SetSetting(ctx, panel.KeyBeaconSites, "", []string{x2SiteA, x2SiteB, promised}, &boss.ID); err != nil {
		t.Fatal(err)
	}
	if access, err := store.AccessFor(ctx, principalOf(boss.ID), promised); err != nil || access.Role != "" {
		t.Errorf("a site promised to another customer went to %q (%v)", access.Role, err)
	}
	if every, _ := store.OwnsEverySite(ctx, boss.ID); every {
		t.Error("the owner speaks for a deployment with another customer's site on it")
	}
	// And from there, adding one more gives nothing.
	if err := store.SetSetting(ctx, panel.KeyBeaconSites, "", []string{x2SiteA, "x3-baska"}, &boss.ID); err != nil {
		t.Fatal(err)
	}
	if access, _ := store.AccessFor(ctx, principalOf(boss.ID), "x3-baska"); access.Role != "" {
		t.Errorf("an owner of some sites was handed %q on a new one", access.Role)
	}
}
