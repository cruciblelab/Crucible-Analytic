//go:build integration

package panel

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/argon2id"
	"github.com/cruciblelab/crucible-analytic/internal/devgate"
	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
	"github.com/cruciblelab/crucible-analytic/internal/restartreq"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// settingsStore opens a store and clears panel_settings afterwards.
// Settings are global by nature, so unlike the user tests there is no
// namespace to scope cleanup to - the table is emptied instead, which is
// safe because nothing else in the suite writes to it.
func settingsStore(t *testing.T) *Store {
	t.Helper()
	store, _ := settingsStoreAndBeats(t)
	return store
}

// settingsStoreAndBeats is settingsStore plus the handle to what the
// services reported.
//
// # Why the store now needs one at all
//
// Several tests in this file switch privacy.ip_storage to full, which
// has a precondition: every service that writes an address must hold a
// key it could tokenise with. That used to be a boolean on the Store,
// set here with one line - and the defect 5b fixed was that the same
// line was the *only* thing that ever set it, so the precondition was
// unreachable in production while passing in tests.
//
// It is now read from the services' own heartbeat rows, so this fixture
// has to write rows. Which is the point: a fixture that has to set up a
// deployment state is a fixture whose assertion cannot be satisfied by a
// field nobody fills.
//
// The rows go into a copy of service_heartbeat in this suite's own
// schema - see newHeartbeatFixture for why the shared table will not do.
func settingsStoreAndBeats(t *testing.T) (*Store, *heartbeatFixture) {
	t.Helper()
	// Before the store, so its schema is dropped after the store's pool
	// is closed rather than under it.
	beats := newHeartbeatFixture(t)
	// A deployment where the one service that has started holds a usable
	// key, which is what switching to full mode requires. The tests that
	// care about the refusal say otherwise explicitly.
	beats.says(testdb.Collector, heartbeat.TokenKeyPresent)

	store := newTestStoreAt(t, "settings", beats.dsn)
	beats.reaches(t, store.Pool())
	t.Cleanup(func() {
		fresh, err := NewStore(context.Background(), testDatabaseURL)
		if err != nil {
			t.Logf("cleanup: reopening store: %v", err)
			return
		}
		defer fresh.Close()
		// Everything except the "test." namespace, which internal/settings'
		// live suite owns, and the restart requests, which are not settings
		// and which internal/panel/web's restart suite writes under
		// testdb.RestartRequestLock. Both suites share this table and `go
		// test ./...` runs them in parallel, so a bare DELETE here would
		// clear rows they are in the middle of reading.
		if _, err := fresh.Pool().Exec(context.Background(),
			`DELETE FROM panel_settings WHERE key NOT LIKE 'test.%' AND key NOT LIKE $1`,
			restartreq.KeyPrefix+"%"); err != nil {
			t.Logf("cleanup: clearing panel_settings: %v", err)
		}
	})
	return store, beats
}

func TestSettings_DefaultsApplyBeforeAnythingIsStored(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()

	// A deployment that has never touched settings still gets working
	// numbers, rather than zeroes that would mean "delete everything".
	days, err := store.GetIntSetting(ctx, KeyLogRetentionDays, "")
	if err != nil {
		t.Fatalf("GetIntSetting: %v", err)
	}
	if days != 14 {
		t.Errorf("logs.retention_days = %d, want the default 14", days)
	}
	important, err := store.GetIntSetting(ctx, KeyLogImportantRetentionDays, "")
	if err != nil {
		t.Fatalf("GetIntSetting: %v", err)
	}
	if important != 365 {
		t.Errorf("logs.important_retention_days = %d, want the default 365", important)
	}
}

func TestSettings_StoreAndReadBack(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()

	if err := setGuarded(t, store, KeyLogRetentionDays, "", 30); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	got, err := store.GetIntSetting(ctx, KeyLogRetentionDays, "")
	if err != nil {
		t.Fatalf("GetIntSetting: %v", err)
	}
	if got != 30 {
		t.Errorf("read back %d, want 30", got)
	}

	// Resetting brings the default back rather than storing a zero.
	if err := resetGuarded(t, store, KeyLogRetentionDays, ""); err != nil {
		t.Fatalf("ResetSetting: %v", err)
	}
	if got, _ := store.GetIntSetting(ctx, KeyLogRetentionDays, ""); got != 14 {
		t.Errorf("after reset = %d, want the default 14", got)
	}
}

// The bounds are enforced when writing, not when reading: a stored value
// no reader will accept is a trap for whoever restarts the service next.
func TestSettings_RefusesValuesOutsideTheirBounds(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()

	for _, bad := range []any{0, -1, 4000, "thirty", 1.5} {
		if err := setGuarded(t, store, KeyLogRetentionDays, "", bad); err == nil {
			t.Errorf("SetSetting accepted %v (%T) for a 1..3650 setting", bad, bad)
		}
	}
	// And nothing was written.
	if got, _ := store.GetIntSetting(ctx, KeyLogRetentionDays, ""); got != 14 {
		t.Errorf("a refused write still changed the value to %d", got)
	}
}

func TestSettings_RefusesAnUnknownKey(t *testing.T) {
	store := settingsStore(t)
	if err := store.SetSetting(context.Background(), Key("logs.made_up"), "", 5, nil); err == nil {
		t.Error("SetSetting accepted a key nobody defined")
	}
}

func TestSettings_RefusesAnEnumValueOutsideItsSet(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()

	if err := store.SetSetting(ctx, KeyLogLevel, "", "verbose", nil); err == nil {
		t.Error("SetSetting accepted a level outside the enum")
	}
	if err := store.SetSetting(ctx, KeyLogLevel, "", "debug", nil); err != nil {
		t.Errorf("SetSetting refused a valid level: %v", err)
	}
}

// Scope mismatches are refused rather than quietly stored under the
// wrong one, where the value would read back as "unset" forever.
func TestSettings_RefusesAScopeMismatch(t *testing.T) {
	store := settingsStore(t)

	if err := setGuarded(t, store, KeyLogRetentionDays, "somesite", 30); err == nil {
		t.Error("a global setting accepted a site")
	}
	if err := setGuarded(t, store, KeySiteName, "", "Bir Site"); err == nil {
		t.Error("a per-site setting accepted no site")
	}
}

// "Give one site its own value, leave the rest on the default" has to
// work without writing a row per site.
//
// Written against analytics.retention_days until that key moved to the
// config files, and now against the site name - which is the last
// site-scoped key with a scalar value, so this is also the only
// remaining test of the fall-through itself.
func TestSettings_SiteValueOverridesTheGlobalOne(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()

	if err := setGuarded(t, store, KeySiteName, "site-a", "Bir Site"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}

	if got, _ := store.GetSetting(ctx, KeySiteName, "site-a"); got != "Bir Site" {
		t.Errorf("site-a = %v, want its own %q", got, "Bir Site")
	}
	// A site with no row of its own falls through to the default rather
	// than reading the other site's.
	if got, _ := store.GetSetting(ctx, KeySiteName, "site-b"); got != "" {
		t.Errorf("site-b = %v, want the default empty name", got)
	}
}

// A row written by an older build, or edited by hand, must not hand a
// service a value outside the bounds it was written against.
func TestSettings_OutOfBoundsStoredValueFallsBackToTheDefault(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()

	// Bypass validation the way a hand edit would.
	_, err := store.Pool().Exec(ctx, `
		INSERT INTO panel_settings (scope, site_id, key, value)
		VALUES ('global', '', $1, '99999'::jsonb)`, string(KeyLogRetentionDays))
	if err != nil {
		t.Fatalf("hand-inserting: %v", err)
	}

	got, err := store.GetIntSetting(ctx, KeyLogRetentionDays, "")
	if err != nil {
		t.Fatalf("GetIntSetting: %v", err)
	}
	if got != 14 {
		t.Errorf("an out-of-bounds stored value was returned as %d; want the default 14", got)
	}
}

func TestSettings_ListReportsWhatWasStored(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()

	if err := setGuarded(t, store, KeyLogRetentionDays, "", 21); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	list, err := store.ListSettings(ctx, "")
	if err != nil {
		t.Fatalf("ListSettings: %v", err)
	}
	found := false
	for _, s := range list {
		if s.Key == KeyLogRetentionDays {
			found = true
			if s.UpdatedAt.IsZero() {
				t.Error("the stored setting carries no timestamp")
			}
		}
	}
	if !found {
		t.Errorf("ListSettings did not return the stored setting: %+v", list)
	}
}

// The two lists of setting keys - the panel's registry and the names
// internal/settings reads - must agree. A key the panel defines that no
// service reads is a setting that does nothing; a key a service reads
// that the panel does not define is a setting nobody can change.
//
// Checked here rather than by importing internal/settings into the
// panel: the dependency deliberately points one way, so a beacon never
// drags the panel's data layer into the one process the whole internet
// can reach.
func TestSettings_LiveKeysMatchWhatServicesRead(t *testing.T) {
	// Read out of the services' source rather than listed here. What was
	// here was a copy of internal/settings/live.go's declarations, and it
	// was short: three keys added in M1 were defined by the panel, marked
	// Live and read by the collector, and this test called all three
	// settings that nothing reads.
	readByServices := keysServicesRead(t)
	if len(readByServices) == 0 {
		t.Fatal("no service reads any setting, which cannot be true - the scan " +
			"found nothing and every check here would pass by comparing empty sets")
	}
	for _, key := range readByServices {
		def, ok := DefinitionFor(key)
		if !ok {
			t.Errorf("a service reads %q but the panel does not define it, so nobody can change it", key)
			continue
		}
		// No exemptions. There was one - `key != "logs.level"` - carrying
		// no reason, which meant the check skipped the single line it
		// would have caught. A test that excuses the case it exists for
		// is worse than no test: it reports a clean run.
		if !def.Live {
			t.Errorf("%q is read live by a service but is not marked Live, so the panel will "+
				"tell a customer it needs a restart when it does not", key)
		}
	}

	// And the reverse: everything marked Live must actually be read.
	read := map[Key]bool{}
	for _, key := range readByServices {
		read[key] = true
	}
	for _, def := range AllDefinitions() {
		if def.Live && !read[def.Key] {
			t.Errorf("%q is marked Live but no service reads it, so the panel promises an "+
				"immediate effect that never happens", def.Key)
		}
	}
}

// Every setting has a reader: a service, or the panel itself.
//
// The test above asks the first half - a Live setting is one a service
// reads - and never asked anything about the rest. A setting not marked
// Live was taken to be one the panel reads per request, and for eleven of
// them that is true. For three it was not: logs.retention_days,
// logs.important_retention_days and logs.archive_after_days were offered
// behind the developer password with a legal reason beside each one, and
// no process read any of them (W4a). The page said "Ayar kaydedildi" and
// the files stayed - measured on the real beacon binary.
//
// The panel's reads are derived from its source: a call to one of the
// accessors below with the key as an argument. A key the panel only
// writes - the setup wizard writes logs.retention_days - is not read by
// writing it.
func TestSettings_EverySettingHasAReader(t *testing.T) {
	read := keysThePanelReads(t)
	if len(read) == 0 {
		t.Fatal("the scan found no panel reads at all; every setting would look unread " +
			"and the check below would be about the scan")
	}
	for _, def := range AllDefinitions() {
		switch {
		case def.Live:
			// TestSettings_LiveKeysMatchWhatServicesRead.
		case def.ConfigFileOnly:
			// Shown, not stored: nothing reads it from the table by design.
		case !read[def.Key]:
			t.Errorf("%q is not marked Live and the panel never reads it, so nothing does: "+
				"a customer who changes it is told it was saved and nothing happens", def.Key)
		}
	}
}

// settingReaders are the panel's ways of reading a stored setting.
//
// A list, but a checked one: TestSettings_EverySettingReaderIsListed
// below derives the Store's accessors from their signatures and refuses
// one missing here.
var settingReaders = map[string]bool{
	"GetSetting": true, "GetIntSetting": true, "GetBoolSetting": true,
	"GetStringSetting": true, "storedList": true,
}

// keysThePanelReads is the set of keys passed to a settingReaders call in
// the panel's non-test source.
func keysThePanelReads(t *testing.T) map[Key]bool {
	t.Helper()
	root := moduleRoot(t)
	values := keyConstantValues(t, filepath.Join(root, "internal", "panel"))
	out := map[Key]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join(root, "internal", "panel"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if skipDirForScan(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !settingReaders[fn.Sel.Name] {
				return true
			}
			for _, arg := range call.Args {
				var name string
				switch a := arg.(type) {
				case *ast.Ident:
					name = a.Name
				case *ast.SelectorExpr:
					name = a.Sel.Name
				}
				if value, ok := values[name]; ok {
					out[Key(value)] = true
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("scanning the panel's source: %v", err)
	}
	return out
}

// TestSettings_EverySettingReaderIsListed holds settingReaders against
// the Store: every exported Store method whose name starts with Get and
// ends with Setting is a reader and must be listed, or a setting read
// only through it would be reported unread.
func TestSettings_EverySettingReaderIsListed(t *testing.T) {
	typ := reflect.TypeOf(&Store{})
	found := 0
	for i := 0; i < typ.NumMethod(); i++ {
		name := typ.Method(i).Name
		if strings.HasPrefix(name, "Get") && strings.HasSuffix(name, "Setting") {
			found++
			if !settingReaders[name] {
				t.Errorf("Store.%s reads a setting and settingReaders does not list it", name)
			}
		}
	}
	if found == 0 {
		t.Fatal("no Store method looks like a setting reader; the derivation is broken")
	}
}

// --- deriving what the services read ---

// settingsPkg is the package whose Key constants name settings. A
// service does not write key strings; it writes settings.KeyLogLevel.
const settingsPkg = "github.com/cruciblelab/crucible-analytic/internal/settings"

// keysServicesRead is the set of setting keys the running services read,
// taken from the source of the services themselves.
//
// Two steps, because the reference and the value live in different
// places: every settings.Key* mention in non-test code is collected, then
// those constant names are resolved to their strings by parsing
// internal/settings.
//
// # Why derived and not listed
//
// This project has now found the same defect six times, and it is always
// a hand-written list: the eight generated limit settings with no
// category, a heading regexp that could not match a lettered phase, CI's
// four-of-five database roles, the packaged binaries whose -version was
// checked, install.sh's four-of-five reported passwords - and this. A
// list is not dangerous when it is wrong. It is dangerous when it is
// short, because wrong goes red and short stays green.
//
// # Why non-test code only
//
// A key a test mentions is not a key a service reads. Counting one would
// make this check pass for precisely the setting that does nothing in
// production - a customer changes it, the page says saved, and no process
// anywhere looks at it. internal/beacon's live-settings suite names four
// keys, so this is not hypothetical.
//
// # Why this is stricter than what it replaced
//
// The old list mirrored the constants live.go declares. A constant that
// was declared and never wired to anything satisfied it. This asks the
// question the failure message actually claims to have asked: who reads
// it.
//
// # What it cannot see
//
// A service that wrote the key as a string literal instead of using the
// constant. That is deliberately not worked around: naming settings
// through internal/settings is what makes both halves of this check and
// TestEveryServiceKeyIsARealSetting possible, and a literal in a service
// is already outside every cross-check this project has. The failure is
// loud rather than silent - the key reads as unread and this test says
// so - which is the right way round.
func keysServicesRead(t *testing.T) []Key {
	t.Helper()
	root := moduleRoot(t)

	values := keyConstantValues(t, filepath.Join(root, "internal", "settings"))
	if len(values) == 0 {
		t.Fatal("internal/settings declares no Key constants, so there is nothing to " +
			"resolve the services' references against and every setting would look unread")
	}

	// Constant name -> the file that reads it, so a failure can name the
	// reader rather than making somebody grep for it.
	referenced := map[string]string{}
	fset := token.NewFileSet()

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if skipDirForScan(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return fmt.Errorf("parsing %s: %w", path, err)
		}
		local, ok := importedAs(file, settingsPkg)
		if !ok {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			rel = path
		}
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Name != local || !strings.HasPrefix(sel.Sel.Name, "Key") {
				return true
			}
			referenced[sel.Sel.Name] = rel
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("scanning the repository for settings.Key references: %v", err)
	}

	out := make([]Key, 0, len(referenced))
	for name, where := range referenced {
		value, ok := values[name]
		if !ok {
			// Reachable only if the constant moved somewhere this scan does
			// not read. Silently dropping it would hide the setting from
			// both halves of the test below, which is the failure being
			// guarded rather than a tidy way to skip one.
			t.Errorf("%s reads settings.%s and internal/settings does not declare it "+
				"with a string literal, so this check cannot tell which setting it is",
				where, name)
			continue
		}
		out = append(out, Key(value))
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// keyConstantValues maps the Key* constant names a package declares to
// their string values.
//
// The whole directory rather than live.go alone: a constant added in a
// new file beside it is still a constant, and a scan that reads one file
// would call it undeclared.
func keyConstantValues(t *testing.T, dir string) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", dir, err)
	}

	out := map[string]string{}
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				spec, ok := n.(*ast.ValueSpec)
				if !ok {
					return true
				}
				for i, name := range spec.Names {
					if !strings.HasPrefix(name.Name, "Key") || i >= len(spec.Values) {
						continue
					}
					lit, ok := spec.Values[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					value, err := strconv.Unquote(lit.Value)
					if err != nil {
						continue
					}
					out[name.Name] = value
				}
				return true
			})
		}
	}
	return out
}

// importedAs reports the name path is referred to by inside file, which
// is the alias when there is one and the package name otherwise.
//
// Needed because an aliased import would otherwise make every reference
// in that file invisible - the quiet half of this test's own failure
// mode, applied to itself.
func importedAs(file *ast.File, path string) (string, bool) {
	for _, spec := range file.Imports {
		value, err := strconv.Unquote(spec.Path.Value)
		if err != nil || value != path {
			continue
		}
		if spec.Name != nil {
			switch spec.Name.Name {
			case "_", ".":
				// Neither can carry a settings.Key* selector: a blank import
				// has no name, and a dot import would be written bare.
				return "", false
			}
			return spec.Name.Name, true
		}
		return path[strings.LastIndex(path, "/")+1:], true
	}
	return "", false
}

// skipDirForScan keeps the walk inside this repository's own Go source.
func skipDirForScan(name string) bool {
	switch name {
	case "vendor", "node_modules", "testdata":
		return true
	}
	// .git, .github and anything else hidden.
	return strings.HasPrefix(name, ".") && name != "." && name != ".."
}

// moduleRoot walks up to the directory holding go.mod.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above this package; cannot find the repository root")
		}
		dir = parent
	}
}

// --- the developer password gate (A7.5) ---

const testDevPassword = "test-gelistirici-sifresi"

// testGate builds a real gate with a real argon2id hash, so nothing here
// is testing a stand-in for the mechanism.
func testGate(t *testing.T, store *Store) *devgate.Gate {
	t.Helper()
	hash, err := argon2id.Hash(testDevPassword)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	gate, err := devgate.New(devgate.Config{PasswordHash: hash}, devgate.Options{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Audit:  store.GateAudit(),
	})
	if err != nil {
		t.Fatalf("devgate.New: %v", err)
	}
	return gate
}

// authorize passes the gate for one setting and returns the
// authorization, failing the test if the gate refused.
func authorize(t *testing.T, gate *devgate.Gate, key Key) devgate.Authorization {
	t.Helper()
	result := gate.Verify(context.Background(), devgate.Request{
		Actions:   []string{GateAction(key)},
		Password:  testDevPassword,
		Actor:     "test@example.com",
		ActorKind: string(PrincipalUser),
		Peer:      "203.0.113.9",
	})
	if !result.OK() {
		t.Fatalf("the gate refused a correct password: %s", result.Decision)
	}
	return result.For(GateAction(key))
}

// setGuarded writes a setting through the gate, for the tests that are
// about validation rather than about the gate.
func setGuarded(t *testing.T, store *Store, key Key, site string, value any) error {
	t.Helper()
	gate := testGate(t, store)
	return store.SetGuardedSetting(context.Background(), key, site, value, nil, authorize(t, gate, key))
}

func resetGuarded(t *testing.T, store *Store, key Key, site string) error {
	t.Helper()
	gate := testGate(t, store)
	return store.ResetGuardedSetting(context.Background(), key, site, authorize(t, gate, key))
}

// The enforcement point is the write path, not the handler. A call site
// added later cannot forget a check it is unable to compile without.
func TestGuardedSettings_CannotBeWrittenThroughTheOrdinaryPath(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()

	for _, key := range GuardedKeys() {
		def, _ := DefinitionFor(key)
		site := ""
		if def.Scope == ScopeSite {
			site = "site-a"
		}

		err := store.SetSetting(ctx, key, site, defaultValueFor(t, def), nil)
		if !errors.Is(err, ErrDeveloperPasswordRequired) {
			t.Errorf("%s was writable without the developer password (err = %v)", key, err)
		}
		if err := store.ResetSetting(ctx, key, site); !errors.Is(err, ErrDeveloperPasswordRequired) {
			// Resetting is a change of value like any other, and for
			// campaign.drop_params the default is the empty list - so
			// "reset" would mean "start storing utm_term again".
			t.Errorf("%s was resettable without the developer password (err = %v)", key, err)
		}
	}
}

func TestGuardedSettings_WriteWithAValidAuthorization(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()
	gate := testGate(t, store)

	auth := authorize(t, gate, KeyPrivacyIPStorage)
	if err := store.SetGuardedSetting(ctx, KeyPrivacyIPStorage, "", "full", nil, auth); err != nil {
		t.Fatalf("SetGuardedSetting: %v", err)
	}
	got, err := store.GetStringSetting(ctx, KeyPrivacyIPStorage, "")
	if err != nil {
		t.Fatalf("GetStringSetting: %v", err)
	}
	if got != "full" {
		t.Errorf("read back %q, want full", got)
	}
}

// The default is masked, and that is the answer the lawyer gave. A
// deployment that never touches this setting stores masked addresses.
func TestPrivacyIPStorage_DefaultsToMasked(t *testing.T) {
	store := settingsStore(t)

	got, err := store.GetStringSetting(context.Background(), KeyPrivacyIPStorage, "")
	if err != nil {
		t.Fatalf("GetStringSetting: %v", err)
	}
	if got != IPStorageMasked {
		t.Errorf("privacy.ip_storage = %q, want %q", got, IPStorageMasked)
	}
}

// An authorization earned for one setting must not be spendable on
// another, all the way through to the database.
func TestGuardedSettings_AnAuthorizationForOneSettingDoesNotWriteAnother(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()
	gate := testGate(t, store)

	auth := authorize(t, gate, KeyLogRetentionDays)
	err := store.SetGuardedSetting(ctx, KeyPrivacyIPStorage, "", "full", nil, auth)
	if !errors.Is(err, ErrDeveloperPasswordRequired) {
		t.Fatalf("an authorization for logs.retention_days wrote privacy.ip_storage (err = %v)", err)
	}
	if got, _ := store.GetStringSetting(ctx, KeyPrivacyIPStorage, ""); got != IPStorageMasked {
		t.Errorf("the refused write still changed the value to %q", got)
	}
}

func TestGuardedSettings_AWrongPasswordWritesNothing(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()
	gate := testGate(t, store)

	result := gate.Verify(ctx, devgate.Request{
		Actions:   []string{GateAction(KeyPrivacyIPStorage)},
		Password:  "yanlis-sifre-1234",
		Actor:     "test@example.com",
		ActorKind: string(PrincipalUser),
		Peer:      "203.0.113.9",
	})
	if result.OK() {
		t.Fatal("the gate accepted a wrong password")
	}

	err := store.SetGuardedSetting(ctx, KeyPrivacyIPStorage, "", "full", nil, result.For(GateAction(KeyPrivacyIPStorage)))
	if !errors.Is(err, ErrDeveloperPasswordRequired) {
		t.Fatalf("a refused verification still wrote (err = %v)", err)
	}
	if got, _ := store.GetStringSetting(ctx, KeyPrivacyIPStorage, ""); got != IPStorageMasked {
		t.Errorf("the value changed to %q despite a wrong password", got)
	}
}

// Every attempt reaches the append-only audit log, successful or not.
func TestGuardedSettings_EveryAttemptIsAudited(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()
	gate := testGate(t, store)

	// Counted by action against the database directly, not by the length
	// of a capped page. The page-length version passed until the audit
	// table grew past the limit, at which point both reads returned the
	// same 200 rows and the difference was always zero - a test that
	// stops testing once the system has been used a while is worse than
	// no test, because it keeps reporting success.
	countAttempts := func() (granted, refused int) {
		t.Helper()
		if err := store.Pool().QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE action = $1), count(*) FILTER (WHERE action = $2)
			FROM panel_audit_log WHERE actor_label = $3`,
			ActionDevPasswordGranted, ActionDevPasswordRefused, "denetim@example.com").
			Scan(&granted, &refused); err != nil {
			t.Fatalf("counting audit entries: %v", err)
		}
		return granted, refused
	}
	grantedBefore, refusedBefore := countAttempts()

	gate.Verify(ctx, devgate.Request{
		Actions: []string{GateAction(KeyPrivacyIPStorage)}, Password: "yanlis-sifre-1234",
		Actor: "denetim@example.com", ActorKind: string(PrincipalUser), Peer: "203.0.113.9",
	})
	gate.Verify(ctx, devgate.Request{
		Actions: []string{GateAction(KeyPrivacyIPStorage)}, Password: testDevPassword,
		Actor: "denetim@example.com", ActorKind: string(PrincipalUser), Peer: "203.0.113.9",
	})

	grantedAfter, refusedAfter := countAttempts()
	granted, refused := grantedAfter > grantedBefore, refusedAfter > refusedBefore
	if !granted {
		t.Error("the successful attempt was not audited")
	}
	if !refused {
		// The failures are the interesting rows: a run of them is
		// somebody working at it, which is invisible if only successes
		// are recorded.
		t.Error("the refused attempt was not audited")
	}
}

// ApplySetting records what the value was as well as what it became.
// "Who set the retention to 3650 days" is asked months later, when the
// only thing anybody remembers is that it used to be different.
func TestApplySetting_RecordsTheOldValueAndTheNew(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()
	gate := testGate(t, store)

	operator := Access{Principal: Principal{
		Kind: PrincipalUser, Label: "degistiren@example.com", Superadmin: true,
	}}
	if err := store.ApplySetting(ctx, operator, KeyPrivacyIPStorage, "", "full",
		authorize(t, gate, KeyPrivacyIPStorage), nil); err != nil {
		t.Fatalf("ApplySetting: %v", err)
	}

	entries, _, err := store.Audit(ctx, AuditFilter{Limit: 50})
	if err != nil {
		t.Fatalf("Audit: %v", err)
	}
	for _, e := range entries {
		if e.Action != ActionSettingChanged || e.Target != string(KeyPrivacyIPStorage) {
			continue
		}
		if e.Detail["from"] != IPStorageMasked {
			t.Errorf("the entry recorded from = %v, want %q", e.Detail["from"], IPStorageMasked)
		}
		if e.Detail["to"] != "full" {
			t.Errorf("the entry recorded to = %v, want full", e.Detail["to"])
		}
		if e.Detail["guarded"] != true {
			t.Error("the entry does not record that this setting was guarded")
		}
		return
	}
	t.Error("no setting.changed entry was recorded")
}

// With no developer password configured, guarded settings stay at their
// defaults - which are the privacy-preserving values, so nothing worth
// having is lost.
func TestGuardedSettings_WithNoPasswordConfiguredNothingCanBeChanged(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()

	gate, err := devgate.New(devgate.Config{}, devgate.Options{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Audit:  store.GateAudit(),
	})
	if err != nil {
		t.Fatalf("devgate.New: %v", err)
	}

	result := gate.Verify(ctx, devgate.Request{
		Actions: []string{GateAction(KeyPrivacyIPStorage)}, Password: "herhangi-bir-sifre",
		Actor: "test@example.com", ActorKind: string(PrincipalUser),
	})
	if result.OK() {
		t.Fatal("an unconfigured gate granted an authorization")
	}
	if err := store.SetGuardedSetting(ctx, KeyPrivacyIPStorage, "", "full", nil,
		result.For(GateAction(KeyPrivacyIPStorage))); !errors.Is(err, ErrDeveloperPasswordRequired) {
		t.Errorf("a guarded setting was writable with no password configured (err = %v)", err)
	}
	if got, _ := store.GetStringSetting(ctx, KeyPrivacyIPStorage, ""); got != IPStorageMasked {
		t.Errorf("the value is %q, want the default %q", got, IPStorageMasked)
	}
}

// Every guarded setting has to say why it is guarded. "This needs a
// password" invites somebody to go looking for the password; "this
// decides whether whole addresses are stored" tells them what they are
// about to do.
func TestGuardedSettings_EachOneExplainsItself(t *testing.T) {
	for _, key := range GuardedKeys() {
		def, _ := DefinitionFor(key)
		if def.GateReason == "" {
			t.Errorf("%s is guarded but gives no reason", key)
		}
	}
	if len(GuardedKeys()) == 0 {
		t.Fatal("nothing is guarded; the gate protects nothing")
	}

	operator := Access{Principal: Principal{Kind: PrincipalUser, Superadmin: true}}
	prompt := PromptFor(operator, true, GuardedKeys()...)
	if len(prompt.Reasons) != len(GuardedKeys()) {
		t.Errorf("the prompt covers %d of %d guarded settings", len(prompt.Reasons), len(GuardedKeys()))
	}
	if !strings.Contains(prompt.String(), "geliştirici") {
		t.Errorf("the prompt does not say whose rule this is:\n%s", prompt.String())
	}
	unavailable := PromptFor(operator, false, GuardedKeys()...)
	if !strings.Contains(unavailable.String(), "password_hash") {
		t.Errorf("with no password configured the prompt does not say how to configure one:\n%s", unavailable.String())
	}
}

// defaultValueFor returns something valid to attempt writing, so the
// "was it refused" assertions cannot pass merely because the value was
// invalid.
func defaultValueFor(t *testing.T, def Definition) any {
	t.Helper()
	switch def.Kind {
	case KindInt:
		return def.Min
	case KindBool:
		return true
	case KindEnum:
		return def.Enum[0]
	case KindString:
		return "x"
	case KindStringList:
		return []string{"x"}
	}
	t.Fatalf("no test value for kind %q", def.Kind)
	return nil
}

// --- who may change what (A7.6) ---

func customerAccess() Access {
	// The most authority the panel can give a customer: owner of their
	// own site, with a real membership row - and, since H10, of every
	// site on the deployment, which is the one-customer deployment these
	// tests are about. The customer who owns one site among others is
	// tenantAccess. UserID stays zero so the audit row records the label
	// without a foreign key to a user this test never created.
	return Access{
		Principal:     Principal{Kind: PrincipalUser, Label: "musteri@example.com"},
		Role:          RoleOwner,
		Member:        true,
		OwnsEverySite: true,
	}
}

// tenantAccess is an owner of one site on a deployment that has others
// (H10): every right on their own site, and no deployment-wide setting.
func tenantAccess() Access {
	a := customerAccess()
	a.OwnsEverySite = false
	return a
}

func operatorAccess() Access {
	return Access{Principal: Principal{Kind: PrincipalUser, Label: "operator@crucible", Superadmin: true}}
}

// The customer sees every setting, including the ones they cannot touch,
// with the value that is actually in force. Hiding them would leave them
// unable to account for their own deployment.
//
// "Cannot touch" now means exactly one thing: the setting carries legal
// weight, or it lives in a config file. Being a developer-mode setting is
// not one of them.
func TestSettingsView_ShowsTheCustomerEverything(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()

	if err := setGuarded(t, store, KeyPrivacyIPStorage, "", IPStorageFull); err != nil {
		t.Fatalf("setGuarded: %v", err)
	}

	view, err := store.SettingsView(ctx, customerAccess(), "site-a")
	if err != nil {
		t.Fatalf("SettingsView: %v", err)
	}
	if len(view) != len(AllDefinitions()) {
		t.Fatalf("the customer sees %d of %d settings", len(view), len(AllDefinitions()))
	}

	var seen bool
	for _, row := range view {
		if row.Definition.Key != KeyPrivacyIPStorage {
			continue
		}
		seen = true
		if row.Value != IPStorageFull {
			t.Errorf("the customer sees %v, want the value in force (%q)", row.Value, IPStorageFull)
		}
		if row.Source != "global" {
			t.Errorf("Source = %q, want global - the customer cannot tell a default from a choice", row.Source)
		}
		if row.Access != SettingLocked {
			t.Errorf("Access = %q, want %q", row.Access, SettingLocked)
		}
		if row.Lock == "" {
			t.Error("a locked row carries no explanation, which is what makes a panel feel broken")
		}
		if row.Reason == "" {
			t.Error("a locked row does not say what the setting decides")
		}
	}
	if !seen {
		t.Error("privacy.ip_storage did not appear in the customer's view at all")
	}

	// And every locked or read-only row explains itself. A control that
	// is simply absent, with no sentence, is indistinguishable from a bug.
	for _, row := range view {
		if !row.Access.Editable() && row.Lock == "" {
			t.Errorf("%s is not editable and gives no reason", row.Definition.Key)
		}
		if !row.Access.Editable() && !row.Definition.RequiresDeveloperPassword && !row.Definition.ConfigFileOnly {
			t.Errorf("%s is withheld from the customer without carrying legal weight "+
				"and without living in a config file", row.Definition.Key)
		}
		if row.Access.Editable() && row.Lock != "" {
			t.Errorf("%s is editable but carries a lock notice", row.Definition.Key)
		}
	}
}

func TestSettingsView_GivesTheOperatorControls(t *testing.T) {
	store := settingsStore(t)

	view, err := store.SettingsView(context.Background(), operatorAccess(), "site-a")
	if err != nil {
		t.Fatalf("SettingsView: %v", err)
	}
	for _, row := range view {
		want := SettingWritable
		if row.Definition.RequiresDeveloperPassword {
			want = SettingGated
		}
		if row.Access != want {
			t.Errorf("%s: operator access = %q, want %q", row.Definition.Key, row.Access, want)
		}
	}
}

// The refusal is on identity, before the password is considered at all -
// so no password the customer could supply changes the answer.
func TestApplySetting_RefusesTheCustomerWhateverTheySupply(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()
	gate := testGate(t, store)
	customer := customerAccess()

	// Even handed a genuinely valid authorization, minted elsewhere.
	auth := authorize(t, gate, KeyPrivacyIPStorage)
	err := store.ApplySetting(ctx, customer, KeyPrivacyIPStorage, "", IPStorageFull, auth, nil)
	if !errors.Is(err, ErrSettingNotWritable) {
		t.Fatalf("the customer changed a guarded setting (err = %v)", err)
	}
	if got, _ := store.GetStringSetting(ctx, KeyPrivacyIPStorage, ""); got != IPStorageMasked {
		t.Errorf("the value became %q despite the refusal", got)
	}

	// But a developer-mode setting that carries no legal weight *is*
	// theirs. Developer mode decides which page a setting appears on,
	// not who may touch it, and asserting the opposite here was the
	// mistake this test now guards against.
	unweighted := customerAccess()
	if err := store.ApplySetting(ctx, unweighted, KeyLogArchiveAfterDays, "", 3, devgate.Authorization{}, nil); err != nil {
		t.Errorf("the customer could not change a setting with no legal weight: %v", err)
	}
	if got, _ := store.GetIntSetting(ctx, KeyLogArchiveAfterDays, ""); got != 3 {
		t.Errorf("logs.archive_after_days = %d, want 3", got)
	}

	// And clearing is a change like any other.
	if err := store.ClearSetting(ctx, customer, KeyPrivacyIPStorage, "", auth, nil); !errors.Is(err, ErrSettingNotWritable) {
		t.Errorf("the customer reset a guarded setting (err = %v)", err)
	}
}

// A customer's attempt must not spend the operator's failure budget.
// Five guesses from a customer locking the operator out of a deployment
// they are responsible for would be a denial of service wearing the
// clothes of a security control.
func TestGateRequest_ACustomersGuessCostsNothing(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()
	gate := testGate(t, store)

	form := url.Values{devgate.FormField: {"yanlis-sifre-1234"}}
	post := func() *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.RemoteAddr = "203.0.113.9:5555"
		return r
	}

	// Far more than the lockout threshold.
	for i := 0; i < 20; i++ {
		result := gate.Verify(ctx, GateRequest(customerAccess(), post(), netip.Addr{}, GateAction(KeyPrivacyIPStorage)))
		if result.OK() {
			t.Fatal("a customer's guess was granted")
		}
		if result.Decision == devgate.DecisionWrongPassword {
			t.Fatalf("attempt %d reached argon2; the customer's guess was hashed", i+1)
		}
	}

	// The operator is still able to work.
	if result := gate.Verify(ctx, devgate.Request{
		Actions: []string{GateAction(KeyPrivacyIPStorage)}, Password: testDevPassword,
	}); !result.OK() {
		t.Errorf("the customer's guesses locked the operator out: %s", result.Decision)
	}
}

// Full mode without a key does not fail, it *degrades*: the writers
// would store the masked address and no token, so the deployment would
// silently be in masked mode while its setting said otherwise. A mode
// that quietly becomes a different mode is the worst way for this
// particular setting to be wrong, so the panel refuses the value.
func TestApplySetting_FullModeNeedsTheKeyOnDiskFirst(t *testing.T) {
	store, beats := settingsStoreAndBeats(t)
	beats.says(testdb.Collector, heartbeat.TokenKeyAbsent)
	ctx := context.Background()
	gate := testGate(t, store)
	operator := operatorAccess()

	err := store.ApplySetting(ctx, operator, KeyPrivacyIPStorage, "", IPStorageFull,
		authorize(t, gate, KeyPrivacyIPStorage), nil)
	if !errors.Is(err, ErrPreconditionUnmet) {
		t.Fatalf("full mode was accepted with no key configured (err = %v)", err)
	}
	if !strings.Contains(err.Error(), "devpass -ipkey") {
		t.Errorf("the error does not say how to fix it: %v", err)
	}
	if got, _ := store.GetStringSetting(ctx, KeyPrivacyIPStorage, ""); got != IPStorageMasked {
		t.Errorf("the refused write still changed the value to %q", got)
	}

	// The refusal is about the deployment, not the value: masked is
	// always available, because its default needs nothing on disk.
	if err := store.ApplySetting(ctx, operator, KeyPrivacyIPStorage, "", IPStorageMasked,
		authorize(t, gate, KeyPrivacyIPStorage), nil); err != nil {
		t.Errorf("masked mode was refused: %v", err)
	}

	// And once the key is there, the same write goes through - so this
	// is a precondition, not a prohibition.
	beats.says(testdb.Collector, heartbeat.TokenKeyPresent)
	if err := store.ApplySetting(ctx, operator, KeyPrivacyIPStorage, "", IPStorageFull,
		authorize(t, gate, KeyPrivacyIPStorage), nil); err != nil {
		t.Errorf("full mode was refused with the key configured: %v", err)
	}
}

// P3: the three visitor-surface settings, and the exception they are.
//
// # Why this test exists at all
//
// This project's rule is that anything which makes work for the
// developer is not opened by a role: a customer can grant themselves a
// role, and then grant us the work. These three point the other way, and
// the plan says so in as many words - switching the disclosure off makes
// work for the customer, not for us. So they carry no developer
// password, and the risk is that somebody later locks them by reflex
// because they live in the privacy category.
//
// The measurement is a customer changing all three with no authorization
// at all. If one of them grows a lock, this fails, and whoever added the
// lock reads why it was not there.
func TestTheVisitorSurfaceSettingsBelongToTheCustomer(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()

	customer := customerAccess()

	// The default first: on. A deployment where nobody has been near the
	// panel serves the disclosure.
	if on, err := store.GetBoolSetting(ctx, KeyPrivacyVisitorSurface, ""); err != nil || !on {
		t.Fatalf("the visitor surface starts at %v (err %v); the documented default is on", on, err)
	}

	for _, tc := range []struct {
		key   Key
		value any
	}{
		{KeyPrivacyVisitorSurface, false},
		{KeyPrivacyPolicyURL, "https://acme.example/gizlilik"},
		{KeyPrivacyContact, "gizlilik@acme.example"},
	} {
		if err := store.ApplySetting(ctx, customer, tc.key, "", tc.value,
			devgate.Authorization{}, nil); err != nil {
			t.Errorf("the customer could not set %s: %v.\n"+
				"These three are theirs on purpose: turning the disclosure off "+
				"makes work for them, not for us, and none of them decides what "+
				"personal data is stored", tc.key, err)
		}
	}

	if on, _ := store.GetBoolSetting(ctx, KeyPrivacyVisitorSurface, ""); on {
		t.Error("the switch did not move")
	}
	if got, _ := store.GetStringSetting(ctx, KeyPrivacyPolicyURL, ""); got != "https://acme.example/gizlilik" {
		t.Errorf("policy url = %q", got)
	}
	if got, _ := store.GetStringSetting(ctx, KeyPrivacyContact, ""); got != "gizlilik@acme.example" {
		t.Errorf("contact = %q", got)
	}
}

// TestTheVisitorSurfaceAddressesAreCheckedBeforeTheyAreStored.
//
// The value ends up in an href on a page served to the public, so the
// form is the first of two places that refuse it - the beacon refuses it
// again when it renders. Checked here rather than only there because a
// customer who typed something wrong deserves a sentence, and a database
// that never held the value cannot leak it if the second check is ever
// weakened.
func TestTheVisitorSurfaceAddressesAreCheckedBeforeTheyAreStored(t *testing.T) {
	store := settingsStore(t)
	ctx := context.Background()

	customer := customerAccess()

	for _, tc := range []struct {
		key   Key
		value string
	}{
		{KeyPrivacyPolicyURL, "javascript:alert(document.domain)"},
		{KeyPrivacyPolicyURL, "data:text/html,<script>alert(1)</script>"},
		{KeyPrivacyPolicyURL, "/gizlilik"},
		{KeyPrivacyPolicyURL, "https://ali:parola@acme.example/gizlilik"},
		{KeyPrivacyContact, "javascript:alert(1)"},
		{KeyPrivacyContact, "gizlilik@localhost"},
		{KeyPrivacyContact, "Acme <gizlilik@acme.example>"},
	} {
		err := store.ApplySetting(ctx, customer, tc.key, "", tc.value, devgate.Authorization{}, nil)
		if err == nil {
			t.Errorf("%s accepted %q, which is going onto a public page", tc.key, tc.value)
			continue
		}
		if got, _ := store.GetStringSetting(ctx, tc.key, ""); got != "" {
			t.Errorf("%s was refused and the value is %q", tc.key, got)
		}
	}

	// And clearing is allowed: a customer who set an address and thought
	// better of it must be able to take it back.
	if err := store.ApplySetting(ctx, customer, KeyPrivacyPolicyURL, "", "",
		devgate.Authorization{}, nil); err != nil {
		t.Errorf("the customer could not clear the policy address: %v", err)
	}
}

// TestSettings_EveryWriteMovesUpdatedAt.
//
// # Why this column is load-bearing now
//
// Because the beacon's disclosure page prints it. Every other sentence
// on that page describes the mode in force, so the page is correct the
// moment it is served and silent about being new - and privacy.ip_storage
// moving to full means more personal data from the next request on. The
// date is what makes that detectable, on the page and in the JSON a
// customer's own page polls.
//
// Which makes this UPDATE's third line load-bearing in a package that
// has no idea the page exists. Drop `updated_at = now()` and the column
// keeps the first write's time forever: the disclosure then shows a date
// that never moves, with no error anywhere and nothing to notice. The
// value read back would still be right, which is what every other test
// in this file checks.
//
// # And why "written" rather than "changed"
//
// Because there is no short-circuit here: saving the same value again
// writes the row again and moves the time. That is measured below, and
// it is the reason the page says the setting was last *written* on a
// date rather than last changed - and the reason it must not say which
// way it moved. A page that read this date as a change would tell a
// deployment that never touched its mode that it had just escalated.
func TestSettings_EveryWriteMovesUpdatedAt(t *testing.T) {
	ctx := context.Background()
	store := settingsStore(t)

	written := func() time.Time {
		t.Helper()
		var at time.Time
		if err := store.Pool().QueryRow(ctx, `
			SELECT updated_at FROM panel_settings
			WHERE key = $1 AND site_id = ''`,
			string(KeyPrivacyIPStorage)).Scan(&at); err != nil {
			t.Fatalf("reading updated_at: %v", err)
		}
		return at
	}

	if err := setGuarded(t, store, KeyPrivacyIPStorage, "", "masked"); err != nil {
		t.Fatalf("first write: %v", err)
	}
	first := written()

	// A different value.
	if err := setGuarded(t, store, KeyPrivacyIPStorage, "", "full"); err != nil {
		t.Fatalf("second write: %v", err)
	}
	second := written()
	if !second.After(first) {
		t.Errorf("the mode changed from masked to full and updated_at did not move "+
			"(%v then %v).\nThe beacon's disclosure page prints this column as the "+
			"date the setting was last written; a column that stops moving is a page "+
			"that shows the first write's date forever, with nothing to notice.",
			first, second)
	}

	// The same value again, which is the case that decides the page's
	// wording: this is a write, not a change.
	if err := setGuarded(t, store, KeyPrivacyIPStorage, "", "full"); err != nil {
		t.Fatalf("third write: %v", err)
	}
	if third := written(); !third.After(second) {
		t.Errorf("saving the same value again left updated_at at %v.\n"+
			"Not a defect in itself - but the disclosure page's wording depends on "+
			"which of the two this column means, and it says 'written' because "+
			"this write path has no short-circuit.", third)
	}
}
