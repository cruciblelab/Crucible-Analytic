package panel

import (
	"maps"
	"strings"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/configreport"
	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
)

// The rule, as a table: who sees what, and who may touch it.
//
// The customer is the interesting column. They hold every right the panel
// grants on their own site, the servers are still not theirs, and both
// halves of that have to be true at once - they see the value, and there
// is nothing to click.
func TestAccessTo(t *testing.T) {
	operator := Access{Principal: Principal{Kind: PrincipalUser, Label: "operator", Superadmin: true}}
	// Shaped like the real thing: a redeemed developer session is
	// superadmin (see developerPrincipal), which is what makes it the
	// operator. Constructing one without that would be testing a
	// principal production never produces.
	developer := Access{Principal: Principal{
		Kind: PrincipalDeveloper, Label: DeveloperLabel, Superadmin: true,
	}}
	owner := Access{Principal: Principal{Kind: PrincipalUser, Label: "owner"}, Role: RoleOwner, Member: true}
	admin := Access{Principal: Principal{Kind: PrincipalUser, Label: "admin"}, Role: RoleAdmin, Member: true}
	viewer := Access{Principal: Principal{Kind: PrincipalUser, Label: "viewer"}, Role: RoleViewer, Member: true}
	// The one-customer deployment: this owner owns every site on it.
	soleOwner := owner
	soleOwner.OwnsEverySite = true
	// OwnsEverySite on an admin is a value AccessFor never produces; set
	// here so the role half of the rule is asked on its own, rather than
	// riding on the field being false.
	adminEvery := admin
	adminEvery.OwnsEverySite = true

	ordinary := Definition{Key: "test.ordinary"}
	sitewide := Definition{Key: "test.site", Scope: ScopeSite}
	global := Definition{Key: "test.global", Scope: ScopeGlobal}
	globalGuarded := Definition{Key: "test.global.guarded", Scope: ScopeGlobal, RequiresDeveloperPassword: true}
	developerOwned := Definition{Key: "test.developer", Developer: true}
	guarded := Definition{Key: "test.guarded", Developer: true, RequiresDeveloperPassword: true}
	configFile := Definition{Key: "test.configfile", Developer: true, ConfigFileOnly: true}

	cases := []struct {
		who  string
		a    Access
		def  Definition
		want SettingAccess
	}{
		{"operator, ordinary", operator, ordinary, SettingWritable},
		{"operator, developer-mode", operator, developerOwned, SettingWritable},
		{"operator, guarded", operator, guarded, SettingGated},

		{"developer session, guarded", developer, guarded, SettingGated},
		{"developer session, developer-mode", developer, developerOwned, SettingWritable},

		// The customer, with the most authority the panel can give them.
		{"owner, ordinary", owner, ordinary, SettingWritable},
		// Developer mode is a page, not a permission. A customer who
		// turns it on may change what is behind it.
		{"owner, developer-mode", owner, developerOwned, SettingWritable},
		{"owner, guarded", owner, guarded, SettingLocked},

		{"admin, developer-mode", admin, developerOwned, SettingWritable},
		{"admin, guarded", admin, guarded, SettingLocked},

		{"viewer, ordinary", viewer, ordinary, SettingReadOnly},
		{"viewer, guarded", viewer, guarded, SettingLocked},

		// A config-file setting is nobody's to change from the panel -
		// not the customer's, and not the operator's either. The panel
		// cannot honour a control over a file it does not own.
		{"operator, config file", operator, configFile, SettingReadOnly},
		{"owner, config file", owner, configFile, SettingReadOnly},
		{"viewer, config file", viewer, configFile, SettingReadOnly},

		// H10: a deployment-wide setting needs authority over every site.
		{"operator, global", operator, global, SettingWritable},
		{"developer session, global", developer, global, SettingWritable},
		{"owner of every site, global", soleOwner, global, SettingWritable},
		{"owner of one site among others, global", owner, global, SettingShared},
		{"owner of one site among others, per-site", owner, sitewide, SettingWritable},
		{"admin, global", admin, global, SettingShared},
		{"admin flagged as owning every site, global", adminEvery, global, SettingShared},
		{"admin, per-site", admin, sitewide, SettingWritable},
		// The role check comes first: a viewer reads the viewer's
		// sentence, not the shared one.
		{"viewer, global", viewer, global, SettingReadOnly},
		// And a guarded global setting stays the operator's, password and
		// all; owning every site does not open it.
		{"owner of every site, global guarded", soleOwner, globalGuarded, SettingLocked},
		{"operator, global guarded", operator, globalGuarded, SettingGated},
	}

	for _, tc := range cases {
		t.Run(tc.who, func(t *testing.T) {
			if got := tc.a.AccessTo(tc.def); got != tc.want {
				t.Errorf("AccessTo = %q, want %q", got, tc.want)
			}
		})
	}
}

// Nothing is ever hidden. Every principal who reaches the settings page
// sees every setting; what varies is whether there is a control.
func TestAccessTo_NoSettingIsInvisibleToAnyone(t *testing.T) {
	for _, a := range []Access{
		{Principal: Principal{Superadmin: true}},
		{Principal: Principal{}, Role: RoleOwner},
		{Principal: Principal{}, Role: RoleOwner, OwnsEverySite: true},
		{Principal: Principal{}, Role: RoleAdmin},
		{Principal: Principal{}, Role: RoleViewer},
		{Principal: Principal{}}, // no role at all
	} {
		for _, def := range AllDefinitions() {
			access := a.AccessTo(def)
			switch access {
			case SettingWritable, SettingGated, SettingLocked, SettingReadOnly, SettingShared:
			default:
				t.Errorf("%s produced %q, which is not one of the five renderable states", def.Key, access)
			}
		}
	}
}

// Only the operator may even try the password. A customer's attempt has
// to cost nothing, because the failure counter is shared: five guesses
// from a customer would otherwise lock the operator out of a deployment
// the operator is responsible for.
func TestMayAttemptDeveloperPassword(t *testing.T) {
	cases := map[string]struct {
		a    Access
		want bool
	}{
		"operator":          {Access{Principal: Principal{Superadmin: true}}, true},
		"developer session": {Access{Principal: Principal{Kind: PrincipalDeveloper, Superadmin: true}}, true},
		// A developer-kind principal that is somehow not superadmin is
		// not the operator. There is one route to operator status and
		// this is not it.
		"developer kind without superadmin": {Access{Principal: Principal{Kind: PrincipalDeveloper}}, false},
		"site owner":                        {Access{Principal: Principal{}, Role: RoleOwner}, false},
		"site admin":                        {Access{Principal: Principal{}, Role: RoleAdmin}, false},
		"viewer":                            {Access{Principal: Principal{}, Role: RoleViewer}, false},
		"nobody":                            {Access{}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := tc.a.MayAttemptDeveloperPassword(); got != tc.want {
				t.Errorf("MayAttemptDeveloperPassword = %v, want %v", got, tc.want)
			}
		})
	}
}

// A customer must never be shown a password field - it invites them to
// go looking for a password they cannot have, and every attempt they
// make spends part of a budget that is not theirs.
func TestPromptFor_ShowsTheCustomerALockRatherThanAField(t *testing.T) {
	owner := Access{Principal: Principal{Kind: PrincipalUser, Label: "owner"}, Role: RoleOwner}

	prompt := PromptFor(owner, true, KeyPrivacyIPStorage)
	if prompt.Entitled {
		t.Error("a site owner was marked entitled to attempt the developer password")
	}
	if prompt.Locked == "" {
		t.Fatal("no lock explanation was produced for the customer")
	}
	if len(prompt.Reasons) == 0 {
		// The lock says "you cannot change this"; the reason says what
		// the setting decides. Without the second, the panel reads as
		// arbitrary rather than governed.
		t.Error("the customer is shown a lock with no reason")
	}

	// And with the deployment's password missing, the customer is still
	// told about the lock rather than about a configuration gap that is
	// not theirs to close.
	unconfigured := PromptFor(owner, false, KeyPrivacyIPStorage)
	if got := unconfigured.String(); got != unconfigured.Locked+reasonsSuffix(unconfigured) {
		t.Errorf("the customer was shown the operator's configuration message:\n%s", got)
	}

	operator := Access{Principal: Principal{Superadmin: true}}
	if !PromptFor(operator, true, KeyPrivacyIPStorage).Entitled {
		t.Error("the operator was not marked entitled")
	}
}

// reasonsSuffix rebuilds what String appends, so the assertion above
// tests which opening sentence was chosen rather than re-testing the
// formatting.
func reasonsSuffix(p DeveloperPasswordPrompt) string {
	out := ""
	for _, reason := range p.Reasons {
		out += "\n\n- " + reason.Label + ": " + reason.Reason
	}
	return out
}

// A customer stopped at a control has three questions, and the notice
// has to answer all three or it produces a support ticket instead of an
// understanding: what is this, why can't I, and what do I do now.
//
// The third is the one usually left out, and it is the one that decides
// whether the customer feels governed or stonewalled.
func TestLockNotices_SayWhyAndWhatToDoNext(t *testing.T) {
	for name, notice := range map[string]string{
		"config file": LockNoticeConfigFile,
		"legal":       LockNoticeLegal,
	} {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(notice, "bize iletin") {
				t.Errorf("the notice does not tell the customer what to do instead:\n%s", notice)
			}
			if !strings.Contains(notice, "biz yaparız") {
				// "We will connect and do it" - the reassurance that the
				// thing they want is possible, just not by them.
				t.Errorf("the notice does not say we will do it for them:\n%s", notice)
			}
		})
	}

	// The config-file notice explains where the value actually lives,
	// and says plainly that this is not a permission - the operator
	// cannot change it here either. A message implying "you are not
	// allowed" would send the customer asking for a right that does not
	// exist for anyone.
	for _, want := range []string{"yapılandırma dosyasında", "geliştirici de dâhil"} {
		if !strings.Contains(LockNoticeConfigFile, want) {
			t.Errorf("the config-file notice does not mention %q:\n%s", want, LockNoticeConfigFile)
		}
	}

	// A viewer's lock is not about us at all, and must not send them to
	// us for something their own owner can grant.
	if strings.Contains(LockNoticeViewer, "geliştirici") {
		t.Errorf("a viewer is told to go to the developer for a permission their owner grants:\n%s", LockNoticeViewer)
	}
}

// The registry, audited against the rule rather than against itself:
// a control may be withheld from a customer for exactly two reasons, and
// anything else in developer mode is theirs to change.
//
// Written as explicit lists because the check that matters is human -
// somebody has to have decided that each entry really belongs. A test
// that derived the lists from the flags would only be asserting that the
// code equals itself.
//
// It was seven in the first group. analytics.retention_days left the
// registry entirely rather than losing its flag: how long visit records
// are kept is now a config-file value, because the developer password
// made it a locked door in a room the customer was still standing in.
//
// # Why there are two groups and not one
//
// This test began with only the first, and L3 is what showed the list
// was incomplete rather than the setting wrong. upgrade.locked carries
// no personal data at all - it decides who may start a schema migration
// - so under a single "legal weight" rule it had to be either
// mis-labelled or wrongly withheld, and it is neither.
//
// The second reason was already written down before this test met it,
// in SOZLUK.md §3 and in the L3 phase: *access to anything that can make
// work for the developer is by password, not by capability.* RoleOwner
// holds CapManageMembers and RoleAdmin holds CapUseDeveloperMode, so a
// customer can grant themselves any capability they like. That is fine
// for things that end in looking. For things that end in somebody's
// phone ringing at night, the only guard that holds is a password that
// comes from a file the panel cannot write.
func TestRegistry_OnlyLegallyWeightedSettingsAreWithheld(t *testing.T) {
	// Reason one: changing it changes what personal data this deployment
	// keeps.
	weighted := map[Key]bool{
		KeyPrivacyIPStorage:          true, // whether whole addresses are stored
		KeyLogRetentionDays:          true, // access logs contain addresses
		KeyLogImportantRetentionDays: true, // the "who got in" trail
		KeyCampaignDropParams:        true, // utm_term can carry real search text
		KeyCampaignExtraParams:       true, // stores fields we do not control
		KeyCampaignStoreClickID:      true, // a per-click permanent identifier
	}

	// Reason two: it decides who may do something that can make work for
	// the developer, so a capability cannot guard it.
	developersOwn := map[Key]bool{
		KeyUpgradeLocked:       true, // who may start a schema migration
		KeyReleaseUpdateLocked: true, // who may replace the binaries
	}
	for key := range developersOwn {
		weighted[key] = true
	}

	// The customer who owns the whole deployment: the one-customer case,
	// where H10's rule withholds nothing. A customer who owns one site
	// among others is asked about below.
	customer := Access{Principal: Principal{Kind: PrincipalUser}, Role: RoleOwner, Member: true, OwnsEverySite: true}
	for _, def := range AllDefinitions() {
		editable := customer.AccessTo(def).Editable()
		switch {
		case weighted[def.Key] && editable:
			t.Errorf("%s carries legal weight but the customer may change it", def.Key)
		case !weighted[def.Key] && !editable && !def.ConfigFileOnly:
			t.Errorf("%s is withheld from the customer without carrying legal weight; "+
				"developer mode is a page, not a permission", def.Key)
		}
	}

	for key := range weighted {
		def, ok := DefinitionFor(key)
		if !ok {
			t.Errorf("%s is listed as legally weighted but is not in the registry", key)
			continue
		}
		if !def.RequiresDeveloperPassword {
			t.Errorf("%s carries legal weight but is not password-guarded", key)
		}
	}
}

// A guarded setting belongs in developer mode too. Not for permission -
// the password does that - but because a setting deciding what personal
// data is kept has no business on a shop owner's front page next to the
// visitor count.
func TestRegistry_GuardedSettingsLiveInDeveloperMode(t *testing.T) {
	for _, key := range GuardedKeys() {
		def, _ := DefinitionFor(key)
		if !def.Developer {
			t.Errorf("%s is guarded but not in developer mode; it would sit on the ordinary "+
				"settings page with a lock and no context", key)
		}
	}
}

// --- config-file settings, shown but never editable ---

// A secret must never carry a value, whatever a report holds. The writer
// never reads a secret key (configreport.Values), but a row in the table
// is whatever some binary wrote, and this is the side that draws it - so
// this hands it exactly what a careless or older writer could.
func TestConfigFileSettings_NeverRenderASecret(t *testing.T) {
	careless := []heartbeat.ConfigReport{
		{Service: "collector", Instance: "shop", Report: configreport.Report{Program: configreport.Collector,
			Values: map[string]string{"storage.timescale_dsn": "postgres://collector:hunter2@db/analytics"}}},
		{Service: "beacon_writer", Report: configreport.Report{Program: configreport.Beacon,
			Values: map[string]string{"timescale_dsn": "postgres://beacon:hunter2@db/analytics",
				"listen_addr": "127.0.0.1:8081"}}},
		{Service: "panel_user", Report: configreport.Report{Program: configreport.Panel,
			Values: map[string]string{"developer_gate.password_hash": "$argon2id$v=19$m=19456,t=2,p=1$abc$def"}}},
	}

	var sawSecret, sawOrdinary bool
	for _, setting := range ConfigFileSettings(careless) {
		if setting.Secret {
			sawSecret = true
			if setting.Value != "" || setting.Known {
				t.Errorf("%s.%s carried a value: %q", setting.Service, setting.Key, setting.Value)
			}
			continue
		}
		if setting.Service == "beacon_writer" && setting.Key == "listen_addr" {
			sawOrdinary = true
			if setting.Value != "127.0.0.1:8081" || !setting.Known {
				t.Errorf("an ordinary value did not come through: %q (known %v)", setting.Value, setting.Known)
			}
		}
	}
	if !sawSecret {
		t.Error("the registry lists no secrets, so this test proves nothing")
	}
	if !sawOrdinary {
		t.Error("beacon.listen_addr is missing from the registry")
	}
}

// "Not reported" and "empty in the file" are different facts - one about
// the deployment, one about the panel - and rendering them the same way
// would have the customer chasing a value that is set. And a program
// nobody reported for still gets its rows, marked unknown, rather than
// vanishing from the list.
func TestConfigFileSettings_DistinguishUnknownFromEmpty(t *testing.T) {
	settings := ConfigFileSettings([]heartbeat.ConfigReport{{
		Service: "collector", Instance: "shop",
		Report: configreport.Report{Program: configreport.Collector, Values: map[string]string{"logging.dir": ""}},
	}})

	var checkedEmpty, checkedUnreportedKey, checkedSilentProgram bool
	for _, setting := range settings {
		switch {
		case setting.Service == "collector@shop" && setting.Key == "logging.dir":
			checkedEmpty = true
			if !setting.Known {
				t.Error("a reported empty value was shown as unknown")
			}
		case setting.Service == "collector@shop" && setting.Key == "mode":
			checkedUnreportedKey = true
			if setting.Known {
				t.Error("a key the report did not carry was shown as known")
			}
		case setting.Service == "beacon" && setting.Key == "path_prefix":
			checkedSilentProgram = true
			if setting.Known {
				t.Error("a program nobody reported for was shown as known")
			}
		}
	}
	if !checkedEmpty || !checkedUnreportedKey || !checkedSilentProgram {
		t.Errorf("the rows this test relies on are missing (empty %v, unreported key %v, silent program %v)",
			checkedEmpty, checkedUnreportedKey, checkedSilentProgram)
	}
}

// Two collectors on one deployment are two sets of rows, each with its
// own values, named by the row that reported them. On the live rig the
// list had one collector row for two collectors.
func TestConfigFileSettings_OneSetPerReportingProcess(t *testing.T) {
	reports := []heartbeat.ConfigReport{
		{Service: "collector", Instance: "a", Report: configreport.Report{Program: configreport.Collector,
			Values: map[string]string{"site_id": "a"}}},
		{Service: "collector", Instance: "b", Report: configreport.Report{Program: configreport.Collector,
			Values: map[string]string{"site_id": "b"}}},
		// An older build's row: no report. It is not a collector the
		// list can say anything about, and it must not take the place of
		// the two that did report.
		{Service: "collector"},
	}
	got := map[string]string{}
	for _, setting := range ConfigFileSettings(reports) {
		if setting.Key == "site_id" {
			got[setting.Service] = setting.Value
		}
	}
	want := map[string]string{"collector@a": "a", "collector@b": "b"}
	if !maps.Equal(got, want) {
		t.Errorf("site_id rows = %v, want %v", got, want)
	}
}

// Every reported file key has words, and every word has a key: the keys
// are configreport's, the words are the panel's, and one list must not
// grow without the other.
func TestConfigFileLabelsAreTheReportedKeys(t *testing.T) {
	keys := map[string]bool{}
	for _, entry := range configreport.Entries {
		if entry.Live {
			continue
		}
		key := entry.Program + "." + entry.Key
		keys[key] = true
		label, ok := configFileLabels[key]
		if !ok || label.Label == "" || label.Help == "" {
			t.Errorf("%s is reported and has no label or help; the wizard would show a bare TOML path", key)
		}
	}
	for key := range configFileLabels {
		if !keys[key] {
			t.Errorf("%s has words and no configreport entry; nothing reports it, so the row would always say \"not reported\"", key)
		}
	}
}

// The notice says the limit applies to everyone and where the values
// come from.
func TestConfigFileSettings_TheNoticeSaysWhatItShows(t *testing.T) {
	if !strings.Contains(ConfigFileNotice, "değiştirilemezler") ||
		!strings.Contains(ConfigFileNotice, "geliştirici tarafından da") {
		// The notice must say this is not a permission. A customer told
		// "you may not" goes looking for who may; told "nobody does this
		// here", they know the shape of the answer.
		t.Errorf("the notice does not say the limit applies to everyone:\n%s", ConfigFileNotice)
	}
	if !strings.Contains(ConfigFileNotice, "çalışan sürecin yüklediğini") {
		t.Errorf("the notice does not say the values are what the running process loaded:\n%s", ConfigFileNotice)
	}
}

// TestAnOwnerOfOneSiteChangesNoDeploymentWideSetting is H10's rule over
// the real registry: an owner who does not own every site has a control
// for every ordinary per-site setting and for no global one, and every
// global one it withholds says why with the shared sentence - never the
// developer's or the viewer's, which would send the reader to the wrong
// person.
func TestAnOwnerOfOneSiteChangesNoDeploymentWideSetting(t *testing.T) {
	owner := Access{Principal: Principal{Kind: PrincipalUser}, Role: RoleOwner, Member: true}
	globals := 0
	for _, def := range AllDefinitions() {
		if def.ConfigFileOnly || def.RequiresDeveloperPassword {
			continue
		}
		got := owner.AccessTo(def)
		switch def.Scope {
		case ScopeGlobal:
			globals++
			if got != SettingShared {
				t.Errorf("%s is deployment-wide and an owner of one site gets %q, want %q", def.Key, got, SettingShared)
			}
		case ScopeSite:
			if got != SettingWritable {
				t.Errorf("%s is per-site and the site's owner gets %q, want %q", def.Key, got, SettingWritable)
			}
		default:
			t.Errorf("%s has no scope", def.Key)
		}
	}
	if globals == 0 {
		t.Fatal("the registry has no ordinary global setting; the rule above asked nothing")
	}
	if !strings.Contains(LockNoticeShared, "bütün siteleri") {
		t.Errorf("the shared sentence does not say the setting reaches every site:\n%s", LockNoticeShared)
	}
}
