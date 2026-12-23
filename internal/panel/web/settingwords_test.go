package web

import (
	"regexp"
	"strings"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/panel"
)

var dataSetID = regexp.MustCompile(`\b[a-z]+-(?:asn|country)\b`)

// The registry speaks the base language; every other pack has to say
// each setting itself, or its Settings page is half in Turkish (PLAN
// §X5). Both ways: a definition added without its translation, and a
// translation left behind by a definition that is gone.
func TestEverySettingIsTranslated(t *testing.T) {
	cats := newTestServer(t).Renderer.Catalogs()
	want := map[string]string{}
	for _, def := range panel.AllDefinitions() {
		for part, base := range map[string]string{"ad": def.Label, "yardim": def.Help, "gerekce": def.GateReason} {
			if base != "" {
				want["ayar."+string(def.Key)+"."+part] = base
			}
		}
	}
	for base, key := range noticeKeys {
		want[key] = base
	}
	for _, lang := range cats.Languages() {
		if lang == cats.Base() {
			continue
		}
		has := map[string]bool{}
		for _, key := range lang.Keys() {
			has[key] = true
			if strings.HasPrefix(key, "ayar.") && want[key] == "" {
				t.Errorf("%s says %q, which no setting has", lang.Code, key)
			}
		}
		for key, base := range want {
			if !has[key] {
				t.Errorf("%s does not say %q: %.60s", lang.Code, key, base)
			} else if lang.T(key) == base {
				t.Errorf("%s says %q in the base language", lang.Code, key)
			} else {
				// The data sets come from internal/ipsources, so a new
				// one appears in the base text by itself and nowhere else.
				for _, id := range dataSetID.FindAllString(base, -1) {
					if !strings.Contains(lang.T(key), id) {
						t.Errorf("%s: %q does not name %s", lang.Code, key, id)
					}
				}
			}
		}
	}
}
