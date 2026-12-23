package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestARoleIsCreatedWithThePasswordItsFileCarries.
//
// The machine this is for has its configuration back from a backup and a
// cluster with no roles in it. The installer used to give each role a new
// password, print five of them and leave the files wrong.
//
// The two functions are lifted out of the script and run: creating roles
// needs a cluster of its own, and the one the suite has is shared.
func TestARoleIsCreatedWithThePasswordItsFileCarries(t *testing.T) {
	root := repoRootFromWD(t)
	script := readFile(t, root, "release/install.sh")
	cut := func(from, to string) string {
		t.Helper()
		i := strings.Index(script, from)
		if i < 0 {
			t.Fatalf("release/install.sh no longer has %q", from)
		}
		j := strings.Index(script[i:], to)
		if j < 0 {
			t.Fatalf("release/install.sh: no end after %q", from)
		}
		return script[i : i+j+len(to)]
	}
	lifted := cut("ROLE_CREDENTIAL=(", "\n)\n") + cut("password_on_file() {", "\n}\n") + cut("password_in() {", "\n}\n")
	if !strings.Contains(script, `pw="$(password_on_file "${role}")"`) {
		t.Fatal("the role stage no longer asks the configuration file for a password")
	}

	conf := t.TempDir()
	ask := func(role string) string {
		t.Helper()
		cmd := exec.Command("bash", "-euo", "pipefail", "-c", lifted+`password_on_file "$1"`, "bash", role)
		cmd.Env = append(os.Environ(), "CONF_DIR="+conf, "ROOT="+root, "HERE="+root+"/release")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", role, err, out)
		}
		return string(out)
	}
	files := map[string]string{
		"collector": "collector.toml", "beacon_writer": "beacon.toml",
		"analytics_reader": "analytics-api.toml", "panel_user": "panel.toml",
		"schema_admin": "upgrader.toml",
	}
	examples := map[string]string{"collector.toml": "config.example.toml"}
	put := func(file, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(conf, file), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for role, file := range files {
		if got := ask(role); got != "" {
			t.Errorf("%s: no configuration file, and the password is %q", role, got)
		}
		example := examples[file]
		if example == "" {
			example = strings.TrimSuffix(file, ".toml") + ".example.toml"
		}
		body := readFile(t, root, example)
		put(file, body)
		if got := ask(role); got != "" {
			t.Errorf("%s would be created with the example's password %q, which everybody knows", role, got)
		}
		i := strings.Index(body, "postgres://"+role+":")
		if i < 0 {
			t.Fatalf("%s has no DSN for %s", example, role)
		}
		i += len("postgres://" + role + ":")
		j := i + strings.Index(body[i:], "@")
		put(file, body[:i]+"3f9ac0de41"+body[j:])
		if got := ask(role); got != "3f9ac0de41" {
			t.Errorf("%s: its file carries 3f9ac0de41 and the role would get %q", role, got)
		}
		put(file, body[:i]+"a%40b"+body[j:])
		if got := ask(role); got != "" {
			t.Errorf("%s: an escaped password would be used literally as %q", role, got)
		}
	}
}
