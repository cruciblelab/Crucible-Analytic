//go:build integration

package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/panel"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// Who an invitation is for, and who may still give one (PLAN §X2).

const (
	x2SiteA = "x2-site-a"
	x2SiteB = "x2-site-b"
)

// x2Cleanup removes what the flows below create through the pages.
func x2Cleanup(t *testing.T, emails ...string) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		admin := testdb.Admin(t)
		for _, q := range []string{
			`DELETE FROM panel_member_invites WHERE site_id = ANY($1)`,
			`DELETE FROM panel_site_members WHERE site_id = ANY($1)`,
			`DELETE FROM panel_audit_log WHERE site_id = ANY($1)`,
		} {
			_, _ = admin.Exec(ctx, q, []string{x2SiteA, x2SiteB})
		}
		for _, q := range []string{
			`DELETE FROM panel_owner_claims WHERE email = ANY($1)`,
			`DELETE FROM panel_users WHERE email = ANY($1)`,
		} {
			_, _ = admin.Exec(ctx, q, emails)
		}
	})
}

func join(password string) url.Values {
	return url.Values{"parola": {password}, "parola_tekrar": {password}, "ad": {"Davetli"}}
}

// The owner of one site opens an account under somebody else's address -
// their own invitation, on their own screen - and waits. When another
// customer adds that person, the account must not receive the site.
//
// It did: the members page added any existing account on the spot, and
// customer A's owner read customer B's dashboard and members page.
func TestAnAccountOpenedUnderAnothersAddressGetsNothingMore(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	target := "x2-muhasebe" + testEmailSuffix
	x2Cleanup(t, target)

	attacker := makeUser(t, store, "x2-a-sahip", false)
	victim := makeUser(t, store, "x2-b-sahip", false)
	for site, u := range map[string]panel.User{x2SiteA: attacker, x2SiteB: victim} {
		if err := store.AddMember(ctx, site, u.ID, panel.RoleOwner, panel.Grant{}); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()

	add := url.Values{"islem": {"ekle"}, "eposta": {target}, "rol": {"admin"}}
	_, body := post(t, signedIn(t, server.URL, attacker.Email), server.URL+memberPath(x2SiteA), add)
	squatter := newClient(t, server.URL)
	if st, page := post(t, squatter, server.URL+linkPattern.FindString(body), join("saldirgan-parolasi-1")); st != http.StatusOK {
		t.Fatalf("opening the account answered %d: %q", st, messageOf(page))
	}

	victimClient := signedIn(t, server.URL, victim.Email)
	st, body := post(t, victimClient, server.URL+memberPath(x2SiteB), add)
	if st != http.StatusOK {
		t.Fatalf("adding the colleague answered %d: %q", st, messageOf(body))
	}
	if st, _ := get(t, squatter, server.URL+memberPath(x2SiteB)); st != http.StatusNotFound {
		t.Errorf("the account opened under that address reads the other customer's members page: %d", st)
	}
	// The other customer's owner is told how the person gets in, and it
	// is a link rather than "they can see the site now".
	link := linkPattern.FindString(body)
	if link == "" {
		t.Fatal("no invitation link for the colleague")
	}
	// Whoever holds that link without the account gets nothing from it.
	if st, _ := get(t, newClient(t, server.URL), server.URL+link); st != http.StatusOK {
		t.Errorf("the invitation page answered %d", st)
	}
	account, err := store.UserByEmail(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	if access, err := store.AccessFor(ctx, principalOf(account.ID), x2SiteB); err != nil || access.Role != "" {
		t.Errorf("the account holds %q on the other customer's site (%v)", access.Role, err)
	}
}

// A person who does have an account here: the link asks them to sign in,
// signing in returns to it, and accepting adds the site.
func TestAnExistingAccountAcceptsByBeingSignedIn(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	x2Cleanup(t)
	owner := makeUser(t, store, "x2-kabul-sahip", false)
	guest := makeUser(t, store, "x2-kabul-konuk", false)
	other := makeUser(t, store, "x2-kabul-baskasi", false)
	if err := store.AddMember(ctx, x2SiteA, owner.ID, panel.RoleOwner, panel.Grant{}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	_, body := post(t, signedIn(t, server.URL, owner.Email), server.URL+memberPath(x2SiteA),
		url.Values{"islem": {"ekle"}, "eposta": {guest.Email}, "rol": {"viewer"}})
	link := linkPattern.FindString(body)

	// Somebody else signed in: told so, and refused.
	otherClient := signedIn(t, server.URL, other.Email)
	_, page := get(t, otherClient, server.URL+link)
	if !strings.Contains(page, other.Email) || !strings.Contains(page, guest.Email) {
		t.Error("the page does not say which account is signed in and which was invited")
	}
	if st, _ := postWithToken(t, otherClient, server.URL+link, sessionToken(t, otherClient, server.URL), url.Values{}); st != http.StatusForbidden {
		t.Errorf("another account accepting answered %d, want 403", st)
	}

	// The invited person: signs in and is brought back.
	client := newClient(t, server.URL)
	_, login := get(t, client, server.URL+LoginPath)
	resp, err := client.PostForm(server.URL+LoginPath, url.Values{"csrf_token": {csrfFrom(t, login)},
		"eposta": {guest.Email}, "parola": {testAccountPassword}, "next": {link}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got := resp.Header.Get("Location"); got != link {
		t.Errorf("signing in from the invitation leads to %q, want back to it", got)
	}
	if st, page := post(t, client, server.URL+link, url.Values{}); st != http.StatusSeeOther {
		t.Fatalf("accepting answered %d: %q", st, messageOf(page))
	}
	if access, err := store.AccessFor(ctx, principalOf(guest.ID), x2SiteA); err != nil || access.Role != panel.RoleViewer {
		t.Errorf("after accepting the role is %q (%v), want viewer", access.Role, err)
	}
}

// Somebody who joins through an invitation is shown their recovery codes,
// as KURULUM promises of every new account. They had none and were not
// told: forgetting the password then had no way back.
func TestJoiningShowsRecoveryCodesThatWork(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	email := "x2-kodlu" + testEmailSuffix
	x2Cleanup(t, email)
	owner := makeUser(t, store, "x2-kod-sahip", false)
	if err := store.AddMember(ctx, x2SiteA, owner.ID, panel.RoleOwner, panel.Grant{}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	_, body := post(t, signedIn(t, server.URL, owner.Email), server.URL+memberPath(x2SiteA),
		url.Values{"islem": {"ekle"}, "eposta": {email}, "rol": {"viewer"}})
	client := newClient(t, server.URL)
	st, page := post(t, client, server.URL+linkPattern.FindString(body), join("yeni-gelen-parolasi-1"))
	if st != http.StatusOK {
		t.Fatalf("joining answered %d: %q", st, messageOf(page))
	}
	codes := claimLinkPattern.FindAllStringSubmatch(page, -1)
	if len(codes) != panel.RecoveryCodeCount {
		t.Fatalf("%d codes on the page, want %d", len(codes), panel.RecoveryCodeCount)
	}
	if !strings.Contains(page, `href="`+sitePath(x2SiteA)+`"`) {
		t.Error("the page does not lead on to the site they joined")
	}
	if st, _ := get(t, client, server.URL+AccountPath); st != http.StatusOK {
		t.Errorf("the new member is not signed in: %d", st)
	}
	hash, err := panel.HashPassword("kodla-gelen-parola-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UseRecoveryCode(ctx, email, codes[0][1], hash, false, netip.MustParseAddr("192.0.2.9")); err != nil {
		t.Errorf("a code shown on the page does not work: %v", err)
	}
}

// The operator sets up a site for a customer who has no account yet. The
// invitation names no account as its author, and until X2 that made every
// one of them unusable: the page answered "no longer valid" to a link
// minted a minute earlier.
func TestAnInvitationFromTheOperatorCanBeAccepted(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	email := "x2-musteri" + testEmailSuffix
	x2Cleanup(t, email)
	owner := makeUser(t, store, "x2-isletme-sahip", false)
	if err := store.AddMember(ctx, x2SiteA, owner.ID, panel.RoleOwner, panel.Grant{}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()

	token, req, err := store.RequestDevAccess(ctx, testReasonPrefix+"x2", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ApproveDevAccess(ctx, req.ID, owner); err != nil {
		t.Fatal(err)
	}
	dev := newClient(t, server.URL)
	get(t, dev, server.URL+DevAccessPathPrefix+token)
	st, body := post(t, dev, server.URL+memberPath(x2SiteB),
		url.Values{"islem": {"ekle"}, "eposta": {email}, "rol": {"owner"}})
	link := linkPattern.FindString(body)
	if link == "" {
		t.Fatalf("the operator's invitation answered %d: %q", st, messageOf(body))
	}
	if st, page := post(t, newClient(t, server.URL), server.URL+link, join("musteri-parolasi-12")); st != http.StatusOK {
		t.Fatalf("accepting the operator's invitation answered %d: %q", st, messageOf(page))
	}
	user, err := store.UserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	if access, err := store.AccessFor(ctx, principalOf(user.ID), x2SiteB); err != nil || access.Role != panel.RoleOwner {
		t.Errorf("the customer holds %q on their site (%v), want owner", access.Role, err)
	}
}

// The handover link: what it grants is what the page said when it was
// minted, it dies with the authority of whoever minted it, and it can be
// taken back.
func TestAHandoverLinkGrantsWhatItSaidAndCanBeWithdrawn(t *testing.T) {
	srv, store := setupSoleTenantServer(t)
	ctx := context.Background()
	first, second := "x2-devir-bir"+testEmailSuffix, "x2-devir-iki"+testEmailSuffix
	x2Cleanup(t, first, second)
	restoreGlobal(t, store, panel.KeyBeaconSites)
	configure := func(sites ...string) {
		if err := store.SetSetting(ctx, panel.KeyBeaconSites, "", sites, nil); err != nil {
			t.Fatal(err)
		}
	}
	configure(x2SiteA, x2SiteB)
	boss := makeUser(t, store, "x2-patron", false)
	partner := makeUser(t, store, "x2-ortak", false)
	for _, site := range []string{x2SiteA, x2SiteB} {
		for _, u := range []panel.User{boss, partner} {
			if err := store.AddMember(ctx, site, u.ID, panel.RoleOwner, panel.Grant{}); err != nil {
				t.Fatal(err)
			}
		}
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	partnerClient := signedIn(t, server.URL, partner.Email)
	post(t, partnerClient, server.URL+TechnicalDoorPath, url.Values{"onay": {"1"}})
	handover := server.URL + SetupPathPrefix + "devir"
	mint := func(email string, sites ...string) (int, string) {
		st, body := post(t, partnerClient, handover, url.Values{"eposta": {email}, "site": sites})
		if m := claimLinkPattern.FindStringSubmatch(body); m != nil {
			return st, m[1][strings.Index(m[1], ClaimPathPrefix):]
		}
		return st, ""
	}

	st, page := get(t, partnerClient, handover)
	if st != http.StatusOK || !strings.Contains(page, `name="site" value="`+x2SiteB+`"`) {
		t.Fatalf("the handover page (%d) does not say which sites the link gives", st)
	}
	if st, link := mint(first); link != "" || st != http.StatusBadRequest {
		t.Errorf("no site chosen: answered %d with link %q, want a refusal", st, link)
	}

	// One customer's link, for one site.
	st, link := mint(first, x2SiteA, "uydurma-site")
	if link == "" {
		t.Fatalf("minting answered %d and no link", st)
	}
	if st, _ := post(t, newClient(t, server.URL), server.URL+link, join("birinci-musteri-1")); st != http.StatusOK {
		t.Fatalf("claiming answered %d", st)
	}
	user, err := store.UserByEmail(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	var owns []string
	// The store's own pool: this server has a schema to itself.
	if err := store.Pool().QueryRow(ctx,
		`SELECT coalesce(array_agg(site_id ORDER BY site_id), '{}') FROM panel_site_members WHERE user_id = $1`, user.ID).Scan(&owns); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(owns, []string{x2SiteA}) {
		t.Errorf("the new owner owns %v, want only %s", owns, x2SiteA)
	}

	// Withdrawn from the page.
	_, link = mint(second, x2SiteB)
	claims, err := store.OpenOwnerClaims(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(claims, func(c panel.OwnerClaim) bool { return c.Email == second })
	if i < 0 {
		t.Fatal("the open invitation is not listed")
	}
	if st, _ := post(t, partnerClient, handover, url.Values{"islem": {"geri-al"},
		"davet": {strconv.FormatInt(claims[i].ID, 10)}}); st != http.StatusOK {
		t.Errorf("withdrawing answered %d", st)
	}
	if st, _ := get(t, newClient(t, server.URL), server.URL+link); st != http.StatusNotFound {
		t.Errorf("a withdrawn handover link answers %d, want 404", st)
	}

	// And one that outlives its minter: the partner is let go.
	_, link = mint(second, x2SiteB)
	if err := store.RemoveMember(ctx, x2SiteB, partner.ID, &boss.ID); err != nil {
		t.Fatal(err)
	}
	c := newClient(t, server.URL)
	if st, _ := post(t, c, server.URL+link, join("giden-ortagin-yedegi")); st == http.StatusOK {
		t.Error("an account let go still made a new owner through a link it had kept")
	}
	if _, err := store.UserByEmail(ctx, second); err == nil {
		t.Error("the account was created")
	}
}
