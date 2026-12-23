package main

import (
	"reflect"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/collector"
	"github.com/cruciblelab/crucible-analytic/internal/configreport"
	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
	"github.com/cruciblelab/crucible-analytic/internal/retention"
)

func TestAFileWithoutARetentionReportsTheDefault(t *testing.T) {
	if got := report(&collector.Config{}).Values[configreport.KeyRetentionDays]; got != "90" {
		t.Errorf("reported %q; the other collectors would not know this one keeps 90 days", got)
	}
}

func TestSharedPolicy(t *testing.T) {
	for name, c := range map[string]struct {
		others      []heartbeat.Retention
		inForce     int
		wantDays    int
		wantPerSite map[string]int
	}{
		"alone":                 {nil, 365, 30, map[string]int{"a": 30}},
		"another keeps longer":  {[]heartbeat.Retention{{Site: "b", Days: 365}}, 30, 365, map[string]int{"a": 30}},
		"another keeps shorter": {[]heartbeat.Retention{{Site: "b", Days: 7}}, 7, 30, map[string]int{"a": 30}},
		"one that is gone is kept as long as it said": {
			[]heartbeat.Retention{{Site: "b", Days: 365, Gone: true}, {Site: "c", Days: 7, Gone: true}}, 30,
			365, map[string]int{"a": 30, "b": 365, "c": 7}},
		"one that does not say: not shorter than now": {[]heartbeat.Retention{{Site: "b"}}, 90, 90, map[string]int{"a": 30}},
		"one that does not say, nothing in force":     {[]heartbeat.Retention{{Site: "b"}}, 0, 30, map[string]int{"a": 30}},
		"a figure no file may hold":                   {[]heartbeat.Retention{{Site: "b", Days: 9999}}, 90, 90, map[string]int{"a": 30}},
		"in force above the ceiling":                  {[]heartbeat.Retention{{Site: "b"}}, 3650, retention.MaxDays, map[string]int{"a": 30}},
	} {
		got := sharedPolicy("a", 30, c.others, c.inForce)
		if got.Days != c.wantDays || !reflect.DeepEqual(got.PerSite, c.wantPerSite) {
			t.Errorf("%s: %+v, want %d days and %v", name, got, c.wantDays, c.wantPerSite)
		}
		if err := got.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
