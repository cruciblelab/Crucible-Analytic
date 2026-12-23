//go:build integration

package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/browsertest"
	"github.com/cruciblelab/crucible-analytic/internal/panel"
)

// The pages that told their reader something untrue, or asked for
// something the reader could not know (PLAN §X5).

// The blocks of a site's page were a text box that wanted ids shown
// nowhere: names typed as the help listed them were saved, reported as
// saved, and dropped by the dashboard.
func TestTheBlocksOfASitesPageAreChosenFromBoxes(t *testing.T) {
	server, client, store := settingsServerAs(t, panel.RoleOwner)
	ctx := context.Background()
	clearSiteSettings(t, store, settingsSite)
	key := panel.KeyVisibleBreakdowns
	stored := func() []string {
		t.Helper()
		v, err := store.GetSetting(ctx, key, settingsSite)
		if err != nil {
			t.Fatal(err)
		}
		return toStringList(v)
	}
	save := func(ids ...string) string {
		t.Helper()
		status, body := postSetting(t, client, server.URL, url.Values{
			"anahtar": {string(key)}, "islem": {"kaydet"}, "deger": ids})
		if status != http.StatusOK {
			t.Fatalf("saving %v answered %d: %s", ids, status, noticeOf(body))
		}
		return body
	}
	first := string(defaultBreakdowns[0])
	box := func(id string, ticked bool) string {
		out := `<input type="checkbox" name="deger" value="` + id + `"`
		if ticked {
			out += " checked"
		}
		return out + ">"
	}

	_, body := get(t, client, server.URL+settingsURL())
	for _, kind := range defaultBreakdowns {
		if !strings.Contains(body, box(string(kind), true)) {
			t.Errorf("an unset site does not show %q ticked", kind)
		}
	}
	body = save(first, "sayfalar")
	if got := stored(); !slices.Equal(got, []string{first}) {
		t.Errorf("stored %v, want only the block that exists", got)
	}
	if !strings.Contains(body, box(first, true)) || !strings.Contains(body, box(string(defaultBreakdowns[1]), false)) {
		t.Error("the page does not draw what was saved")
	}
	// Nothing ticked is a choice, and not the same as never having chosen.
	body = save()
	if got := stored(); !slices.Equal(got, []string{ViewNone}) || strings.Contains(body, box(first, true)) {
		t.Errorf("unticking everything stored %v", got)
	}
}

// How long the door stays open was an RFC3339 text box whose error said
// only that the value was not accepted.
func TestAnEndTimeIsChosenAsADuration(t *testing.T) {
	server, client, store := settingsServerAs(t, panel.RoleOwner)
	restoreGlobal(t, store, panel.KeyDevAccessOpenUntil)
	form := func(value string) url.Values {
		return url.Values{"anahtar": {string(panel.KeyDevAccessOpenUntil)}, "islem": {"kaydet"}, "deger": {value}}
	}
	before := time.Now()
	if status, body := postSetting(t, client, server.URL, form("360")); status != http.StatusOK {
		t.Fatalf("six hours answered %d: %s", status, noticeOf(body))
	}
	value, err := store.GetSetting(context.Background(), panel.KeyDevAccessOpenUntil, "")
	if err != nil {
		t.Fatal(err)
	}
	end, on := panel.UntilOf(value, before)
	if !on || end.Before(before.Add(6*time.Hour-time.Minute)) || end.After(time.Now().Add(6*time.Hour+time.Minute)) {
		t.Errorf("six hours stored %v", value)
	}
	for _, never := range []string{"90", "2030-01-01T00:00:00Z"} {
		if status, _ := postSetting(t, client, server.URL, form(never)); status == http.StatusOK {
			t.Errorf("%q, which the page never offered, was accepted", never)
		}
	}
}

// The English panel's Settings page was in Turkish.
func TestSettingsSpeakTheReadersLanguage(t *testing.T) {
	srv, store := setupSoleTenantServer(t)
	srv.Language = "en"
	viewer := makeUser(t, store, "x5-dil", false)
	if err := store.AddMember(context.Background(), settingsSite, viewer.ID, panel.RoleViewer, panel.Grant{}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	_, body := get(t, signedIn(t, server.URL, viewer.Email), server.URL+settingsURL())
	if !strings.Contains(body, "Pause recording") {
		t.Fatal("the page does not name the pause in English")
	}
	turkish := []string{panel.LockNoticeViewer, panel.LockNoticeLegal, panel.LockNoticeShared, panel.LockNoticeConfigFile}
	for _, def := range panel.AllDefinitions() {
		turkish = append(turkish, def.Label, def.Help, def.GateReason)
	}
	for _, text := range turkish {
		if text != "" && strings.Contains(body, shown(text)) {
			t.Errorf("the English page says %.70q", text)
		}
	}
}

// The tag was on one step of a wizard an invited owner never saw, and the
// empty dashboard said to add it without saying where it was.
func TestTheSnippetCanBeFoundAfterTheWizard(t *testing.T) {
	srv, store := setupSoleTenantServer(t)
	withRealAPI(t, srv)
	srv.BeaconURL = "https://olcum.example"
	const site = "x5-kodsuz"
	owner := makeUser(t, store, "x5-davetli", false)
	if err := store.AddMember(context.Background(), site, owner.ID, panel.RoleOwner, panel.Grant{}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	client := signedIn(t, server.URL, owner.Email)
	_, dash := get(t, client, server.URL+sitePath(site))
	if !strings.Contains(dash, `href="`+settingsPath(site)+`#olcum-kodu"`) {
		t.Error("a site that has never been measured does not link to its snippet")
	}
	_, settings := get(t, client, server.URL+settingsPath(site))
	if !strings.Contains(settings, `id="olcum-kodu"`) || !strings.Contains(settings, shown(beaconSnippet(srv.BeaconURL, site))) {
		t.Error("Settings does not carry the site's snippet")
	}
}

// The Health page cleared the addresses so as not to fetch them, and the
// check then warned that nobody had written any.
func TestHealthDoesNotSayTheAddressesAreMissing(t *testing.T) {
	srv, _ := setupTestServer(t)
	srv.PreflightConfig.ServiceURLs = map[string]string{"beacon": "http://127.0.0.1:1/healthz"}
	if srv.Preflight == nil {
		t.Fatal("the test server has no checker")
	}
	for _, r := range srv.runHealthChecks(context.Background()) {
		if strings.HasPrefix(r.ID, "service.") {
			t.Errorf("the Health page asked or answered %q: %s", r.ID, r.Detail)
		}
	}
}

// A site on the beacon's list with no member yet was not on the
// operator's home page, which said there was nothing.
func TestTheOperatorSeesASiteNobodyIsAMemberOf(t *testing.T) {
	srv, store := setupSoleTenantServer(t)
	restoreGlobal(t, store, panel.KeyBeaconSites)
	const site = "x5-uyesiz"
	if err := store.SetSetting(context.Background(), panel.KeyBeaconSites, "", []string{site}, nil); err != nil {
		t.Fatal(err)
	}
	operator := makeUser(t, store, "x5-isletmeci", true)
	other := makeUser(t, store, "x5-baska", false)
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	if _, body := get(t, signedIn(t, server.URL, operator.Email), server.URL+"/"); !strings.Contains(body, site) {
		t.Error("the operator is not shown a configured site")
	}
	if _, body := get(t, signedIn(t, server.URL, other.Email), server.URL+"/"); strings.Contains(body, site) {
		t.Error("somebody who is a member of nothing is shown a configured site")
	}
}

// At 390 pixels a table pushed the whole page sideways, and the button at
// the end of the row off the screen.
func TestNoPageScrollsSidewaysOnAPhone(t *testing.T) {
	if os.Getenv("CA_BROWSER_TEST") == "" {
		t.Skip("set CA_BROWSER_TEST=1 to run this; it needs node, playwright and a chromium build")
	}
	srv, store := setupTestServer(t)
	withRealAPI(t, srv)
	ctx := context.Background()
	operator := makeUser(t, store, "x5-telefon-isletmeci-uzun-bir-adres", true)
	member := makeUser(t, store, "x5-telefon-uzun-adresli-bir-uye", false)
	for id, role := range map[int64]panel.Role{operator.ID: panel.RoleOwner, member.ID: panel.RoleViewer} {
		if err := store.AddMember(ctx, settingsSite, id, role, panel.Grant{}); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(srv.Handler())
	defer server.Close()

	const script = `
import playwright from '/opt/node22/lib/node_modules/playwright/index.js';
const [base, login, email, password, shotDir, ...paths] = process.argv.slice(2);
const browser = await playwright.chromium.launch({ executablePath: '/opt/pw-browsers/chromium' });
const page = await (await browser.newContext({ viewport: { width: 390, height: 844 } })).newPage();
await page.goto(base + login);
await page.fill('#eposta', email);
await page.fill('#parola', password);
await Promise.all([page.waitForNavigation(), page.click('form button[type=submit]')]);
const out = [];
for (const path of paths) {
  const response = await page.goto(base + path);
  await page.evaluate(() => document.querySelectorAll('details').forEach((d) => { d.open = true; }));
  out.push({ path, status: response.status(), ...(await page.evaluate(() => {
    const width = document.documentElement.scrollWidth;
    const wide = [...document.querySelectorAll('main *')].filter((e) =>
      e.getBoundingClientRect().right > innerWidth + 1 && !e.closest('.tablo-kaydir'));
    return { width, wide: wide.slice(0, 3).map((e) => e.outerHTML.slice(0, 160)) };
  })) });
  if (shotDir) await page.screenshot({ path: shotDir + '/telefon' + path.replaceAll('/', '-') + '.png', fullPage: true });
}
console.log(JSON.stringify(out));
await browser.close();
`
	ready, err := browsertest.Prepare(script)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "telefon.mjs")
	if err := os.WriteFile(file, []byte(ready), 0o600); err != nil {
		t.Fatal(err)
	}
	paths := []string{"/", sitePath(settingsSite), memberPath(settingsSite), settingsPath(settingsSite),
		HealthPath, DevAccessRequestsPath, AccountPath}
	for _, step := range wizardSteps {
		paths = append(paths, SetupPathPrefix+step.ID)
	}
	cmd := exec.Command("node", append([]string{file, server.URL, LoginPath, operator.Email, testAccountPassword,
		os.Getenv("CA_SHOT_DIR")}, paths...)...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("browser run failed: %v\n%s", err, out)
	}
	var pages []struct {
		Path   string   `json:"path"`
		Status int      `json:"status"`
		Width  int      `json:"width"`
		Wide   []string `json:"wide"`
	}
	if err := json.Unmarshal(out, &pages); err != nil {
		t.Fatal(err)
	}
	if len(pages) != len(paths) {
		t.Fatalf("measured %d pages of %d", len(pages), len(paths))
	}
	for _, p := range pages {
		if p.Status != http.StatusOK {
			t.Errorf("%s answered %d; its layout was not measured", p.Path, p.Status)
		}
		if p.Width > 390 {
			t.Errorf("%s is %d pixels wide on a 390 pixel screen:\n  %s", p.Path, p.Width, strings.Join(p.Wide, "\n  "))
		}
	}
}
