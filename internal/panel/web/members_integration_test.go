//go:build integration

// Roles, and the refusals that make them mean something.
//
// Every test here has a matching pair: the thing an authorised person
// can do, and the same request from somebody who may not. A permission
// check with only the allowed half tested is a permission check nobody
// has watched fail.

package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/panel"
)

// signedIn returns a client already holding a session for a user.
func signedIn(t *testing.T, base, email string) *http.Client {
	t.Helper()
	c := newClient(t, base)
	resp := signIn(t, c, base, email, testAccountPassword)
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("signing %s in answered %d", email, resp.StatusCode)
	}
	return c
}

// post submits a form to a page, taking its CSRF token from a prior GET
// of the same page.
func post(t *testing.T, c *http.Client, pageURL string, form url.Values) (int, string) {
	t.Helper()
	_, body := get(t, c, pageURL)
	return postWithToken(t, c, pageURL, csrfFrom(t, body), form)
}

// postWithToken submits with a token taken from somewhere else.
//
// It exists for the forged-request tests. A CSRF token belongs to the
// session, not to the page, so somebody refused on one page can still
// carry a perfectly valid token from another - which is exactly the
// request a permission check has to survive. Taking the token from the
// page being attacked would make those tests fail for the wrong reason:
// no token, rather than no authority.
func postWithToken(t *testing.T, c *http.Client, pageURL, token string, form url.Values) (int, string) {
	t.Helper()
	form.Set("csrf_token", token)
	resp, err := c.PostForm(pageURL, form)
	if err != nil {
		t.Fatalf("POST %s: %v", pageURL, err)
	}
	body := readBody(t, resp)
	// The page walk in marker_integration_test.go only opens pages. An
	// answer to a form is a page nobody can open, so it is read here,
	// where every form this suite sends passes through.
	assertNoMarker(t, "POST "+pageURL, body)
	return resp.StatusCode, body
}

// sessionToken fetches a CSRF token from a page this client may see.
func sessionToken(t *testing.T, c *http.Client, base string) string {
	t.Helper()
	_, body := get(t, c, base+AccountPath)
	return csrfFrom(t, body)
}

func TestMembersPageEnforcesTheRoleItDraws(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	const site = "uye-testi"

	owner := makeUser(t, store, "sahip", false)
	admin := makeUser(t, store, "yonetici", false)
	viewer := makeUser(t, store, "izleyici", false)
	outsider := makeUser(t, store, "yabanci", false)

	for _, m := range []struct {
		id   int64
		role string
	}{
		{owner.ID, "owner"}, {admin.ID, "admin"}, {viewer.ID, "viewer"},
	} {
		if err := store.AddMember(ctx, site, m.id, roleOf(m.role), panel.Grant{}); err != nil {
			t.Fatalf("AddMember(%s): %v", m.role, err)
		}
	}

	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	page := server.URL + memberPath(site)

	// ---- an owner sees the page ----
	ownerClient := signedIn(t, server.URL, owner.Email)
	status, body := get(t, ownerClient, page)
	if status != http.StatusOK {
		t.Fatalf("the owner got %d", status)
	}
	for _, want := range []string{owner.Email, admin.Email, viewer.Email} {
		if !strings.Contains(body, want) {
			t.Errorf("the member list is missing %s", want)
		}
	}

	// ---- a viewer is refused, and it is a refusal not a disguise ----
	//
	// 403 rather than 404: the viewer is looking at this site, they know
	// it exists, and telling them "this needs a role you do not have"
	// beats a page pretending not to be there.
	viewerClient := signedIn(t, server.URL, viewer.Email)
	if status, _ := get(t, viewerClient, page); status != http.StatusForbidden {
		t.Errorf("a viewer got %d on the member page, want 403", status)
	}
	// And the refusal is not only in the GET: posting the form directly
	// must fail too, because hiding a form is not authorisation. The
	// token comes from the viewer's own account page - a real session
	// carrying a real token, which is the request that has to be
	// refused on authority alone.
	postStatus, _ := postWithToken(t, viewerClient, page, sessionToken(t, viewerClient, server.URL),
		url.Values{
			"islem": {"cikar"}, "kullanici": {strconv.FormatInt(admin.ID, 10)},
		})
	if postStatus != http.StatusForbidden {
		t.Errorf("a viewer's POST answered %d, want 403", postStatus)
	}

	// ---- somebody with no membership does not learn the site exists ----
	outsiderClient := signedIn(t, server.URL, outsider.Email)
	if status, _ := get(t, outsiderClient, page); status != http.StatusNotFound {
		t.Errorf("a non-member got %d, want 404 - a 403 confirms the site exists", status)
	}

	// ---- an admin may not grant ownership ----
	//
	// The select never offers it. This posts it anyway, which is what an
	// admin who reads the HTML would do.
	adminClient := signedIn(t, server.URL, admin.Email)
	status, body = post(t, adminClient, page, url.Values{
		"islem": {"rol"}, "kullanici": {strconv.FormatInt(viewer.ID, 10)}, "rol": {"owner"},
	})
	if status != http.StatusBadRequest {
		t.Errorf("an admin promoting somebody to owner answered %d, want a refusal", status)
	}
	if !strings.Contains(body, "üstünde bir rol veremezsiniz") {
		t.Errorf("the refusal does not explain itself: %q", messageOf(body))
	}
	// And it did not happen.
	if access, err := store.AccessFor(ctx, principalOf(viewer.ID), site); err != nil {
		t.Fatal(err)
	} else if access.Role != "viewer" {
		t.Fatalf("the viewer became %q; the check was cosmetic", access.Role)
	}

	// ---- an owner may ----
	status, _ = post(t, ownerClient, page, url.Values{
		"islem": {"rol"}, "kullanici": {strconv.FormatInt(admin.ID, 10)}, "rol": {"owner"},
	})
	if status != http.StatusOK {
		t.Errorf("an owner promoting an admin answered %d", status)
	}
}

// The page had been saying, in a comment beside the role select, that
// an owner may be re-roled by another owner and not by an admin. It was
// not true: the select was filtered by what the viewer may hand out and
// never by whose row it sat on, so an administrator was offered a menu
// and a button that both changed an owner.
//
// Tested from the rendered page rather than only from the store, because
// a control that always fails is its own defect even when the failure is
// correct.
func TestAnAdminIsNotOfferedAWayToChangeAnOwner(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	const site = "sahip-satiri-testi"

	owner := makeUser(t, store, "satir-sahip", false)
	admin := makeUser(t, store, "satir-admin", false)
	viewer := makeUser(t, store, "satir-izleyici", false)
	for _, m := range []struct {
		id   int64
		role string
	}{{owner.ID, "owner"}, {admin.ID, "admin"}, {viewer.ID, "viewer"}} {
		if err := store.AddMember(ctx, site, m.id, roleOf(m.role), panel.Grant{}); err != nil {
			t.Fatal(err)
		}
	}

	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	page := server.URL + memberPath(site)

	_, body := get(t, signedIn(t, server.URL, admin.Email), page)
	ownerField := `name="kullanici" value="` + strconv.FormatInt(owner.ID, 10) + `"`
	viewerField := `name="kullanici" value="` + strconv.FormatInt(viewer.ID, 10) + `"`
	if strings.Contains(body, ownerField) {
		t.Errorf("the page offered an admin a form aimed at an owner")
	}
	if !strings.Contains(body, viewerField) {
		t.Errorf("the page offered an admin no form aimed at a viewer, so the check above proves nothing")
	}

	// An owner sees both, which is what makes the absence above a rule
	// rather than the page simply having stopped drawing forms.
	_, body = get(t, signedIn(t, server.URL, owner.Email), page)
	if !strings.Contains(body, viewerField) {
		t.Errorf("an owner was offered no form aimed at a viewer")
	}
	if !strings.Contains(body, `name="kullanici" value="`+strconv.FormatInt(admin.ID, 10)+`"`) {
		t.Errorf("an owner was offered no form aimed at an admin")
	}
}

// TestTheLastOwnerCannotBeRemoved is the store's rule seen from the
// page. What is being tested is not the rule - that has its own test -
// but that the page turns it into a sentence instead of a 500.
func TestTheLastOwnerCannotBeRemoved(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	const site = "son-sahip-testi"

	owner := makeUser(t, store, "tek-sahip", false)
	helper := makeUser(t, store, "yardimci", false)
	if err := store.AddMember(ctx, site, owner.ID, roleOf("owner"), panel.Grant{}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddMember(ctx, site, helper.ID, roleOf("admin"), panel.Grant{}); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	page := server.URL + memberPath(site)
	helperClient := signedIn(t, server.URL, helper.Email)
	ownerClient := signedIn(t, server.URL, owner.Email)

	// The admin does not reach the last-owner rule at all: an owner is
	// above them, so the refusal comes one rule earlier. Two sentences
	// rather than one, because they say different things to the person
	// reading them - "you may not touch this person" is not "this site
	// needs somebody who owns it", and offering the second when the first
	// is true would tell an administrator to go and promote a colleague.
	status, body := post(t, helperClient, page, url.Values{
		"islem": {"cikar"}, "kullanici": {strconv.FormatInt(owner.ID, 10)},
	})
	if status == http.StatusInternalServerError {
		t.Fatal("the authority rule surfaced as a server error")
	}
	if !strings.Contains(body, "rolü sizinkinin üstünde") {
		t.Errorf("an admin removing an owner was not refused by authority: %q", messageOf(body))
	}
	_, body = post(t, helperClient, page, url.Values{
		"islem": {"rol"}, "kullanici": {strconv.FormatInt(owner.ID, 10)}, "rol": {"admin"},
	})
	if !strings.Contains(body, "rolü sizinkinin üstünde") {
		t.Errorf("an admin demoting an owner was not refused by authority: %q", messageOf(body))
	}

	// The owner may act on themselves, and that is where the last-owner
	// rule stands. The page does not draw either button next to your own
	// name; the form still arrives, so the refusal has to be real.
	status, body = post(t, ownerClient, page, url.Values{
		"islem": {"cikar"}, "kullanici": {strconv.FormatInt(owner.ID, 10)},
	})
	if status == http.StatusInternalServerError {
		t.Fatal("the last-owner rule surfaced as a server error")
	}
	if !strings.Contains(body, "en az bir sahibi olmalı") {
		t.Errorf("the page did not explain the refusal: %q", messageOf(body))
	}
	// And demotion is refused for the same reason, by the same rule.
	_, body = post(t, ownerClient, page, url.Values{
		"islem": {"rol"}, "kullanici": {strconv.FormatInt(owner.ID, 10)}, "rol": {"admin"},
	})
	if !strings.Contains(body, "en az bir sahibi olmalı") {
		t.Errorf("demoting the last owner was not refused: %q", messageOf(body))
	}

	// The owner is still there.
	access, err := store.AccessFor(ctx, principalOf(owner.ID), site)
	if err != nil {
		t.Fatal(err)
	}
	if access.Role != "owner" {
		t.Fatalf("the site lost its last owner; role is now %q", access.Role)
	}
}

// TestAddingAMemberDoesTheRightThingForBothKindsOfAddress.
//
// This test used to be named for the limitation: adding somebody needed
// an account that already existed, and the page said so. C9.1 removed
// the limitation, so the assertion moved rather than the test - the
// same form, the same two addresses, and now two outcomes instead of one
// outcome and one apology.
//
// Kept as one test because it is one claim: the person filling the form
// does not know which kind of address they typed, and should not have to.
func TestAddingAMemberDoesTheRightThingForBothKindsOfAddress(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	const site = "davet-testi"

	owner := makeUser(t, store, "davet-sahibi", false)
	guest := makeUser(t, store, "davetli", false)
	if err := store.AddMember(ctx, site, owner.ID, roleOf("owner"), panel.Grant{}); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	page := server.URL + memberPath(site)
	client := signedIn(t, server.URL, owner.Email)

	// An address nobody has an account for: an invitation, and a link on
	// the page. The link is the whole point - it is shown once, because
	// only its hash is stored.
	status, body := post(t, client, page, url.Values{
		"islem": {"ekle"}, "eposta": {"kimse" + testEmailSuffix}, "rol": {"viewer"},
	})
	if status != http.StatusOK {
		t.Errorf("inviting an address with no account answered %d: %q", status, messageOf(body))
	}
	if !strings.Contains(body, JoinPathPrefix) {
		t.Errorf("the page shows no invitation link after inviting somebody.\n" +
			"Only the hash is stored, so a page that does not print it here has " +
			"minted an invitation nobody can ever use")
	}
	if strings.Contains(body, "hesap yok") {
		t.Error("the page still apologises for not being able to invite")
	}
	// And the invitation is real: it is listed as pending, for the right
	// address and role.
	invites, err := store.OpenMemberInvites(ctx, site)
	if err != nil {
		t.Fatal(err)
	}
	if len(invites) != 1 {
		t.Fatalf("%d open invitations after inviting one person", len(invites))
	}
	if invites[0].Email != "kimse"+testEmailSuffix || invites[0].Role != roleOf("viewer") {
		t.Errorf("the invitation is for %q at %q; the form said %q at viewer",
			invites[0].Email, invites[0].Role, "kimse"+testEmailSuffix)
	}

	// One that does: invited like anybody else, and on the site only once
	// that account accepts (PLAN §X2).
	status, body = post(t, client, page, url.Values{
		"islem": {"ekle"}, "eposta": {guest.Email}, "rol": {"viewer"},
	})
	if status != http.StatusOK {
		t.Fatalf("inviting an existing account answered %d: %q", status, messageOf(body))
	}
	role := func() panel.Role {
		access, err := store.AccessFor(ctx, principalOf(guest.ID), site)
		if err != nil {
			t.Fatal(err)
		}
		return access.Role
	}
	if got := role(); got != "" {
		t.Fatalf("the account holds %q before accepting anything", got)
	}
	link := server.URL + linkPattern.FindString(body)
	guestClient := signedIn(t, server.URL, guest.Email)
	if status, body = post(t, guestClient, link, url.Values{}); status != http.StatusSeeOther {
		t.Fatalf("accepting answered %d: %q", status, messageOf(body))
	}
	if got := role(); got != "viewer" {
		t.Fatalf("after accepting the role is %q, want viewer", got)
	}
}

// TestASuperadminReachesEverySite: hosting the deployment is what that
// means, and hiding it behind membership rows would only produce an
// operator quietly granting themselves one.
func TestASuperadminReachesEverySite(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	const site = "operator-testi"

	owner := makeUser(t, store, "site-sahibi", false)
	operator := makeUser(t, store, "isletmeci", true)
	if err := store.AddMember(ctx, site, owner.ID, roleOf("owner"), panel.Grant{}); err != nil {
		t.Fatal(err)
	}
	_ = ctx

	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	client := signedIn(t, server.URL, operator.Email)

	status, body := get(t, client, server.URL+memberPath(site))
	if status != http.StatusOK {
		t.Fatalf("the operator got %d on a site they have no membership on", status)
	}
	// And the chrome says so, so nobody forgets whose data is on screen.
	if !strings.Contains(body, "İşletmeci olarak görüyorsunuz") {
		t.Error("the page does not say this is operator access")
	}
}

// The add form's resting state was "make this person an owner".
//
// Found by taking a screenshot and looking at it. Nothing was broken:
// ValidRoles is in descending authority, nothing marked a default, and a
// select with no marked option shows its first. So the safest-looking
// action on the page - fill in an address, press Ekle - handed over the
// site, and ownership is the one role the person granting it cannot take
// back.
//
// Two halves, because the first fix was not enough: the handler computed
// the default and the template dropped it on the floor. A test that only
// read the Go value would have passed against a page that still said
// "Sahip".
func TestTheAddFormStartsAtTheLeastAuthority(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	const site = "varsayilan-rol-testi"

	owner := makeUser(t, store, "varsayilan-sahip", false)
	admin := makeUser(t, store, "varsayilan-admin", false)
	if err := store.AddMember(ctx, site, owner.ID, roleOf("owner"), panel.Grant{}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddMember(ctx, site, admin.ID, roleOf("admin"), panel.Grant{}); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	page := server.URL + memberPath(site)

	for _, who := range []struct {
		what  string
		email string
	}{{"an owner", owner.Email}, {"an admin", admin.Email}} {
		_, body := get(t, signedIn(t, server.URL, who.email), page)
		// Only the add form's select. Every row above it has one too,
		// and the owner's row legitimately marks "owner" - a claim looked
		// for in a larger unit than the one that makes it is a claim
		// about the wrong thing.
		sel := addRoleSelect(t, body)
		if !strings.Contains(sel, `<option value="viewer" selected>`) {
			t.Errorf("%s: the add form does not mark the viewer option, so the browser "+
				"will show whichever comes first: %s", who.what, sel)
		}
		if strings.Contains(sel, `<option value="owner" selected>`) {
			t.Errorf("%s: the add form marks the owner option as its default", who.what)
		}
	}
}

// addRoleSelect returns just the add form's role select.
func addRoleSelect(t *testing.T, body string) string {
	t.Helper()
	_, after, ok := strings.Cut(body, `<select id="ekle-rol"`)
	if !ok {
		t.Fatal("the members page has no add-member role select")
	}
	inner, _, ok := strings.Cut(after, "</select>")
	if !ok {
		t.Fatal("the add-member role select is never closed")
	}
	return inner
}

// Temporary access, from the form that grants it to the page that shows
// it - and then the moment it runs out, with nothing having run.
//
// The store has its own test for the rule. This one is about the two
// things only the page can be wrong about: that the form's length
// actually reaches the grant, and that somebody whose access has ended
// leaves the member table without leaving the page.
func TestTemporaryAccessIsGrantedShownAndThenGone(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	const site = "sureli-erisim-testi"

	owner := makeUser(t, store, "sureli-sahip", false)
	guest := makeUser(t, store, "sureli-konuk", false)
	if err := store.AddMember(ctx, site, owner.ID, roleOf("owner"), panel.Grant{}); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	page := server.URL + memberPath(site)
	ownerClient := signedIn(t, server.URL, owner.Email)

	// ---- the form's length reaches the grant ----
	//
	// On somebody already on the site: a new person is invited, and the
	// invitation carries the length (store test).
	if err := store.AddMember(ctx, site, guest.ID, roleOf("viewer"), panel.Grant{}); err != nil {
		t.Fatal(err)
	}
	status, body := post(t, ownerClient, page, url.Values{
		"islem": {"ekle"}, "eposta": {guest.Email}, "rol": {"viewer"}, "sure": {"7"},
	})
	if status != http.StatusOK {
		t.Fatalf("adding a member for seven days answered %d: %q", status, messageOf(body))
	}
	members, err := store.Members(ctx, site)
	if err != nil {
		t.Fatal(err)
	}
	var expires *time.Time
	for _, m := range members {
		if m.UserID == guest.ID {
			expires = m.Expires
		}
	}
	if expires == nil {
		t.Fatal("the form offered a length and the membership has no end date")
	}
	if d := time.Until(*expires); d < 6*24*time.Hour || d > 8*24*time.Hour {
		t.Errorf("the membership ends in %v; the form asked for seven days", d)
	}

	// ---- a length nobody was offered is refused ----
	status, body = post(t, ownerClient, page, url.Values{
		"islem": {"ekle"}, "eposta": {guest.Email}, "rol": {"viewer"}, "sure": {"3650"},
	})
	if status != http.StatusBadRequest {
		t.Errorf("a hand-edited access length answered %d, want a refusal", status)
	}
	if !strings.Contains(body, "sunulan seçeneklerden biri değil") {
		t.Errorf("the refusal does not explain itself: %q", messageOf(body))
	}

	// ---- and an ownership cannot be given one ----
	_, body = post(t, ownerClient, page, url.Values{
		"islem": {"ekle"}, "eposta": {guest.Email}, "rol": {"owner"}, "sure": {"7"},
	})
	if !strings.Contains(body, "Sahiplik süreli olamaz") {
		t.Errorf("a temporary ownership was not refused with its own sentence: %q", messageOf(body))
	}

	// ---- once it has run out ----
	//
	// Backdated directly rather than by waiting. What is being tested is
	// what the page does with a row whose date has passed, and nothing in
	// this product notices that moment - which is the claim.
	if _, err := store.Pool().Exec(ctx,
		`UPDATE panel_site_members SET expires_at = now() - interval '1 hour'
		  WHERE site_id = $1 AND user_id = $2`, site, guest.ID); err != nil {
		t.Fatal(err)
	}

	_, body = get(t, ownerClient, page)
	if !strings.Contains(body, "Süresi dolmuş erişimler") {
		t.Error("the members page does not list the access that ended; then nothing can explain it")
	}
	// In its own section, and not still in the table above it. The two
	// lists are separated by that heading, so the guest's address must
	// appear only after it.
	head, tail, found := strings.Cut(body, "Süresi dolmuş erişimler")
	if !found {
		t.Fatal("no expired section to split on")
	}
	if strings.Contains(head, guest.Email) {
		t.Error("an expired member is still listed among the people who can see this site")
	}
	if !strings.Contains(tail, guest.Email) {
		t.Error("the expired section does not name the person whose access ended")
	}

	// And the access really is gone: the site itself answers 404, because
	// somebody with no membership is not told the site exists.
	guestClient := signedIn(t, server.URL, guest.Email)
	if status, _ := get(t, guestClient, server.URL+sitePath(site)); status != http.StatusNotFound {
		t.Errorf("an expired member got %d on the site page, want 404", status)
	}
}

// roleOf and principalOf are one-line adapters so the tests above read
// as prose. They are here rather than in the panel package because they
// are only ever useful in a test.
func roleOf(s string) panel.Role { return panel.Role(s) }

func principalOf(userID int64) panel.Principal {
	return panel.Principal{Kind: panel.PrincipalUser, UserID: userID}
}
