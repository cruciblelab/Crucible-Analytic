//go:build integration

package web

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/cruciblelab/crucible-analytic/internal/panel"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// The sign-in budget holds however the guesses arrive (PLAN §X1).
//
// Every test here sends what an attacker would: many requests at once, or
// many from the page that never asked the budget at all.

// guessBudget is the account's budget, spelled out: a test that took it
// from the package would follow the constant wherever it went.
const guessBudget = 5

// atOnce posts one form per value at the same moment and counts the
// answers by status.
func atOnce(t *testing.T, c *http.Client, target string, forms []url.Values) map[int]int {
	t.Helper()
	c.Transport = &http.Transport{MaxIdleConnsPerHost: len(forms), MaxConnsPerHost: len(forms)}
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		got   = map[int]int{}
		start = make(chan struct{})
	)
	for _, form := range forms {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			r, err := c.PostForm(target, form)
			if err != nil {
				t.Errorf("posting: %v", err)
				return
			}
			_, _ = io.Copy(io.Discard, r.Body)
			r.Body.Close()
			mu.Lock()
			got[r.StatusCode]++
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()
	return got
}

// Codes sent at once. Before the guess was spent ahead of the check, 377
// of 400 were checked; with the right one among them the client was in.
func TestParallelSecondFactorGuessesShareOneBudget(t *testing.T) {
	srv, store := setupTestServer(t)
	user := makeUser(t, store, "paralel-kod", false)
	secret := enrolTOTP(t, srv, user)
	server := httptest.NewServer(srv.Handler())
	defer server.Close()

	c := newClient(t, server.URL)
	signIn(t, c, server.URL, user.Email, testAccountPassword).Body.Close()
	_, body := get(t, c, server.URL+SecondFactorPath)
	token := csrfFrom(t, body)

	code := wrongCode(t, secret)
	forms := make([]url.Values, 60)
	for i := range forms {
		forms[i] = url.Values{"csrf_token": {token}, "kod": {code}}
	}
	got := atOnce(t, c, server.URL+SecondFactorPath, forms)
	// 401 is "your code was checked and is wrong"; 429 is "nobody looked".
	if got[http.StatusUnauthorized] != guessBudget {
		t.Errorf("%d of %d codes sent at once were checked, want %d (answers %v)",
			got[http.StatusUnauthorized], len(forms), guessBudget, got)
	}
	if got[http.StatusTooManyRequests] != len(forms)-guessBudget {
		t.Errorf("answers %v: want every guess past the budget refused with 429", got)
	}

	// And the right code no longer opens it: the budget is spent.
	right, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	status, _ := postWithToken(t, c, server.URL+SecondFactorPath, token, url.Values{"kod": {right}})
	if status != http.StatusTooManyRequests {
		t.Errorf("the right code after the budget was spent answered %d, want 429", status)
	}
}

func TestParallelPasswordGuessesShareOneBudget(t *testing.T) {
	srv, store := setupTestServer(t)
	user := makeUser(t, store, "paralel-parola", false)
	server := httptest.NewServer(srv.Handler())
	defer server.Close()

	c := newClient(t, server.URL)
	_, body := get(t, c, server.URL+LoginPath)
	token := csrfFrom(t, body)
	forms := make([]url.Values, 40)
	for i := range forms {
		forms[i] = url.Values{"csrf_token": {token}, "eposta": {user.Email}, "parola": {fmt.Sprint("yanlis-", i)}}
	}
	got := atOnce(t, c, server.URL+LoginPath, forms)
	if got[http.StatusUnauthorized] != guessBudget {
		t.Errorf("%d of %d passwords sent at once were checked, want %d (answers %v)",
			got[http.StatusUnauthorized], len(forms), guessBudget, got)
	}
}

// Many accounts at once from one address: the address's budget is the one
// that has to hold, and the per-account lock does not serialise it.
func TestParallelSprayingSharesTheAddressBudget(t *testing.T) {
	const addressBudget = 30
	srv, store := setupTestServer(t)
	clearLoopbackThrottle(t, store)
	server := httptest.NewServer(srv.Handler())
	defer server.Close()

	c := newClient(t, server.URL)
	_, body := get(t, c, server.URL+LoginPath)
	token := csrfFrom(t, body)
	forms := make([]url.Values, addressBudget+20)
	for i := range forms {
		forms[i] = url.Values{"csrf_token": {token}, "parola": {"Yaygin-Parola-1"},
			"eposta": {fmt.Sprintf("serpme-%d%s", i, testEmailSuffix)}}
	}
	t.Cleanup(func() {
		_, _ = testdb.Admin(t).Exec(context.Background(),
			`DELETE FROM panel_login_attempts WHERE email LIKE 'serpme-%' || $1`, testEmailSuffix)
	})
	got := atOnce(t, c, server.URL+LoginPath, forms)
	if got[http.StatusUnauthorized] != addressBudget {
		t.Errorf("%d of %d guesses across accounts were checked, want %d (answers %v)",
			got[http.StatusUnauthorized], len(forms), addressBudget, got)
	}
}

// A guess that was right is not a failure: signing in to the password step
// of a two-factor account many times spends nothing.
func TestARightPasswordSpendsNoGuess(t *testing.T) {
	srv, store := setupTestServer(t)
	user := makeUser(t, store, "dogru-parola", false)
	enrolTOTP(t, srv, user)
	server := httptest.NewServer(srv.Handler())
	defer server.Close()

	for i := range guessBudget + 2 {
		c := newClient(t, server.URL)
		resp := signIn(t, c, server.URL, user.Email, testAccountPassword)
		resp.Body.Close()
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("right password, time %d: answered %d, want 303", i+1, resp.StatusCode)
		}
	}
	if n := failuresOf(t, user.Email); n != 0 {
		t.Errorf("%d failures recorded for right passwords", n)
	}
}

// The account page asks for the password again before it prints recovery
// codes, changes the password or turns the second factor off - and counts
// what is typed there against the same budget. It counted nothing.
func TestTheAccountPageCountsPasswordGuesses(t *testing.T) {
	srv, store := setupTestServer(t)
	user := makeUser(t, store, "hesap-tahmin", false)
	enrolTOTP(t, srv, user)
	secretUser, err := store.UserByEmail(context.Background(), user.Email)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()

	forms := map[string]url.Values{
		"recovery codes":    {"islem": {"kurtarma"}},
		"password change":   {"islem": {"parola"}, "yeni_parola": {"Yepyeni-Parola-99"}, "yeni_parola_tekrar": {"Yepyeni-Parola-99"}},
		"second factor off": {"islem": {"2fa-kapat"}},
	}
	for name, form := range forms {
		t.Run(name, func(t *testing.T) {
			if err := store.ClearLoginFailures(context.Background(), user.Email); err != nil {
				t.Fatal(err)
			}
			c := newClient(t, server.URL)
			signIn(t, c, server.URL, user.Email, testAccountPassword).Body.Close()
			_, body := get(t, c, server.URL+SecondFactorPath)
			code, err := totp.GenerateCode(secretOf(t, srv, secretUser), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			// One code signs in once; the replay guard is not what this
			// is about.
			if _, err := testdb.Admin(t).Exec(context.Background(),
				`UPDATE panel_users SET totp_last_step = 0 WHERE id = $1`, user.ID); err != nil {
				t.Fatal(err)
			}
			if st, _ := postWithToken(t, c, server.URL+SecondFactorPath, csrfFrom(t, body), url.Values{"kod": {code}}); st != http.StatusSeeOther {
				t.Fatalf("signing in answered %d", st)
			}

			token := sessionToken(t, c, server.URL)
			for range guessBudget {
				form.Set("mevcut_parola", "yanlis")
				postWithToken(t, c, server.URL+AccountPath, token, form)
			}
			form.Set("mevcut_parola", testAccountPassword)
			_, body = postWithToken(t, c, server.URL+AccountPath, token, form)
			want := srv.Renderer.Catalogs().Base().Tn("giris.hata.kisitlandi", 15, "15")
			if !strings.Contains(body, want) {
				t.Errorf("the right password after %d wrong ones was not refused with %q", guessBudget, want)
			}
		})
	}
	after, err := store.UserByEmail(context.Background(), user.Email)
	if err != nil {
		t.Fatal(err)
	}
	if after.PasswordHash != secretUser.PasswordHash || !after.HasTOTP() {
		t.Error("the account was changed by a request past the budget")
	}
}

// What anybody may write into the append-only record by posting a form is
// bounded: the label in length, and refusals to one per window for the
// account or the address they are about. Before: 200 posts with a 200 KB
// address added 41.7 MB.
func TestAnonymousSignInsBarelyGrowTheRecord(t *testing.T) {
	srv, store := setupTestServer(t)
	clearLoopbackThrottle(t, store)
	ctx := context.Background()
	admin := testdb.Admin(t)
	server := httptest.NewServer(srv.Handler())
	defer server.Close()

	long := "uzun-" + hex.EncodeToString([]byte(strings.Repeat("x", 50_000))) + testEmailSuffix
	var before int64
	if err := admin.QueryRow(ctx, `SELECT coalesce(max(id), 0) FROM panel_audit_log`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM panel_audit_log WHERE id > $1 AND actor_label LIKE 'uzun-%'`, before)
		_, _ = admin.Exec(context.Background(), `DELETE FROM panel_login_attempts WHERE email LIKE 'uzun-%'`)
	})

	c := newClient(t, server.URL)
	_, body := get(t, c, server.URL+LoginPath)
	token := csrfFrom(t, body)
	for range guessBudget + 15 {
		postWithToken(t, c, server.URL+LoginPath, token, url.Values{"eposta": {long}, "parola": {"x"}})
	}

	var rows, throttled, longest int
	if err := admin.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE action = $2), coalesce(max(length(actor_label)), 0)
		  FROM panel_audit_log WHERE id > $1 AND actor_label LIKE 'uzun-%'`,
		before, panel.ActionLoginThrottled).Scan(&rows, &throttled, &longest); err != nil {
		t.Fatal(err)
	}
	if throttled != 1 {
		t.Errorf("%d refusals recorded for one account in one window, want 1", throttled)
	}
	if rows != guessBudget+1 {
		t.Errorf("%d entries for %d posts, want %d guesses and one refusal", rows, guessBudget+15, guessBudget)
	}
	if longest > 1024 {
		t.Errorf("the longest label is %d bytes", longest)
	}
}
