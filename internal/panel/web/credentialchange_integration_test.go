//go:build integration

// What happens to an account's other sessions when its password or second
// factor changes, driven with two real browsers' worth of cookies.

package web

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/argon2"

	"github.com/cruciblelab/crucible-analytic/internal/panel"
)

// wantsSignIn reports whether the account page sends this browser away.
func wantsSignIn(t *testing.T, c *http.Client, base string) bool {
	t.Helper()
	prev := c.CheckRedirect
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	defer func() { c.CheckRedirect = prev }()
	resp, err := c.Get(base + AccountPath)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return false
	case http.StatusSeeOther, http.StatusFound:
		return true
	}
	t.Fatalf("the account page answered %d", resp.StatusCode)
	return false
}

// TestChangingTheCredentialsEndsEveryOtherSession.
//
// Somebody changes their password because they think another person is in
// their account. Until this was written the panel said, in small print,
// that the other person stayed signed in for up to twelve hours.
//
// The browser that made the change stays. Being thrown out by one's own
// change teaches people not to make it.
func TestChangingTheCredentialsEndsEveryOtherSession(t *testing.T) {
	srv, store := setupTestServer(t)
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	page := server.URL + AccountPath

	mine := func(t *testing.T, name string) (panel.User, *http.Client, *http.Client) {
		t.Helper()
		user := makeUser(t, store, name, false)
		here := signedIn(t, server.URL, user.Email)
		there := signedIn(t, server.URL, user.Email)
		if wantsSignIn(t, there, server.URL) {
			t.Fatal("the other device is not signed in to begin with")
		}
		return user, here, there
	}
	outcome := func(t *testing.T, here, there *http.Client) {
		t.Helper()
		if !wantsSignIn(t, there, server.URL) {
			t.Error("the other device is still signed in")
		}
		if wantsSignIn(t, here, server.URL) {
			t.Error("the device that made the change was signed out by it")
		}
	}

	t.Run("password", func(t *testing.T) {
		_, here, there := mine(t, "oturum-parola")
		status, body := post(t, here, page, url.Values{
			"islem":              {"parola"},
			"mevcut_parola":      {testAccountPassword},
			"yeni_parola":        {"yepyeni-bir-parola-burada"},
			"yeni_parola_tekrar": {"yepyeni-bir-parola-burada"},
		})
		if status != http.StatusOK {
			t.Fatalf("the change answered %d: %q", status, messageOf(body))
		}
		outcome(t, here, there)
	})

	t.Run("a refused change ends nothing", func(t *testing.T) {
		_, here, there := mine(t, "oturum-ret")
		if status, _ := post(t, here, page, url.Values{
			"islem":              {"parola"},
			"mevcut_parola":      {"bu-parola-yanlis-ama-uzun"},
			"yeni_parola":        {"yepyeni-bir-parola-burada"},
			"yeni_parola_tekrar": {"yepyeni-bir-parola-burada"},
		}); status != http.StatusBadRequest {
			t.Fatalf("a wrong current password answered %d", status)
		}
		if wantsSignIn(t, there, server.URL) || wantsSignIn(t, here, server.URL) {
			t.Error("a guess at the password signed somebody out")
		}
	})

	t.Run("second factor on, then off", func(t *testing.T) {
		user, here, there := mine(t, "oturum-2fa")
		status, body := post(t, here, page, url.Values{"islem": {"2fa-basla"}})
		if status != http.StatusOK {
			t.Fatalf("starting enrolment answered %d", status)
		}
		if wantsSignIn(t, there, server.URL) {
			t.Error("starting an enrolment nobody has confirmed signed the other device out")
		}
		code, err := totp.GenerateCode(manualKeyFrom(t, body), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if status, body = post(t, here, page, url.Values{
			"islem": {"2fa-onayla"}, "kod": {code},
		}); status != http.StatusOK {
			t.Fatalf("confirming answered %d: %q", status, messageOf(body))
		}
		outcome(t, here, there)

		// Turning it off is the other direction and the same rule. The
		// second device has to come in again first, by the code form.
		fresh, err := store.UserByID(context.Background(), user.ID)
		if err != nil {
			t.Fatal(err)
		}
		there = newClient(t, server.URL)
		signIn(t, there, server.URL, user.Email, testAccountPassword).Body.Close()
		next, err := totp.GenerateCode(secretOf(t, srv, fresh), time.Now().Add(30*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		submitCode(t, there, server.URL, next).Body.Close()
		if wantsSignIn(t, there, server.URL) {
			t.Fatal("the other device could not sign in with its code")
		}
		if status, body = post(t, here, page, url.Values{
			"islem": {"2fa-kapat"}, "mevcut_parola": {testAccountPassword},
		}); status != http.StatusOK {
			t.Fatalf("turning two-factor off answered %d: %q", status, messageOf(body))
		}
		outcome(t, here, there)
	})

	t.Run("a recovery code", func(t *testing.T) {
		user, _, there := mine(t, "oturum-kurtarma")
		codes := recoveryFor(t, store, user)
		here := newClient(t, server.URL)
		resp, _ := postNoFollow(t, here, server.URL+RecoveryPath, url.Values{
			"eposta":             {user.Email},
			"kod":                {panel.FormatRecoveryCode(codes[0])},
			"yeni_parola":        {"kurtarilmis-parola-2026"},
			"yeni_parola_tekrar": {"kurtarilmis-parola-2026"},
		})
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("recovery answered %d", resp.StatusCode)
		}
		outcome(t, here, there)
	})
}

// TestAHalfFinishedSignInDoesNotOutliveThePassword: a browser that got as
// far as the code form proved a password that is no longer the password.
func TestAHalfFinishedSignInDoesNotOutliveThePassword(t *testing.T) {
	srv, store := setupTestServer(t)
	user := makeUser(t, store, "oturum-yarim", false)
	secret := enrolTOTP(t, srv, user)
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	ctx := context.Background()

	half := newClient(t, server.URL)
	resp := signIn(t, half, server.URL, user.Email, testAccountPassword)
	resp.Body.Close()
	if got := resp.Header.Get("Location"); got != SecondFactorPath {
		t.Fatalf("sign-in went to %q, want the code form", got)
	}
	_, form := get(t, half, server.URL+SecondFactorPath)

	hash, err := panel.HashPassword("degisen-parola-burada")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPasswordHash(ctx, user.ID, hash); err != nil {
		t.Fatal(err)
	}

	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	resp, err = half.PostForm(server.URL+SecondFactorPath, url.Values{
		"csrf_token": {csrfFrom(t, form)}, "kod": {code},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !wantsSignIn(t, half, server.URL) {
		t.Error("the right code finished a sign-in that began with the old password")
	}
}

// TestSigningInWithAnOldHashKeepsTheSession: the sign-in that brings an
// account's hash up to date changes the stored hash itself, a moment before
// it opens the session.
func TestSigningInWithAnOldHashKeepsTheSession(t *testing.T) {
	srv, store := setupTestServer(t)
	user := makeUser(t, store, "oturum-eski-ozet", false)
	ctx := context.Background()
	// The account's own password at half of today's memory cost.
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte(testAccountPassword), salt, 2, 9728, 1, 32)
	weak := fmt.Sprintf("$argon2id$v=19$m=9728,t=2,p=1$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
	if err := store.SetPasswordHash(ctx, user.ID, weak); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()

	c := signedIn(t, server.URL, user.Email)
	fresh, err := store.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.PasswordHash == weak {
		t.Fatal("the hash was not brought up to date, so this proves nothing")
	}
	if wantsSignIn(t, c, server.URL) {
		t.Error("the sign-in that refreshed the hash was signed out by it")
	}
}

// TestARehashDoesNotUndoAPasswordChange: the refresh above runs on a
// password verified a moment earlier, and the account may have moved on.
func TestARehashDoesNotUndoAPasswordChange(t *testing.T) {
	_, store := setupTestServer(t)
	user := makeUser(t, store, "oturum-yaris", false)
	ctx := context.Background()

	changed, err := panel.HashPassword("bu-arada-degisen-parola")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPasswordHash(ctx, user.ID, changed); err != nil {
		t.Fatal(err)
	}
	refreshed, err := panel.HashPassword(testAccountPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RehashPassword(ctx, user.ID, user.PasswordHash, refreshed); err == nil {
		t.Error("refreshing a hash that is no longer the account's was reported as done")
	}
	got, err := store.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PasswordHash != changed {
		t.Error("the old password came back over the new one")
	}
}
