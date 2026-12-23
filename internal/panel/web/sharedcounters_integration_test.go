//go:build integration

package web

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
	"github.com/cruciblelab/crucible-analytic/internal/panel"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// The beacon has one row for every site, and its counters are their sum.
// On a deployment shared by two customers the owner of one site read the
// other's traffic off it: the total, less their own (PLAN §X4). That
// owner is told the service is running, and that the numbers are the
// operator's; the operator reads them, with addresses shortened.
func TestATenantReadsNoSharedCountersOnHealth(t *testing.T) {
	srv, store := setupSoleTenantServer(t)
	ctx := context.Background()
	restoreGlobal(t, store, panel.KeyBeaconSites)
	admin := testdb.Admin(t)
	testdb.Lock(t, admin, testdb.HeartbeatLock)
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM service_heartbeat WHERE version = 'x4-ortak'`)
	})
	tenant := makeUser(t, store, "x4-kiraci", false)
	other := makeUser(t, store, "x4-oteki", false)
	operator := makeUser(t, store, "x4-isletmeci", true)
	for site, who := range map[string]panel.User{w3Own: tenant, w3Other: other} {
		if err := store.AddMember(ctx, site, who.ID, panel.RoleOwner, panel.Grant{}); err != nil {
			t.Fatal(err)
		}
	}
	const visitor = "198.51.100.23"
	writeBeatDetail(t, store, testdb.Beacon, "x4-ortak", time.Now().Add(-time.Hour),
		map[string]int64{heartbeat.CounterWritten: 48213, heartbeat.CounterRejectedUnknownSite: 7319},
		ownLog{text: "beacon: event from " + visitor + " refused", at: time.Now()}, "", heartbeat.TokenKeyUnknown)

	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	read := func(who panel.User) (page, file string, row diagnosticService) {
		t.Helper()
		c := signedIn(t, server.URL, who.Email)
		_, page = get(t, c, server.URL+HealthPath)
		_, file = get(t, c, server.URL+DiagnosticPath)
		for _, r := range diagnosticOf(t, c, server.URL).Services.Rows {
			if r.Version == "x4-ortak" {
				row = r
			}
		}
		if !strings.Contains(page, "x4-ortak") || row.Version == "" {
			t.Fatalf("%s is not shown that the beacon is running", who.Email)
		}
		return page, file, row
	}

	page, file, row := read(tenant)
	for _, secret := range []string{"48.213", "48213", "7.319", "7319", "event from", visitor} {
		if strings.Contains(page, secret) || strings.Contains(file, secret) {
			t.Errorf("the owner of one site among others reads %q", secret)
		}
	}
	if !strings.Contains(page, testLang(t).T("saglik.sayac_isletmecide")) || !row.Withheld {
		t.Error("the numbers are missing and nothing says why")
	}

	page, file, row = read(operator)
	if !strings.Contains(page, "48.213") || row.Counters[heartbeat.CounterWritten] != 48213 || row.Withheld {
		t.Error("the operator is not shown the counters")
	}
	if !strings.Contains(page, "198.51.100.0/24") || strings.Contains(page, visitor) || strings.Contains(file, visitor) {
		t.Error("the last error shows a visitor's address in full")
	}
}
