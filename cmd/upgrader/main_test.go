package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/backup"
	"github.com/cruciblelab/crucible-analytic/internal/schemafiles"
)

// TestOnlyAnUnconfiguredDirectoryLetsAnUpgradeSkipItsBackup.
//
// # What goes wrong in each direction
//
// Too strict, and a deployment that never configured backups can no
// longer upgrade its schema. L2 stops the services while the schema is
// behind, so that deployment is not waiting - it is down, and the
// feature that put it there was added as a precaution.
//
// Too loose, and the copy is skipped at the one moment it was worth
// taking: a full disk, a directory nobody can write, a database that
// could not be read. Those are the failures a customer needs to hear
// about before the DDL runs, not after.
//
// # Why this test exists at all
//
// The decision was a closure inside main. A mutation flipping it to
// "nothing is optional" changed nothing anywhere in the suite, because
// the only caller is the applier and the applier's tests supply their
// own predicate. The wiring was the untested half of a decision whose
// two failure modes are both bad.
func TestOnlyAnUnconfiguredDirectoryLetsAnUpgradeSkipItsBackup(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want bool
	}{
		{"no directory configured", backup.ErrNotConfigured, true},
		{"and still recognised through a wrapping",
			fmt.Errorf("taking the pre-upgrade copy: %w", backup.ErrNotConfigured), true},
		{"the disk is full", errors.New("this backup needs about 181862 bytes and " +
			"the disk has 49152 available"), false},
		{"the directory cannot be written", errors.New("permission denied"), false},
		{"the database could not be read", errors.New("connection refused"), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := backupOptional(c.err); got != c.want {
				t.Errorf("backupOptional = %v, want %v.\n"+
					"true means the schema upgrade goes ahead with no copy behind "+
					"it; false means it stops with the reason on the row",
					got, c.want)
			}
		})
	}
}

// The restore builds the whole schema, not most of it.
//
// # Why this needs saying
//
// internal/backup cannot import internal/schemafiles - that package
// embeds backup's own schema.sql, so the dependency only points one way
// - and the list is therefore copied across in schemaFiles above. A
// copy is a place for something to go missing.
//
// The failure would be quiet in the worst way. A restore into a
// database missing one table stops on that table, in front of somebody
// rehearsing a disaster recovery, and what they conclude is that their
// backup is broken. It is not: the thing that rebuilt the database is.
//
// Both directions, because a list can be wrong by dropping an entry or
// by inventing one.
func TestTheRestoreSchemaIsTheWholeSchema(t *testing.T) {
	got := schemaFiles()
	if len(got) != len(schemafiles.InOrder) {
		t.Fatalf("the restore builds %d files and the schema has %d",
			len(got), len(schemafiles.InOrder))
	}
	for i, want := range schemafiles.InOrder {
		if got[i].Path != want.Path {
			t.Errorf("file %d is %s, want %s. The order is load-bearing: a schema "+
				"applied in a different sequence is the least debuggable failure this "+
				"could have", i, got[i].Path, want.Path)
		}
		if got[i].SQL != want.SQL {
			t.Errorf("%s: the SQL differs from what the build embeds", want.Path)
		}
	}
}

// TestTheGuideFinishesWhatRestoreStarts.
//
// -restore ends by naming a heading of the guide, and the step under it
// that matters most is the one nobody would miss: the database it filled
// carries the mark "this may be emptied", and it is about to be the live
// one.
func TestTheGuideFinishesWhatRestoreStarts(t *testing.T) {
	guide, err := os.ReadFile("../../KURULUM.md")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	const heading = "Yeni makineye taşıma"
	if !strings.Contains(string(source), `KURULUM.md, \"`+heading+`\"`) {
		t.Fatal("-restore no longer names the heading this test looks for")
	}
	_, section, found := strings.Cut(string(guide), "\n### "+heading)
	if !found {
		t.Fatalf("KURULUM.md has no heading %q, and -restore sends people to it", heading)
	}
	section, _, _ = strings.Cut(section, "\n### ")
	swap := strings.Index(section, "RENAME TO analytics;")
	drop := strings.Index(section, "DROP TABLE "+backup.RestoreMarker+";")
	if swap < 0 || drop < swap {
		t.Errorf("the procedure must drop %s once the restored database is the live one; "+
			"while it is there the next restore may empty it", backup.RestoreMarker)
	}
}
