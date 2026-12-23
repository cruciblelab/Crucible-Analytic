package release

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The configuration a machine by hand ends up with, and the one install.sh
// leaves. Every account command is a stand-in that writes down what it was
// asked, so this needs neither root nor accounts; the modes are real.
func permissionsAfter(t *testing.T, script string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	conf := filepath.Join(dir, "etc", "crucible-analytic")
	if err := os.MkdirAll(conf, 0o755); err != nil {
		t.Fatal(err)
	}
	files := []string{"collector.toml", "beacon.toml", "analytics-api.toml", "panel.toml",
		"upgrader.toml", "ip_hash_key"}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(conf, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	bin, record := filepath.Join(dir, "bin"), filepath.Join(dir, "record")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	stand := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"chown", "chgrp"} {
		stand(name, `who="$1"; shift; for f in "$@"; do echo "`+name+` $who $f" >> '`+record+`'; done`)
	}
	stand("usermod", `echo "member $2 $3" >> '`+record+`'`)
	for _, name := range []string{"useradd", "groupadd", "getent", "systemctl"} {
		stand(name, "exit 0")
	}

	cmd := exec.Command("bash", "-euc", strings.ReplaceAll(script, "/etc/crucible-analytic", conf))
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	// Files another set of commands had given to the service account, so
	// that leaving the owner alone is not mistaken for making it root.
	owner, group := map[string]string{}, map[string]string{}
	got := map[string]string{}
	lines, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(lines)), "\n") {
		what, rest, _ := strings.Cut(line, " ")
		who, path, _ := strings.Cut(rest, " ")
		switch what {
		case "member":
			got["account "+path] += who + " "
		case "chgrp":
			group[path] = who
		case "chown":
			u, g, both := strings.Cut(who, ":")
			owner[path] = u
			if both {
				group[path] = g
			}
		}
	}
	for _, f := range append(files, ".") {
		path := filepath.Join(conf, f)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		u, g := owner[path], group[path]
		if u == "" {
			u = "crucible"
		}
		got[f] = fmt.Sprintf("%s:%s %04o", u, g, info.Mode().Perm())
	}
	return got
}

// TestTheGuidesPermissionsAreTheInstallers.
//
// The guide's own commands gave every *.toml to the services' group, after
// the step that had taken upgrader.toml out of it. That file carries the
// one password that can rewrite the database, and the panel could read it.
func TestTheGuidesPermissionsAreTheInstallers(t *testing.T) {
	root := repoRootFromWD(t)

	guide := readFile(t, root, "KURULUM.md")
	const heading = "### Yapılandırmayı servisler okuyabiliyor mu"
	_, section, found := strings.Cut(guide, heading)
	if !found {
		t.Fatalf("KURULUM.md has no %q", heading)
	}
	_, section, _ = strings.Cut(section, "```bash\n")
	block, _, _ := strings.Cut(section, "```")

	script := readFile(t, root, "release/install.sh")
	const from, to = "  getent group \"${CONF_GROUP}\"", "  # Only when the units really went to systemd."
	_, part, _ := strings.Cut(script, from)
	part, _, found = strings.Cut(part, to)
	if !found {
		t.Fatal("release/install.sh no longer sets the configuration's permissions where this test looks")
	}
	installer := permissionsAfter(t, "CONF_DIR=/etc/crucible-analytic CONF_GROUP=crucible-conf "+
		"RUN_AS=crucible RUN_AS_UPGRADER=crucible-upgrader\n"+from+part)
	byHand := permissionsAfter(t, block)

	var names []string
	for name := range installer {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if installer[name] != byHand[name] {
			t.Errorf("%s: install.sh leaves %q and the guide %q", name, installer[name], byHand[name])
		}
	}
	for name, want := range map[string]string{
		"upgrader.toml":  "root:crucible-upgrader 0640",
		"panel.toml":     "root:crucible-conf 0640",
		"collector.toml": "root:crucible-conf 0640",
		".":              "root:crucible-conf 0750",
	} {
		if installer[name] != want {
			t.Errorf("install.sh leaves %s as %q, want %q", name, installer[name], want)
		}
	}

	// The one other place that used to hand these files out, before the
	// accounts existed: the services could then rewrite their own
	// configuration, and read the upgrader's.
	for _, bad := range []string{"chown crucible: /etc/crucible-analytic", "chgrp crucible /etc/crucible-analytic"} {
		if strings.Contains(guide, bad) {
			t.Errorf("KURULUM.md says %q", bad)
		}
	}
}
