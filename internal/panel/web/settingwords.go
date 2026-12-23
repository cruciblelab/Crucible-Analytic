package web

import (
	"github.com/cruciblelab/crucible-analytic/internal/devgate"
	"github.com/cruciblelab/crucible-analytic/internal/panel"
	"github.com/cruciblelab/crucible-analytic/internal/panel/ui"
)

// A setting's words, in the reader's language.
//
// The registry holds them in the base language, beside the rule they
// describe, and it stays the only place that does. Every other pack says
// them under ayar.<key>. Until PLAN §X5 no pack could: the English panel
// had a Turkish Settings page. TestEverySettingIsTranslated holds a pack
// to every definition, both ways.

// inWords is a row with its words in the reader's language.
func inWords(lang *ui.Language, v panel.SettingView) panel.SettingView {
	def := &v.Definition
	word := func(part, base string) string {
		if key := "ayar." + string(def.Key) + "." + part; base != "" && lang.Has(key) {
			return lang.T(key)
		}
		return base
	}
	def.Label = word("ad", def.Label)
	def.Help = word("yardim", def.Help)
	def.GateReason = word("gerekce", def.GateReason)
	v.Reason = def.GateReason
	v.Lock = notice(lang, v.Lock)
	return v
}

// noticeKeys names in a pack the notices that are Go constants.
var noticeKeys = map[string]string{
	panel.LockNoticeConfigFile: "ayar.kilit.dosya",
	panel.LockNoticeLegal:      "ayar.kilit.hukuki",
	panel.LockNoticeViewer:     "ayar.kilit.izleyici",
	panel.LockNoticeShared:     "ayar.kilit.ortak",
	devgate.Notice:             "ayar.kapi.not",
}

// notice is one of them on its own.
func notice(lang *ui.Language, base string) string {
	if key := noticeKeys[base]; key != "" && lang.Has(key) {
		return lang.T(key)
	}
	return base
}
