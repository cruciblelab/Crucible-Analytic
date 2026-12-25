package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestARoleIsCreatedWithThePasswordItsFileCarries.
//
// The machine this is for has its configuration back from a backup and a
// cluster with no roles in it. The installer used to give each role a new
// password, print five of them and leave the files wrong.
//
// The functions are lifted out of the script and run: creating roles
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
	lifted := cut("ROLE_CREDENTIAL=(", "\n)\n") + cut("password_on_file() {", "\n}\n") +
		cut("carries_the_example() {", "\n}\n") + cut("password_in() {", "\n}\n")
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

// TestAnInstallThatStoppedHalfwayIsFinishedByTheNextOne.
//
// Found on an empty server. The package was unpacked in /root, the first
// schema could not be read, and the run stopped - after it had made five
// roles. The next run kept those roles' passwords, which nobody knew any
// more, wrote five new configuration files with the example's password in
// them, and said "done". No service could sign in.
//
// The two stages are lifted out of the script and run against a psql_db
// that remembers what it was told: making roles for real needs a cluster
// with none of them in it, and the suite's is shared.
func TestAnInstallThatStoppedHalfwayIsFinishedByTheNextOne(t *testing.T) {
	root := repoRootFromWD(t)
	script := readFile(t, root, "release/install.sh")
	between := func(from, to string) string {
		t.Helper()
		i := strings.Index(script, from)
		if i < 0 {
			t.Fatalf("release/install.sh no longer has %q", from)
		}
		j := strings.Index(script[i:], to)
		if j < 0 {
			t.Fatalf("release/install.sh: %q does not come after %q any more. The configuration files have "+
				"to be there before the roles are, or a run that stops in between leaves five passwords nobody has", to, from)
		}
		return script[i : i+j]
	}
	stages := between("say \"configuration files\"", "# --------------------------------------------------------------- schemas\n")
	if !strings.Contains(stages, "CREATE ROLE ${role} LOGIN PASSWORD") {
		t.Fatal("the stages between the configuration files and the schemas no longer create the roles")
	}
	prelude := `
say() { printf '== %s\n' "$*"; }
die() { printf 'install: %s\n' "$*" >&2; exit 1; }
newsecret() { od -An -tx1 -N24 /dev/urandom | tr -d " \n"; }
DRY_RUN=0 PROFILE="" DB_HOST="" DB_NAME=analytics
psql_db() {
  local a pw=""
  for a in "$@"; do
    case "$a" in
      pw=*) pw="${a#pw=}" ;;
      *"FROM pg_roles WHERE rolname = "*) a="${a#*\'}"; cat "${ROLES}/${a%%\'*}" >/dev/null 2>&1 && echo 1; return 0 ;;
      GRANT*) return 0 ;;
    esac
  done
  read -r _ _ role _
  [ "${role}" != "${STOP_AT:-}" ] || return 1
  printf '%s' "${pw}" > "${ROLES}/${role}"
}
` + between("ROLE_CREDENTIAL=(", "\n)\n") + "\n)\n"

	files := map[string]string{
		"collector": "collector.toml", "beacon_writer": "beacon.toml",
		"analytics_reader": "analytics-api.toml", "panel_user": "panel.toml",
		"schema_admin": "upgrader.toml",
	}
	for _, stopAt := range []string{"collector", "panel_user", "the end"} {
		t.Run("stopped at "+stopAt, func(t *testing.T) {
			conf, roles := t.TempDir(), t.TempDir()
			run := func(stop string) (string, error) {
				cmd := exec.Command("bash", "-euo", "pipefail", "-c", prelude+stages+
					`printf 'unknown: %s\n' "${#UNKNOWN_PW[@]}"`)
				cmd.Env = append(os.Environ(), "CONF_DIR="+conf, "ROOT="+root, "HERE="+root+"/release",
					"LOG_DIR="+t.TempDir(), "STATE_DIR="+t.TempDir(), "ROLES="+roles, "STOP_AT="+stop)
				out, err := cmd.CombinedOutput()
				return string(out), err
			}
			first, err := run(stopAt)
			if stopped := err != nil; stopped != (stopAt != "the end") {
				t.Fatalf("the first run: %v\n%s", err, first)
			}
			second, err := run("")
			if err != nil {
				t.Fatalf("the second run: %v\n%s", err, second)
			}
			if !strings.Contains(second, "unknown: 0\n") {
				t.Errorf("after the second run there are roles whose password nobody knows:\n%s", second)
			}
			for role, file := range files {
				made, err := os.ReadFile(filepath.Join(roles, role))
				if err != nil {
					t.Errorf("%s was never created", role)
					continue
				}
				body, err := os.ReadFile(filepath.Join(conf, file))
				if err != nil {
					t.Fatal(err)
				}
				if len(made) != 48 || !strings.Contains(string(body), "postgres://"+role+":"+string(made)+"@") {
					t.Errorf("%s was created with a password %s does not carry", role, file)
				}
			}
		})
	}
}

// TestThePackageDoesNotHaveToBeReadableByPostgres.
//
// psql runs as postgres through sudo, and a path given to it is opened by
// postgres. On Ubuntu /root is 0700 and a home directory is 0750, so the
// first schema stopped the install on the most ordinary way to do it. The
// shell opens the files instead and psql reads them on its input.
func TestThePackageDoesNotHaveToBeReadableByPostgres(t *testing.T) {
	script := readFile(t, repoRootFromWD(t), "release/install.sh")
	script = strings.ReplaceAll(script, "\\\n", " ")
	calls := 0
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") ||
			(!strings.Contains(line, "psql_db") && !strings.Contains(line, "psql_super")) {
			continue
		}
		for _, m := range regexp.MustCompile(`\s-f\s+(\S+)`).FindAllStringSubmatch(line, -1) {
			calls++
			if m[1] != "-" {
				t.Errorf("postgres is asked to open a file itself:\n%s", strings.TrimSpace(line))
			}
		}
	}
	if calls < 3 {
		t.Errorf("found %d files given to psql; the schemas, the grants, the hardening and the verification are at least 3 calls", calls)
	}
}
