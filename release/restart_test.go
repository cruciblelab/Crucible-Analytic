package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheRestarterRestartsWhatThisMachineRuns: the real restart.sh with
// systemd stood in for. The stand-in answers the three questions the
// script asks from a list of units, and writes down what it was told to
// restart.
//
// The script used to name four units and nothing else. A machine with only
// a collector got a beacon, a read API and a panel started for it, and a
// second site's collector was never restarted: it kept the old binary.
func TestTheRestarterRestartsWhatThisMachineRuns(t *testing.T) {
	const all = "crucible-collector crucible-beacon crucible-analytics-api crucible-panel"
	for _, c := range []struct {
		name string
		// One unit per line: its name, then whether it is enabled and
		// whether it is running.
		units string
		want  string
		fails bool
	}{
		{"all four", `
crucible-collector enabled active
crucible-beacon enabled active
crucible-analytics-api enabled active
crucible-panel enabled active`, all, false},
		{"a collector and a panel, the other units installed and never enabled", `
crucible-collector enabled active
crucible-beacon disabled inactive
crucible-analytics-api disabled inactive
crucible-panel enabled active`, "crucible-collector crucible-panel", false},
		{"a collector per site, one of them failing and one copied by hand", `
crucible-collector disabled inactive
crucible-panel enabled active
crucible-collector@magaza.service enabled active
crucible-collector@blog-2.service enabled failed
crucible-collector@eski.service disabled inactive
crucible-collector-elle.service enabled active`,
			"crucible-panel crucible-collector@magaza.service crucible-collector@blog-2.service crucible-collector-elle.service", false},
		{"enabled and stopped, or started by hand", `
crucible-collector enabled inactive
crucible-beacon disabled active`, "crucible-collector crucible-beacon", false},
		{"nothing of ours", `
crucible-collector disabled inactive`, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			units := filepath.Join(dir, "units")
			if err := os.WriteFile(units, []byte(strings.TrimSpace(c.units)+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			restarted := filepath.Join(dir, "restarted")
			shim := `#!/bin/sh
case "$1" in
  list-units)
    [ "$*" = "list-units --all --plain --no-legend crucible-collector?*.service" ] || exit 64
    grep '^crucible-collector[@-]' '` + units + `' | while read -r u _ s; do echo "$u loaded $s running A collector"; done ;;
  is-enabled) grep -q "^$3 enabled " '` + units + `' ;;
  is-active)  for u in "$@"; do :; done; grep -q "^$u [a-z]* active" '` + units + `' ;;
  restart) shift; echo "$*" >> '` + restarted + `' ;;
  *) exit 64 ;;
esac
`
			if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte(shim), 0o755); err != nil {
				t.Fatal(err)
			}
			// The script's one other act is to clear the doorbell, which on
			// a machine that has the product is real.
			script := readFile(t, repoRootFromWD(t), "release/restart.sh")
			const clears = "rm -f /run/crucible-analytic/restart-please"
			if strings.Count(script, clears) != 1 {
				t.Fatalf("release/restart.sh no longer says %q once", clears)
			}
			cmd := exec.Command("sh", "-c", strings.Replace(script, clears, ":", 1))
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			if (err != nil) != c.fails {
				t.Fatalf("restart.sh: %v\n%s", err, out)
			}
			got, _ := os.ReadFile(restarted)
			if strings.TrimSpace(string(got)) != c.want {
				t.Errorf("restarted %q, want %q\n%s", strings.TrimSpace(string(got)), c.want, out)
			}
		})
	}
}

// TestTheSecondSitesUnitIsTheFirstOnes: the unit for one more site is the
// collector's own with another configuration file. Copied by hand, a line
// of hardening added to one would be missing from the other.
func TestTheSecondSitesUnitIsTheFirstOnes(t *testing.T) {
	directives := func(name string) string {
		var out []string
		for _, line := range strings.Split(readFile(t, repoRootFromWD(t), "release/systemd/"+name), "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				out = append(out, line)
			}
		}
		return strings.Join(out, "\n")
	}
	want := strings.NewReplacer(
		"Crucible Analytic collector\n", "Crucible Analytic collector (%i)\n",
		"/collector.toml", "/collector-%i.toml",
	).Replace(directives("crucible-collector.service"))
	if got := directives("crucible-collector@.service"); got != want {
		t.Errorf("crucible-collector@.service is not crucible-collector.service with its own file:\n%s",
			firstDifference(want, got))
	}
	if !strings.Contains(want, "-config /etc/crucible-analytic/collector-%i.toml") {
		t.Error("the collector's unit no longer names its file the way this test rewrites it")
	}
}
