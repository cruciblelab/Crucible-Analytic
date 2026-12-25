//go:build integration

package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/cruciblelab/crucible-analytic/internal/panel"
	"github.com/cruciblelab/crucible-analytic/internal/panel/preflight"
	"github.com/cruciblelab/crucible-analytic/internal/sealed"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// testSecretKey is a fresh secret_key.
func testSecretKey(t *testing.T) sealed.Key {
	t.Helper()
	var raw [sealed.KeySize]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	key, err := sealed.ParseKey(hex.EncodeToString(raw[:]))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// secretOf is an account's authenticator secret, for a test that has to
// play the authenticator app.
func secretOf(t *testing.T, srv *Server, user panel.User) string {
	t.Helper()
	secret, err := panel.OpenTOTP(srv.SecretKey, user)
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

// panelTables is every row of every table the panel owns, as somebody
// holding a dump would read it: text as text, bytea as its bytes.
//
// The tables and their columns are read from the catalogue, so a table
// added later is looked through without anybody remembering this file.
func panelTables(t *testing.T) map[string]string {
	t.Helper()
	ctx := context.Background()
	admin := testdb.Admin(t)

	columns := map[string][]string{}
	rows, err := admin.Query(ctx, `
		SELECT table_name, column_name, data_type FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name LIKE 'panel\_%'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var table, column, kind string
		if err := rows.Scan(&table, &column, &kind); err != nil {
			t.Fatal(err)
		}
		expr := `coalesce("` + column + `"::text, '')`
		if kind == "bytea" {
			expr = `coalesce(encode("` + column + `", 'escape'), '')`
		}
		columns[table] = append(columns[table], expr)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(columns) < 10 {
		t.Fatalf("read %d panel tables from the catalogue; the query is looking in the wrong place", len(columns))
	}

	out := map[string]string{}
	for table, exprs := range columns {
		var all string
		err := admin.QueryRow(ctx, `SELECT coalesce(string_agg(`+strings.Join(exprs, ` || ' ' || `)+
			`, E'\n'), '') FROM "`+table+`"`).Scan(&all)
		if err != nil {
			t.Fatalf("reading %s: %v", table, err)
		}
		out[table] = all
	}
	return out
}

func cookieOf(t *testing.T, c *http.Client, base string) string {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, cookie := range c.Jar.Cookies(u) {
		if strings.Contains(cookie.Name, "session") {
			return cookie.Value
		}
	}
	t.Fatal("the client holds no session cookie")
	return ""
}

// TestACopyOfTheDatabaseOpensNothing.
//
// A dump copied to storage nobody watches, a replica handed to a
// supplier, a disk snapshot: each is the panel's tables without its
// configuration file. Whoever reads one must come away with nothing that
// signs in - not the password, not the authenticator secret, not a
// session somebody has open right now.
//
// Two of the three failed on the real panel (2026-12-25): the secret was
// in clear in panel_users and, while it was being enrolled, in
// panel_sessions; and a token read from panel_sessions was a signed-in
// browser, past the password and the code.
func TestACopyOfTheDatabaseOpensNothing(t *testing.T) {
	srv, store := setupTestServer(t)
	user := makeUser(t, store, "kopya", false)
	server := httptest.NewServer(srv.Handler())
	defer server.Close()

	client := newClient(t, server.URL)
	signIn(t, client, server.URL, user.Email, testAccountPassword).Body.Close()
	page := server.URL + AccountPath
	if status, _ := post(t, client, page, url.Values{"islem": {"2fa-basla"}}); status != http.StatusOK {
		t.Fatalf("starting enrolment answered %d", status)
	}
	_, body := get(t, client, page)
	secret := manualKeyFrom(t, body)

	look := func(when string, wanted map[string]string) {
		t.Helper()
		for table, rows := range panelTables(t) {
			for name, value := range wanted {
				if strings.Contains(rows, value) {
					t.Errorf("%s: %s is readable in %s", when, name, table)
				}
			}
		}
	}
	look("while enrolling", map[string]string{
		"the authenticator secret": secret, "the session cookie": cookieOf(t, client, server.URL),
	})

	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if status, body := post(t, client, page, url.Values{"islem": {"2fa-onayla"}, "kod": {code}}); status != http.StatusOK {
		t.Fatalf("confirming answered %d: %s", status, messageOf(body))
	}
	look("once enrolled", map[string]string{
		"the authenticator secret": secret, "the session cookie": cookieOf(t, client, server.URL),
		"the password": testAccountPassword,
	})

	// The probe itself: what is there is found. Without this a scan of
	// the wrong rows reads as a clean database.
	if !strings.Contains(panelTables(t)["panel_users"], user.Email) {
		t.Fatal("the account is not in what was read, so nothing above means anything")
	}

	// And a token taken from the table is not a cookie.
	admin := testdb.Admin(t)
	rows, err := admin.Query(context.Background(), `SELECT token FROM panel_sessions`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	tried := 0
	for rows.Next() {
		var token string
		if err := rows.Scan(&token); err != nil {
			t.Fatal(err)
		}
		tried++
		req, _ := http.NewRequest(http.MethodGet, page, nil)
		req.AddCookie(&http.Cookie{Name: "cap_session", Value: token})
		resp, err := newClient(t, server.URL).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			t.Error("a token read from panel_sessions opened the account page")
		}
	}
	if tried == 0 {
		t.Fatal("no session in the table; nothing was tried")
	}

	// The browser that signed in is still signed in, and the code still
	// works: closed to a copy, not to its owner.
	if wantsSignIn(t, client, server.URL) {
		t.Error("the person's own session ended")
	}
	again := newClient(t, server.URL)
	signIn(t, again, server.URL, user.Email, testAccountPassword).Body.Close()
	next, err := totp.GenerateCode(secret, time.Now().Add(30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	submitCode(t, again, server.URL, next).Body.Close()
	if wantsSignIn(t, again, server.URL) {
		t.Error("a right code no longer signs in")
	}
}

// TestAFactorThatCannotBeReadShutsTheDoorAndSaysWhy.
//
// secret_key was replaced, or the data was restored onto a machine with
// another one. The account still has a second factor and nobody can check
// a code against it. Letting the password through alone would turn a
// changed file into a way round every second factor; saying "wrong code"
// would send the person to look at a phone that is fine.
func TestAFactorThatCannotBeReadShutsTheDoorAndSaysWhy(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	user := makeUser(t, store, "okunamayan", false)
	secret := enrolTOTP(t, srv, user)
	codes := recoveryFor(t, store, user)

	srv.SecretKey = testSecretKey(t)
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	lang := srv.Renderer.Catalogs().ByCode("tr")
	says := lang.T("giris.dogrulama.okunamiyor")

	client := newClient(t, server.URL)
	resp := signIn(t, client, server.URL, user.Email, testAccountPassword)
	resp.Body.Close()
	if got := resp.Header.Get("Location"); got != SecondFactorPath {
		t.Fatalf("the password led to %q, want the code page", got)
	}
	_, body := get(t, client, server.URL+SecondFactorPath)
	if !strings.Contains(body, says) {
		t.Error("the code page does not say the second factor cannot be read")
	}
	if strings.Contains(body, `name="kod"`) {
		t.Error("the code page still asks for a code nothing can check")
	}

	// A right code, posted anyway, opens nothing and costs nothing.
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_, form := get(t, client, server.URL+RecoveryPath)
	status, body := postWithToken(t, client, server.URL+SecondFactorPath, csrfFrom(t, form), url.Values{"kod": {code}})
	if status == http.StatusSeeOther || !strings.Contains(body, says) {
		t.Errorf("a code against an unreadable factor answered %d", status)
	}
	if !wantsSignIn(t, client, server.URL) {
		t.Fatal("an unreadable second factor was skipped")
	}
	if n := failuresOf(t, user.Email); n != 0 {
		t.Errorf("%d failures counted against somebody who did nothing wrong", n)
	}

	// A recovery code is the way back, without having to know that the
	// box about the second factor is the one that matters.
	const password = "okunamayan-icin-yeni-parola"
	resp, _ = postNoFollow(t, newClient(t, server.URL), server.URL+RecoveryPath, url.Values{
		"eposta": {user.Email}, "kod": {panel.FormatRecoveryCode(codes[0])},
		"yeni_parola": {password}, "yeni_parola_tekrar": {password},
	})
	if got := resp.Header.Get("Location"); got != AccountPath {
		t.Errorf("recovery led to %q, want the account page, where it can be turned on again", got)
	}
	after, err := store.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.HasTOTP() {
		t.Error("the unreadable second factor is still on the account, which nobody can now enter")
	}
}

// The Health row is about the accounts there are and the key this panel
// runs with, not about a configuration nobody handed it.
func TestHealthReadsTheAccountsForTheSecondFactorRow(t *testing.T) {
	srv, store := setupTestServer(t)
	ctx := context.Background()
	user := makeUser(t, store, "saglik-iki-faktor", false)
	enrolTOTP(t, srv, user)

	row := func() preflight.CheckResult {
		t.Helper()
		for _, result := range srv.Preflight.Run(ctx, srv.preflightConfig()) {
			if result.ID == "totp.sealed" {
				return result
			}
		}
		t.Fatal("no row about the second factors")
		return preflight.CheckResult{}
	}
	if got := row(); got.Status == preflight.CheckSkip || got.Status == preflight.CheckFail {
		t.Errorf("with the right key: %s %q", got.Status, got.Detail)
	}
	srv.SecretKey = testSecretKey(t)
	if got := row(); got.Status != preflight.CheckFail {
		t.Errorf("with another key: %s %q", got.Status, got.Detail)
	}
}
