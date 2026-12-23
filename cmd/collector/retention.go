package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/collector"
	"github.com/cruciblelab/crucible-analytic/internal/configreport"
	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
	"github.com/cruciblelab/crucible-analytic/internal/retention"
)

// report is what this process says about the configuration it loaded.
//
// For the retention, the figure applied and not the one written: the file
// may name none, and the other sites' collectors act on this one.
func report(cfg *collector.Config) configreport.Report {
	values := configreport.Values(configreport.Collector, cfg)
	values[configreport.KeyRetentionDays] = strconv.Itoa(cfg.Retention.Resolved())
	return configreport.Report{Program: configreport.Collector, Values: values}
}

// applyRetention keeps this collector's visits for days, without touching
// what another site on the same database keeps longer.
//
// A host with a collector per site has one traffic_snapshots, and its
// policy drops whole chunks, each with every site's rows. Every collector
// used to set that policy to its own figure: the site whose file said 30
// deleted the visits of the one that said 365.
//
// When the others cannot be asked, nothing is applied. The table keeps an
// hour too much, which the next pass corrects; a wrong guess would not be.
func applyRetention(ctx context.Context, m *retention.Manager, pool *pgxpool.Pool, site string, days int) (retention.Report, error) {
	others, err := heartbeat.Retentions(ctx, pool, site)
	if err != nil {
		return retention.Report{}, fmt.Errorf("reading what the other collectors keep: %w", err)
	}
	inForce, err := m.Current(ctx)
	if err != nil {
		return retention.Report{}, err
	}
	return m.Apply(ctx, sharedPolicy(site, days, others, inForce))
}

// sharedPolicy keeps the table as long as the site that keeps longest, and
// this site as long as its own file says. The rows of a site whose
// collector is gone go when that one's last word says: nobody else would
// remove them, and a longer table is no reason to keep them.
//
// A collector that does not say - an older build, still running - may keep
// more than anybody here knows, so the table is not shortened below
// inForce, what it keeps now.
func sharedPolicy(site string, days int, others []heartbeat.Retention, inForce int) retention.Policy {
	policy := retention.Policy{Days: days, PerSite: map[string]int{site: days}}
	for _, o := range others {
		if o.Days < retention.MinDays || o.Days > retention.MaxDays {
			policy.Days = max(policy.Days, min(inForce, retention.MaxDays))
			continue
		}
		policy.Days = max(policy.Days, o.Days)
		if o.Gone {
			policy.PerSite[o.Site] = o.Days
		}
	}
	return policy
}
