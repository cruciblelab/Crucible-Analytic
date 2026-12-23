// What the container's init does to the configuration, run for real with
// the installer stood in for.
//
// The stand-in does the one thing the entrypoint depends on - it copies an
// example wherever a file is missing and leaves the rest alone - so these
// need neither a database nor a docker daemon and run in the gate. The
// whole chain, image included, is e2e/docker_test.go's.
package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// containerInit is the shipped entrypoint pointed at a scratch /etc.
type containerInit struct {
	conf   string
	script string
	env    []string
}

func newContainerInit(t *testing.T, env ...string) containerInit {
	t.Helper()
	root := repoRootFromWD(t)
	dir := t.TempDir()

	installer := filepath.Join(dir, "install.sh")
	// The pairs are read out of the real script, so a sixth configuration
	// file reaches this stand-in the day it reaches the installer.
	body := `#!/bin/sh
set -eu
sed -n 's/^ *copy_example \([^ ]*\)  *\([^ ]*\)$/\1 \2/p' '` + root + `/release/install.sh' |
while read -r example name; do
  [ -f "${CONF_DIR}/${name}" ] || cp '` + root + `'/"${example}" "${CONF_DIR}/${name}"
done
[ -z "${DIE_AFTER_COPYING:-}" ] || exit 1
`
	if err := os.WriteFile(installer, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	const installed = "/opt/crucible-analytic/release/install.sh"
	entrypoint := readFile(t, root, "docker/entrypoint.sh")
	if strings.Count(entrypoint, installed) != 1 {
		t.Fatalf("docker/entrypoint.sh no longer runs %s once, so this would run the "+
			"machine's own", installed)
	}
	script := filepath.Join(dir, "entrypoint.sh")
	if err := os.WriteFile(script,
		[]byte(strings.Replace(entrypoint, installed, installer, 1)), 0o755); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(dir, "etc")
	if err := os.Mkdir(conf, 0o755); err != nil {
		t.Fatal(err)
	}
	return containerInit{conf: conf, script: script, env: append([]string{
		"SUPERUSER_DSN=postgres://postgres:x@db:5432/postgres",
		"CA_SITE_ID=magaza", "CA_BACKEND_ADDR=site:443",
	}, env...)}
}

func (c containerInit) run(t *testing.T, env ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("sh", c.script, "init")
	cmd.Env = append(append(append(os.Environ(), "CA_CONF_DIR="+c.conf), c.env...), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (c containerInit) mustRun(t *testing.T, env ...string) string {
	t.Helper()
	out, err := c.run(t, env...)
	if err != nil {
		t.Fatalf("init failed: %v\n%s", err, out)
	}
	return out
}

func (c containerInit) read(t *testing.T, name string) string {
	t.Helper()
	return readFile(t, c.conf, name)
}

func (c containerInit) edit(t *testing.T, name, old, new string) {
	t.Helper()
	body := c.read(t, name)
	if strings.Count(body, old) != 1 {
		t.Fatalf("%s holds %q %d times, want once", name, old, strings.Count(body, old))
	}
	if err := os.WriteFile(filepath.Join(c.conf, name),
		[]byte(strings.Replace(body, old, new, 1)), 0o640); err != nil {
		t.Fatal(err)
	}
}

// TestAnImageUpdateLeavesTheConfigurationAsItWas.
//
// The init container runs again on every `docker compose up` that brings a
// new image. It used to adapt every file every time, so an operator's
// second site disappeared from the beacon's list and a backend moved by
// hand went back to the old one - the customer's website answering from a
// server that may no longer be there.
func TestAnImageUpdateLeavesTheConfigurationAsItWas(t *testing.T) {
	c := newContainerInit(t)
	c.mustRun(t)

	c.edit(t, "beacon.toml", `sites = ["magaza"]`, `sites = ["magaza", "blog"]`)
	c.edit(t, "collector.toml", `backend_addr = "site:443"`, `backend_addr = "yeni-site:443"`)
	c.edit(t, "panel.toml", "[logging]\ndir = \"\"", "[logging]\ndir = \"/var/log/kendi\"")
	c.edit(t, "analytics-api.toml", `listen_addr = "0.0.0.0:8082"`, `listen_addr = "127.0.0.1:8082"`)
	c.edit(t, "upgrader.toml", "\n# [backup]\n", "\n[backup]\ndir = \"/var/log/yedek\"\n")

	names := []string{"collector.toml", "beacon.toml", "analytics-api.toml", "panel.toml", "upgrader.toml"}
	before := map[string]string{}
	for _, name := range names {
		before[name] = c.read(t, name)
	}
	c.mustRun(t)
	for _, name := range names {
		if got := c.read(t, name); got != before[name] {
			t.Errorf("%s changed when init ran again:\n%s", name, firstDifference(before[name], got))
		}
	}
}

// TestAValueChangedInEnvStillReachesTheConfiguration is the other half:
// .env is where the operator says which site and which backend, so a new
// answer there has to arrive.
func TestAValueChangedInEnvStillReachesTheConfiguration(t *testing.T) {
	c := newContainerInit(t)
	c.mustRun(t)
	c.mustRun(t, "CA_BACKEND_ADDR=baska:8443")
	if got := c.read(t, "collector.toml"); !strings.Contains(got, "\nbackend_addr = \"baska:8443\"\n") {
		t.Error("SITE_BACKEND was changed in .env and the collector still proxies to the old one")
	}
}

// TestAStackFromBeforeTheRecordKeepsItsFile. Nothing says what .env held
// last time, so the file wins - and a disagreement is said out loud.
func TestAStackFromBeforeTheRecordKeepsItsFile(t *testing.T) {
	c := newContainerInit(t)
	c.mustRun(t)
	if err := os.Remove(filepath.Join(c.conf, ".init-env")); err != nil {
		t.Fatal(err)
	}
	c.edit(t, "collector.toml", `backend_addr = "site:443"`, `backend_addr = "yeni-site:443"`)
	out := c.mustRun(t)
	if got := c.read(t, "collector.toml"); !strings.Contains(got, `backend_addr = "yeni-site:443"`) {
		t.Error("the first init after the change put back the value from .env")
	}
	if !strings.Contains(out, "CA_BACKEND_ADDR") {
		t.Errorf("the file and .env disagree and nothing said so:\n%s", out)
	}
	if strings.Contains(out, "CA_SITE_ID") {
		t.Errorf("the site agrees in both places and was reported anyway:\n%s", out)
	}
}

// TestAnInitThatDiedHalfWayIsFinishedByTheNextOne. The files are there and
// still say 127.0.0.1; taken for the operator's, they would leave a stack
// whose panel nothing can reach.
func TestAnInitThatDiedHalfWayIsFinishedByTheNextOne(t *testing.T) {
	c := newContainerInit(t)
	if out, err := c.run(t, "DIE_AFTER_COPYING=1"); err == nil {
		t.Fatalf("the installer failed and init did not:\n%s", out)
	}
	c.mustRun(t)
	for name, want := range map[string]string{
		"panel.toml":     `listen_addr = "0.0.0.0:8090"`,
		"collector.toml": `site_id = "magaza"`,
		"beacon.toml":    `sites = ["magaza"]`,
	} {
		if !strings.Contains(c.read(t, name), "\n"+want+"\n") {
			t.Errorf("%s does not say %s after the init that followed a failed one", name, want)
		}
	}
}

// TestTheLogDirectoryIsRewrittenInItsOwnTableOnly.
//
// Three tables may carry a `dir`, and the two scripts that move the log
// directory used to match the key wherever it stood. Their own line is
// lifted out of each and run, because the shipped examples have the other
// `dir` commented out and an installation made from them cannot show it.
func TestTheLogDirectoryIsRewrittenInItsOwnTableOnly(t *testing.T) {
	const before = "dir = \"/var/log/ust\"\n[logging]\ndir = \"/var/log/eski\"\n[backup]\ndir = \"/var/log/yedek\"\n"
	for script, want := range map[string]string{
		"release/install.sh":   "/kayit",
		"docker/entrypoint.sh": "",
	} {
		var line string
		for _, l := range strings.Split(readFile(t, repoRootFromWD(t), script), "\n") {
			if l = strings.TrimSpace(l); strings.HasPrefix(l, "sed -i") && strings.Contains(l, `\1dir = `) {
				if line != "" {
					t.Fatalf("%s rewrites a dir key in two places; this reads one", script)
				}
				line = l
			}
		}
		if line == "" {
			t.Fatalf("%s no longer rewrites the log directory with sed", script)
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "x.toml"), []byte(before), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", "-euc", "f=x.toml CONF_DIR=. LOG_DIR=/kayit; "+line)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s\n%s", script, err, line, out)
		}
		got := readFile(t, dir, "x.toml")
		if wanted := strings.Replace(before, "/var/log/eski", want, 1); got != wanted {
			t.Errorf("%s turned\n%s\ninto\n%s\nand only [logging] was its to change", script, before, got)
		}
	}
}

func firstDifference(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := range w {
		if i >= len(g) || w[i] != g[i] {
			after := "(gone)"
			if i < len(g) {
				after = g[i]
			}
			return "  was: " + w[i] + "\n  now: " + after
		}
	}
	return "  lines were added at the end"
}
