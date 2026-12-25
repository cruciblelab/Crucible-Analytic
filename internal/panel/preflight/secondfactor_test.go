package preflight

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// Five answers, and each sends somebody somewhere different: add a key,
// put the old key back, wait, or nothing.
func TestTheSecondFactorVerdictCoversEveryState(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   SecondFactors
		want CheckStatus
		says string
		fix  string
		not  string
	}{
		{"nobody uses it, key present", SecondFactors{KeySet: true}, CheckPass, "şifreli", "", ""},
		{"all sealed", SecondFactors{KeySet: true, Enrolled: 3}, CheckPass, "şifreli", "", ""},
		{"no key, nobody yet", SecondFactors{}, CheckWarn, "secret_key", "install.sh", "duruyor"},
		{"no key, somebody already", SecondFactors{Enrolled: 2, Clear: 2}, CheckWarn, "şifresiz duruyor", "install.sh", ""},
		{"not turned over yet", SecondFactors{KeySet: true, Enrolled: 2, Clear: 1}, CheckWarn, "kendiliğinden", "", ""},
		{"key replaced", SecondFactors{KeySet: true, Enrolled: 2, Unreadable: 1}, CheckFail, "açılamıyor", "sırlar yedeği", ""},
		{"key removed after sealing", SecondFactors{Enrolled: 1, Unreadable: 1}, CheckFail, "açılamıyor", "sırlar yedeği", ""},
		{"replaced and not turned over: the one that locks people out", SecondFactors{KeySet: true, Enrolled: 2, Clear: 1, Unreadable: 1}, CheckFail, "açılamıyor", "sırlar yedeği", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkSecondFactors(context.Background(), Config{
				SecondFactors: func(context.Context) (SecondFactors, error) { return tc.in, nil },
			})
			if got.Status != tc.want || !strings.Contains(got.Detail, tc.says) || !strings.Contains(got.Fix, tc.fix) {
				t.Errorf("%s %q, fix %q; want %s saying %q, fix naming %q", got.Status, got.Detail, got.Fix, tc.want, tc.says, tc.fix)
			}
			if tc.fix == "" && got.Fix != "" {
				t.Errorf("a fix for something nobody has to do: %q", got.Fix)
			}
			if tc.not != "" && strings.Contains(got.Detail, tc.not) {
				t.Errorf("%q claims something that is not so", got.Detail)
			}
			// On every site owner's page: how many accounts the whole
			// deployment has is not that reader's to know (W1c).
			if strings.ContainsAny(got.Detail, "0123456789") {
				t.Errorf("%q counts accounts", got.Detail)
			}
			if got.Severity != SeverityRecommended {
				t.Errorf("severity %s: this must not be able to stop a handover", got.Severity)
			}
		})
	}

	// Not told, and could not look, are not "fine".
	if got := checkSecondFactors(context.Background(), Config{}); got.Status != CheckSkip {
		t.Errorf("nobody to ask: %s", got.Status)
	}
	if got := checkSecondFactors(context.Background(), Config{SecondFactors: func(context.Context) (SecondFactors, error) {
		return SecondFactors{}, errors.New("bağlantı koptu")
	}}); got.Status != CheckSkip || !strings.Contains(got.Detail, "bağlantı koptu") {
		t.Errorf("a failed read: %s %q", got.Status, got.Detail)
	}
}
