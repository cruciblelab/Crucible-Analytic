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
	"regexp"
	"strings"
	"testing"
	"time"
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

// TestTheCollectorStartsOnAFinishedFileAndNotBefore.
//
// Nothing in compose.yml holds the collector back, so on a new stack it is
// up before its configuration is. Between the copy and the adjustments the
// file names the example's site, and the collector must not start on it.
func TestTheCollectorStartsOnAFinishedFileAndNotBefore(t *testing.T) {
	c := newContainerInit(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "collector"),
		[]byte("#!/bin/sh\ngrep '^site_id' \"$2\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	start := func(env ...string) (string, error) {
		cmd := exec.Command("sh", c.script, "collector")
		cmd.Env = append(append(os.Environ(), "CA_CONF_DIR="+c.conf,
			"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH")), env...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	if out, err := start("CA_INIT_WAIT=1"); err == nil || !strings.Contains(out, "does not exist") {
		t.Errorf("without a configuration: err = %v, said\n%s", err, out)
	}
	if out, err := c.run(t, "DIE_AFTER_COPYING=1"); err == nil {
		t.Fatalf("the installer failed and init did not:\n%s", out)
	}

	// The file is there and unfinished. init finishes it while the
	// collector is waiting.
	type result struct {
		out string
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := start()
		done <- result{out, err}
	}()
	select {
	case r := <-done:
		t.Fatalf("the collector started on a file init had not finished: %v\n%s", r.err, r.out)
	case <-time.After(1500 * time.Millisecond):
	}
	c.mustRun(t)
	select {
	case r := <-done:
		if r.err != nil || !strings.Contains(r.out, `site_id = "magaza"`) {
			t.Errorf("after init the collector started with: %v\n%s", r.err, r.out)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("init finished and the collector is still waiting")
	}

	// Another file being new is no reason for the site to wait.
	if err := os.WriteFile(filepath.Join(c.conf, ".init-pending"), []byte("panel.toml\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := start(); err != nil || strings.Contains(out, "waiting") {
		t.Errorf("the collector waited for somebody else's file: %v\n%s", err, out)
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

// TestNothingInAContainerPointsAtItself: 127.0.0.1 is the container alone,
// so an address in an example that is right on one machine is wrong here
// unless the entrypoint moves it. It moved analytics_api_url and not
// [service_urls], and a container install could not be handed over: the
// wizard asked the panel for the read API and nobody answered.
//
// Read from the files init leaves, so the next address an example gains is
// asked about too. The DSNs are install.sh's (DB_HOST), which these tests
// stand in for.
func TestNothingInAContainerPointsAtItself(t *testing.T) {
	c := newContainerInit(t)
	c.mustRun(t)
	local := regexp.MustCompile(`127\.0\.0\.1|localhost|\[?::1`)
	for _, name := range []string{"collector.toml", "beacon.toml", "analytics-api.toml", "panel.toml", "upgrader.toml"} {
		for _, line := range strings.Split(c.read(t, name), "\n") {
			key, value, isKey := strings.Cut(line, "=")
			key = strings.TrimSpace(key)
			if !isKey || strings.HasPrefix(key, "#") || strings.Contains(value, "postgres://") {
				continue
			}
			// Trusting itself is what a container does until .env names a
			// proxy: nobody else's word is taken for a visitor's address.
			if key != "trusted_proxies" && local.MatchString(value) {
				t.Errorf("%s still says %s in a container", name, strings.TrimSpace(line))
			}
		}
	}

	// A stack from before this has the line in its file, where no init
	// adapts anything any more. This one value is put right all the same:
	// nothing answers there, whoever left it.
	c.edit(t, "panel.toml", `api = "http://analytics-api:8082/healthz"`, `api = "http://127.0.0.1:8082/healthz"`)
	c.mustRun(t)
	if !strings.Contains(c.read(t, "panel.toml"), "\napi = \"http://analytics-api:8082/healthz\"\n") {
		t.Error("an existing stack still cannot be handed over: [service_urls] api was left at 127.0.0.1")
	}
}

// TestOnlyTheProxyNamedInEnvIsTrusted: the proxy in front of a container is
// never on its loopback, so with the examples' list every visitor had the
// proxy's address - in the numbers, and in the login throttle, where thirty
// wrong passwords from anybody closed the panel to everybody.
//
// Which address it is only the operator knows. Until they say, nothing
// outside the container is believed: whoever is believed can claim any
// address.
func TestOnlyTheProxyNamedInEnvIsTrusted(t *testing.T) {
	trusts := func(c containerInit, name string) string {
		return regexp.MustCompile(`(?m)^trusted_proxies = (.*)$`).FindStringSubmatch(c.read(t, name))[1]
	}
	both := func(c containerInit, when, want string) {
		t.Helper()
		for _, name := range []string{"panel.toml", "beacon.toml"} {
			if got := trusts(c, name); got != want {
				t.Errorf("%s: %s trusts %s, want %s", when, name, got, want)
			}
		}
	}

	c := newContainerInit(t)
	c.mustRun(t)
	if got := trusts(c, "beacon.toml"); got != `["127.0.0.1/32"]` {
		t.Errorf("with nothing in .env the beacon trusts %s", got)
	}
	if got := trusts(c, "panel.toml"); got != `["127.0.0.1/32", "::1/128"]` {
		t.Errorf("with nothing in .env the panel trusts %s", got)
	}

	// Named after the first `up`, which is when the network's address
	// can be read.
	const proxy = "CA_TRUSTED_PROXIES=172.18.0.1, 2001:db8::/48"
	c.mustRun(t, proxy)
	both(c, "named in .env", `["172.18.0.1", "2001:db8::/48"]`)
	c.edit(t, "beacon.toml", `"2001:db8::/48"]`, `"10.0.0.7"]`)
	c.mustRun(t, proxy)
	if got := trusts(c, "beacon.toml"); got != `["172.18.0.1", "10.0.0.7"]` {
		t.Errorf("an image update changed a list edited in the file to %s", got)
	}

	// A stack from before .env had this: the line is new there, so it is
	// an answer and not an old value the file has since moved on from.
	if err := os.Remove(filepath.Join(c.conf, ".init-env")); err != nil {
		t.Fatal(err)
	}
	c.mustRun(t, "CA_TRUSTED_PROXIES=172.19.0.1")
	both(c, "named on an older stack", `["172.19.0.1"]`)

	for _, bad := range []string{"0.0.0.0/0", "172.18.0.1,::/0", "nginx", `1.1.1.1"] #`, "1.1.1.1|x"} {
		out, err := c.run(t, "CA_TRUSTED_PROXIES="+bad)
		if err == nil || !strings.Contains(out, "TRUSTED_PROXIES") {
			t.Errorf("TRUSTED_PROXIES=%s was accepted (%v):\n%s", bad, err, out)
		}
		both(c, "after refusing "+bad, `["172.19.0.1"]`)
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
