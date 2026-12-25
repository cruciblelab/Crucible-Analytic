package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func testCatalogs(t *testing.T) *Catalogs {
	t.Helper()
	cats, err := LoadCatalogs()
	if err != nil {
		t.Fatalf("LoadCatalogs: %v", err)
	}
	return cats
}

func TestLoadCatalogs(t *testing.T) {
	cats := testCatalogs(t)
	if len(cats.Languages()) < 2 {
		t.Fatalf("only %d language pack(s) loaded; the machinery is untested with one", len(cats.Languages()))
	}
	if cats.Base().Code != BaseLanguageCode {
		t.Errorf("base language is %q", cats.Base().Code)
	}
	// The base must come first, because language.Matcher treats the
	// first tag as the default for anything it cannot serve.
	if cats.Languages()[0] != cats.Base() {
		t.Error("the base language is not first; an unservable Accept-Language would land somewhere else")
	}
	for _, lang := range cats.Languages() {
		if lang.Len() == 0 {
			t.Errorf("%s defines no messages", lang.Code)
		}
		if lang.Name == "" {
			t.Errorf("%s has no endonym", lang.Code)
		}
		if got := lang.T("uygulama.ad"); got != "Crucible Analytic" {
			t.Errorf("%s: uygulama.ad = %q", lang.Code, got)
		}
	}
}

// TestEveryPackIsComplete is where an untranslated string is supposed
// to hurt: in a build, not on a customer's server. The renderer only
// warns, so this is the check that actually stops it shipping.
func TestEveryPackIsComplete(t *testing.T) {
	cats := testCatalogs(t)
	for code, missing := range cats.Gaps() {
		if len(missing) > 0 {
			t.Errorf("messages/%s.toml is missing %d key(s):\n  %s",
				code, len(missing), strings.Join(missing, "\n  "))
		}
	}
	// And the reverse: a key only a translation defines is either a typo
	// or something that should have gone into the base pack first.
	base := cats.Base()
	for _, lang := range cats.Languages() {
		if lang == base {
			continue
		}
		for _, key := range lang.Keys() {
			// The base language's words for a setting are in the setting's
			// definition; internal/panel/web's TestEverySettingIsTranslated
			// holds these to the registry.
			if strings.HasPrefix(key, "ayar.") {
				continue
			}
			if !base.Has(key) {
				t.Errorf("messages/%s.toml defines %q, which the base pack does not", lang.Code, key)
			}
		}
	}
}

func TestMissingKeyIsVisibleRatherThanBlank(t *testing.T) {
	cat := testCatalogs(t).Base()
	got := cat.T("bir.yok.anahtar")
	if got == "" {
		t.Fatal("a missing key rendered as empty; that is invisible on the page")
	}
	if !strings.HasPrefix(got, markPrefix) || !strings.HasSuffix(got, markSuffix) {
		t.Fatalf("missing key rendered as %q, want it wrapped in the marker", got)
	}
	if !strings.Contains(got, "bir.yok.anahtar") {
		t.Fatalf("missing key marker %q does not name the key, so nobody can fix it", got)
	}
}

func TestFlattenRefusesWhatWouldRenderAsNothing(t *testing.T) {
	cases := []struct {
		name string
		tree map[string]any
		want string
	}{
		{
			name: "empty string",
			tree: map[string]any{"a": map[string]any{"b": "   "}},
			want: "empty",
		},
		{
			name: "not text",
			tree: map[string]any{"a": map[string]any{"b": int64(3)}},
			want: "text or a table of plural forms",
		},
		{
			name: "plural forms with no other",
			tree: map[string]any{"a": map[string]any{"one": "bir"}},
			want: `no "other"`,
		},
		{
			name: "plural forms mixed with a namespace",
			tree: map[string]any{"a": map[string]any{"one": "bir", "baslik": "x"}},
			want: "either plural forms or a namespace",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := map[string]entry{}
			err := flatten("test.toml", "", tc.tree, out)
			if err == nil {
				t.Fatalf("flatten accepted %v", tc.tree)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}

func TestTfFillsVerbs(t *testing.T) {
	cat := &Language{entries: map[string]entry{"x": {text: "%d dakika önce"}}}
	if got := cat.Tf("x", 5); got != "5 dakika önce" {
		t.Errorf("Tf = %q", got)
	}
	if got := cat.Tf("yok", 5); !strings.Contains(got, "yok") {
		t.Errorf("Tf on a missing key = %q", got)
	}
}

// TestTemplatesNameNoUnknownKey is the check that runs at startup,
// asserted here so a broken template fails in CI rather than at boot on
// a customer's machine.
func TestTemplatesNameNoUnknownKey(t *testing.T) {
	base := testCatalogs(t).Base()
	funcs := fixtureFuncs(base)
	_, trees, err := parsePages(funcs)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkTemplateKeys(trees, base, funcs); err != nil {
		t.Fatal(err)
	}
}

// TestNewRefusesATemplateKeyThatDoesNotExist proves the startup check
// actually stops the binary, rather than being a function nobody calls.
func TestNewRefusesATemplateKeyThatDoesNotExist(t *testing.T) {
	cats := testCatalogs(t)
	// The base pack missing one key the layout names.
	delete(cats.Base().entries, "gezinme.atla")
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(cats, assets, nil); err == nil {
		t.Fatal("New accepted a base pack missing a key the templates use")
	} else if !strings.Contains(err.Error(), "gezinme.atla") {
		t.Fatalf("error %q does not name the missing key", err)
	}
}

// TestNewStartsWithAnIncompleteTranslation is the other half of that
// rule, and the deliberate asymmetry. One missing key in a translation
// must not take down a deployment whose readers do not speak that
// language; the page falls back and the gap is reported.
func TestNewStartsWithAnIncompleteTranslation(t *testing.T) {
	cats := testCatalogs(t)
	var secondary *Language
	for _, lang := range cats.Languages() {
		if lang != cats.Base() {
			secondary = lang
			break
		}
	}
	if secondary == nil {
		t.Skip("only the base language is present")
	}
	delete(secondary.entries, "gezinme.atla")
	cats.gaps[secondary.Code] = missingKeys(cats.Base(), secondary)

	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	var logged strings.Builder
	if _, err := New(cats, assets, slog.New(slog.NewTextHandler(&logged, nil))); err != nil {
		t.Fatalf("New refused to start over one untranslated key: %v", err)
	}
	if !strings.Contains(logged.String(), "gezinme.atla") {
		t.Errorf("the missing key was not reported at startup: %s", logged.String())
	}
	// And the page still reads, in the base language.
	if got := secondary.T("gezinme.atla"); got != cats.Base().T("gezinme.atla") {
		t.Errorf("the fallback returned %q", got)
	}
}

// TestEveryErrorStatusHasItsOwnWording covers the keys that are built
// at runtime and are therefore invisible to the template walk.
func TestEveryErrorStatusHasItsOwnWording(t *testing.T) {
	cats := testCatalogs(t)
	for _, lang := range cats.Languages() {
		for _, status := range mappedErrorStatuses {
			titleKey, bodyKey := errorKeys(status)
			if !lang.Has(titleKey) || !lang.Has(bodyKey) {
				t.Errorf("%s: status %d maps to %s/%s which the pack does not define", lang.Code, status, titleKey, bodyKey)
			}
		}
	}
	// An unmapped status must fall back rather than produce a marker in
	// front of the reader.
	titleKey, bodyKey := errorKeys(http.StatusTeapot)
	if titleKey != "hata.500.baslik" || bodyKey != "hata.500.govde" {
		t.Errorf("unmapped status fell back to %s/%s", titleKey, bodyKey)
	}
}

// mappedErrorStatuses mirrors the switch in errorKeys. Kept as a
// separate list on purpose: if somebody adds a case there and not here
// the test below notices the catalog entry nothing references, and if
// they add it here and not there this test fails on the missing
// wording. Either mistake surfaces.
var mappedErrorStatuses = []int{
	http.StatusBadRequest,
	http.StatusForbidden,
	http.StatusNotFound,
	http.StatusMethodNotAllowed,
	http.StatusRequestEntityTooLarge,
	statusCSRFExpired,
	http.StatusInternalServerError,
	http.StatusBadGateway,
	http.StatusServiceUnavailable,
}

// TestNoDeadCatalogEntries runs the completeness check the other way.
//
// A catalog that only ever grows becomes a file nobody trusts: the
// reader cannot tell which sentences are on a page and which were left
// behind by a rewrite two phases ago. So a key that no template and no
// Go source names is an error, and the fix is to delete it - or to
// finish the page that was supposed to use it.
func TestNoDeadCatalogEntries(t *testing.T) {
	cat := testCatalogs(t).Base()
	_, trees, err := parsePages(fixtureFuncs(cat))
	if err != nil {
		t.Fatal(err)
	}

	used := map[string]bool{}
	for _, key := range templateKeys(trees) {
		used[key] = true
	}
	for _, status := range mappedErrorStatuses {
		titleKey, bodyKey := errorKeys(status)
		used[titleKey], used[bodyKey] = true, true
	}
	for _, key := range computedKeys() {
		used[key] = true
	}

	sources, err := goSources()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range cat.Keys() {
		if used[key] {
			continue
		}
		quoted := `"` + key + `"`
		for _, body := range sources {
			if strings.Contains(body, quoted) {
				used[key] = true
				break
			}
		}
	}

	var dead []string
	for _, key := range cat.Keys() {
		if !used[key] {
			dead = append(dead, key)
		}
	}
	if len(dead) > 0 {
		t.Fatalf("catalog keys nothing uses:\n  %s\n\nDelete them, or finish the page that was going to show them.",
			strings.Join(dead, "\n  "))
	}
}

// wizardStepIDs and checkStatuses mirror lists that live in other
// packages: the wizard's step order (internal/panel/web) and the
// preflight check statuses (internal/panel). They are duplicated here
// rather than imported because this package deliberately knows nothing
// about the domain - it renders, it does not decide.
//
// The duplication is the same deal as mappedErrorStatuses above: adding
// an entry in one place and not the other surfaces, from one side as a
// missing translation and from the other as a key nothing uses.
var (
	wizardStepIDs = []string{"baslangic", "veritabani", "siteler", "gorunum", "toplama", "saklama", "kontrol", "devir"}
	// welcomeStepIDs mirrors welcomeSteps in internal/panel/web. Same
	// deal as the list above: the titles are assembled at runtime from
	// the step id, so neither the template walk nor the source scan sees
	// the family.
	welcomeStepIDs = []string{"site", "saat", "olcum", "ekip"}
	checkStatuses  = []string{"pass", "fail", "warn", "skip"}
	// memberRoles mirrors panel.ValidRoles. The role labels are looked
	// up as "rol." + the stored role, from both a handler and a
	// template, so neither the source scan nor the template walk sees
	// the whole family.
	memberRoles = []string{"owner", "admin", "viewer"}
	// devAccessStates mirrors the devAccessState constants in
	// internal/panel/web. The label is looked up as "erisim.durum." +
	// the state, which no walk can see - and the state a row lands in is
	// decided from database columns, so a missing one shows up on
	// somebody's screen the first time a request is denied rather than
	// at build time.
	devAccessStates = []string{
		"bekliyor", "onaylandi", "reddedildi", "kullanildi", "doldu", "kurulum",
	}
	// dashboardCards, dashboardEmptiness and dashboardSources mirror the
	// card registry in internal/panel/web. Both a card's label and the
	// sentence that replaces its number are assembled at runtime from an
	// id, so neither the template walk nor the source scan sees the
	// family - and the ones a reader is least likely to meet are exactly
	// the ones nobody notices are missing. The web package has the other
	// direction, against the real constants.
	dashboardCards = []string{
		"ziyaretci", "goruntuleme", "oturum", "hemen_cikma", "insan", "bot",
	}
	dashboardEmptiness = []string{"kurulmamis", "bos", "ulasilamiyor", "reddedildi", "toplanmiyor"}
	dashboardSources   = []string{"beacon", "trafik"}

	// dashboardBreakdowns mirrors the breakdown registry, for the same
	// reason as the cards: a section's title, its two column headings
	// and the name given to its never-determined group are all assembled
	// from the kind at runtime. A missing bos_grup is the one nobody
	// would notice - it appears only on sites that have a row with no
	// referrer, which is most of them, on a line nobody reads twice.
	// The last three are the collector's, shown only in developer mode
	// (D3). Listed here all the same: a key is dead or alive regardless of
	// who is allowed to read it, and leaving them out would have this test
	// demand the deletion of words the panel needs.
	dashboardBreakdowns = []string{
		"sayfa", "kaynak", "kampanya", "cihaz", "ulke", "olay",
		"parmak-izi", "asn", "sunucu-ulke",
	}

	// Campaigns is absent here and that is the API's shape, not an
	// oversight: its endpoint excludes untagged traffic in SQL, so there
	// is no never-determined group to name. A word for a row that can
	// never render is how a catalog starts describing a page that does
	// not exist.
	// dashboardAddressLists mirrors the address-list registry, for the
	// same reason as the cards and breakdowns: the title and description
	// are assembled from the kind at runtime, so the template walk cannot
	// see them.
	dashboardAddressLists = []string{"sessiz", "js-bot"}

	dashboardNamedGroups = []string{
		"sayfa", "kaynak", "cihaz", "ulke", "olay",
		"parmak-izi", "asn", "sunucu-ulke",
	}

	// mailDiagnoses mirrors the Diagnosis constants in internal/mail.
	// Both the sentence and the advice under it are looked up as
	// "posta.tani." and "posta.oneri." plus the value, so neither walk
	// sees the family.
	//
	// This is the one where a missing key costs the most. A diagnosis is
	// only ever reached by somebody whose mail is already not working,
	// and the whole point of the page is that it names their situation -
	// so the failure mode is the panel going blank on precisely the
	// person it was built for. internal/panel/web holds the other
	// direction, against the real constants, which is what catches a
	// diagnosis added without a sentence.
	//
	// mail.DiagOK is deliberately absent: its value is the empty string
	// and it has no sentence, because "nothing to say" is what it means.
	mailDiagnoses = []string{
		"ulasilamiyor", "yanlis_port", "sertifika", "sifreleme_yok",
		"oauth_gerekiyor", "kimlik_reddedildi", "gonderen_reddedildi",
		"alici_reddedildi", "ileti_reddedildi", "zaman_asimi",
		"gecersiz_adres", "diger", "sertifika_adi", "parola_istenmiyor",
		"kimlik_gerekiyor", "reddedildi", "gecici", "baglanti_koptu", "giris_gecikti",
	}

	// mailEncryptions mirrors mail.Encryption. The option labels are
	// looked up from the value when a probe suggests the other port.
	mailEncryptions = []string{"starttls", "implicit"}

	// healthServiceRoles mirrors the four database roles, which is what
	// the heartbeat table is keyed by - the label is looked up as
	// "saglik.servis." + the role, so no walk sees the family.
	//
	// The role names rather than friendly ones on purpose: that is the
	// value the row-level policy checks and therefore the value in the
	// row. A mapping to prettier keys would be one more thing to drift.
	healthServiceRoles = []string{
		"collector", "beacon_writer", "analytics_reader", "panel_user",
	}
	// healthCounters mirrors the Counter constants in internal/heartbeat
	// and healthTables mirrors panel.HealthTables. Both are joined to a
	// prefix at runtime. internal/panel/web holds the other direction,
	// against the real constants.
	healthCounters = []string{
		"yazilan", "dusurulen", "reddedilen", "kabul", "hata", "suresi_dolan", "gunluk_kaybi",
		// What a recording pause held back (PLAN §4, #3).
		"duraklatilan",
		// What the collector's country and ASN rules turned away (B3f).
		"cografi_engel",
		// The collector's verdict checks that did not hold (W2).
		"karar_kurcalanmis", "karar_baska_adres", "karar_anahtarsiz",
		// The event rate's full address table (W2b).
		"hiz_izlenemeyen",
		// The beacon's refusals by reason, drawn under "reddedilen".
		"reddedilen_bilinmeyen_site", "reddedilen_bozuk", "reddedilen_gecersiz",
		"reddedilen_kapasite", "reddedilen_hiz", "reddedilen_diger",
	}
	healthTables = []string{
		"traffic_snapshots", "beacon_events", "ip_asn_ranges", "ip_country_ranges",
	}
	// storagePathKeys mirrors the keys web.Config.StoragePaths returns,
	// joined to "saglik.disk.yol." at runtime. The other direction is in
	// internal/panel/web, against the real function - so a directory
	// added to the config gets caught here for having no words and there
	// for not being measured.
	storagePathKeys = []string{"kayit", "veri"}
	// backupSets mirrors internal/backup.Sets and backupStates the four
	// State constants, both joined to a prefix at runtime. The other
	// direction is in internal/panel/web, against the real values.
	backupSets   = []string{"analitik", "panel", "sirlar"}
	backupStates = []string{"pending", "running", "succeeded", "failed"}
)

// computedKeys lists the keys assembled at runtime, which the template
// walk cannot see.
func computedKeys() []string {
	keys := []string{}
	for _, id := range wizardStepIDs {
		keys = append(keys, "kurulum.adim."+id+".baslik")
	}
	for _, status := range checkStatuses {
		keys = append(keys, "kontrol.durum."+status)
	}
	for _, role := range memberRoles {
		keys = append(keys, "rol."+role)
	}
	for _, id := range welcomeStepIDs {
		keys = append(keys, "hosgeldiniz.adim."+id+".baslik")
	}
	for _, state := range devAccessStates {
		keys = append(keys, "erisim.durum."+state)
	}
	for _, d := range mailDiagnoses {
		keys = append(keys, "posta.tani."+d, "posta.oneri."+d)
	}
	for _, e := range mailEncryptions {
		keys = append(keys, "posta.mod."+e)
	}
	for _, role := range healthServiceRoles {
		keys = append(keys, "saglik.servis."+role)
	}
	for _, c := range healthCounters {
		keys = append(keys, "saglik.sayac."+c)
	}
	for _, tbl := range healthTables {
		keys = append(keys, "saglik.tablo."+tbl)
	}
	for _, key := range storagePathKeys {
		keys = append(keys, "saglik.disk.yol."+key)
	}
	for _, set := range backupSets {
		keys = append(keys, "saglik.yedek.kume."+set)
	}
	for _, state := range backupStates {
		keys = append(keys, "saglik.yedek.durum."+state)
	}
	for _, id := range dashboardCards {
		keys = append(keys, "pano.kart."+id+".baslik", "pano.kart."+id+".aciklama")
	}
	for _, why := range dashboardEmptiness {
		for _, source := range dashboardSources {
			keys = append(keys, "pano.bos."+why+"."+source)
		}
	}
	for _, id := range dashboardBreakdowns {
		keys = append(keys,
			"pano.kirilim."+id+".baslik",
			"pano.kirilim."+id+".aciklama",
			"pano.kirilim."+id+".sutun",
			"pano.kirilim."+id+".sayi",
		)
	}
	for _, id := range dashboardAddressLists {
		keys = append(keys,
			"pano.adres."+id+".baslik",
			"pano.adres."+id+".aciklama",
		)
	}
	for _, id := range dashboardNamedGroups {
		keys = append(keys, "pano.kirilim."+id+".bos_grup")
	}
	// The beacon's device classes. internal/panel/web checks these against
	// the beacon's own constants.
	for _, class := range []string{"desktop", "mobile", "tablet"} {
		keys = append(keys, "pano.kirilim.cihaz.tur."+class)
	}
	return keys
}

// TestEveryComputedKeyExists covers the families the template walk
// cannot check, in every language. A wizard step whose title is missing
// renders the marker as its <h1>, which is the most visible possible
// place to discover it.
func TestEveryComputedKeyExists(t *testing.T) {
	cats := testCatalogs(t)
	for _, lang := range cats.Languages() {
		for _, key := range computedKeys() {
			if !lang.Has(key) {
				t.Errorf("%s does not define %q", lang.Code, key)
			}
		}
	}
}

// TestEveryKeyGoCodeNamesExists is the check TestTemplatesNameNoUnknownKey
// makes for the templates, made for the handlers.
//
// The welcome wizard's first page answered a save with "«kaydedildi»",
// the marker for a key no pack defines, on the first thing a customer does
// in this panel. The suite that reads pages for the marker could not see
// it: it opens pages, and this sentence exists only after a form on one of
// them is sent. A key written in the source does not need a page at all to
// be checked.
//
// Two shapes are read. The first argument of T, Tf and Tn, whatever it
// looks like; and any other literal that is spelled like a key and starts
// with a section the base pack has, because keys also travel through
// maps and small helpers before one of the three sees them.
func TestEveryKeyGoCodeNamesExists(t *testing.T) {
	base := testCatalogs(t).Base()
	sections := map[string]bool{}
	for _, key := range base.Keys() {
		section, _, dotted := strings.Cut(key, ".")
		if dotted {
			sections[section] = true
		}
	}
	spelledLikeAKey := regexp.MustCompile(`^[a-z][a-z_]*(\.[a-z0-9_]+)+$`)

	sources, err := goSources()
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for path, body := range sources {
		if strings.HasSuffix(path, "_test.go") || !strings.Contains(path, "/internal/panel/") {
			continue
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, body, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		check := func(lit *ast.BasicLit, always bool) {
			if lit == nil || lit.Kind != token.STRING {
				return
			}
			key, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			section, _, _ := strings.Cut(key, ".")
			if !always && (!spelledLikeAKey.MatchString(key) || !sections[section]) {
				return
			}
			named++
			if !base.Has(key) {
				t.Errorf("%s: %q is not in messages/%s.toml, so a person would read %q",
					files.Position(lit.Pos()), key, BaseLanguageCode, base.T(key))
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				method, ok := n.Fun.(*ast.SelectorExpr)
				if ok && len(n.Args) > 0 && (method.Sel.Name == "T" || method.Sel.Name == "Tf" || method.Sel.Name == "Tn") {
					lit, _ := n.Args[0].(*ast.BasicLit)
					check(lit, true)
				}
			case *ast.BasicLit:
				check(n, false)
			}
			return true
		})
	}
	// A walk that finds nothing passes everything.
	if named < 300 {
		t.Errorf("only %d keys were found in the handlers; the walk is not reading them", named)
	}
}

// goSources reads every .go file in the module, so a key referenced
// from a handler counts as used.
func goSources() (map[string]string, error) {
	root, err := moduleRoot()
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if filepath.Ext(p) != ".go" {
			return nil
		}
		body, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[p] = string(body)
		return nil
	})
	return out, err
}

func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fs.ErrNotExist
		}
		dir = parent
	}
}

// fixtureFuncs is the same func map the renderer builds, for tests that
// need to parse without constructing one.
func fixtureFuncs(cat *Language) map[string]any {
	assets, err := LoadAssets()
	if err != nil {
		panic(err)
	}
	return map[string]any{
		"t":     cat.T,
		"tf":    cat.Tf,
		"asset": assets.URL,
	}
}

// TestTheHealthPageNeverTellsYouToRefreshIt.
//
// # The defect this comes from
//
// The health page's two long operations - the schema upgrade and the IP
// dataset refresh - used to be watched by reloading the page. T1 and T2
// made both sections poll themselves, and the upgrade's own message was
// left behind saying:
//
//	"...bu sayfayı yenileyerek sonucu görebilirsiniz."
//	"...refresh this page to see the result."
//
// So the one page that had just learned to refresh itself was still
// telling the reader to do it by hand, in the sentence they see at the
// exact moment it starts doing it. The same message also said "within a
// few minutes" for a job the timer unit runs every thirty seconds.
//
// # Why the rule is the whole page and not those two keys
//
// Naming the two keys would be a list somebody has to remember to add
// to. The rule that actually holds is broader and worth stating:
//
//	nothing on the health page changes without the page noticing.
//
// Everything on it is either static for the life of a page view, or it
// is one of the two sections that poll. So a health message that asks
// for a manual reload is either false, like this one was, or it is
// describing a section that should have been made to poll instead.
//
// Reload messages elsewhere are untouched and correct: an expired CSRF
// token or a malformed form really is fixed by reloading, and nothing
// polls those pages.
func TestTheHealthPageNeverTellsYouToRefreshIt(t *testing.T) {
	// Both wordings, in both languages. Matched on the phrase rather
	// than the key, because the next one will be written by somebody
	// who has not read this test.
	phrases := []string{
		"yenileyerek", "sayfayı yenile", "sayfayi yenile",
		"refresh this page", "reload this page", "reload the page",
	}

	cats := testCatalogs(t)
	for _, lang := range cats.Languages() {
		for _, key := range lang.Keys() {
			if !strings.HasPrefix(key, "saglik.") {
				continue
			}
			text := strings.ToLower(lang.T(key))
			for _, p := range phrases {
				if strings.Contains(text, strings.ToLower(p)) {
					t.Errorf("messages/%s.toml: %s tells the reader to reload the health "+
						"page, which refreshes the parts that change by itself:\n  %s",
						lang.Code, key, lang.T(key))
					// One report per message. The phrases overlap, and a
					// single wrong sentence printed three times is how a
					// failure people skim gets skimmed.
					break
				}
			}
		}
	}
}
