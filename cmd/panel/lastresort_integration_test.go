//go:build integration

package main

import (
	"context"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/argon2id"
	"github.com/cruciblelab/crucible-analytic/internal/panel"
	"github.com/cruciblelab/crucible-analytic/internal/testdb/installed"
)

const devPassword = "sunucudaki-gelistirici-parolasi"

var printedCode = regexp.MustCompile(`\b[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}\b`)

// The two ways back into a deployment from its server, with the real
// binary: a code for an owner who lost everything, and a new owner when
// the old one is gone. Neither without the developer password, and neither
// silently.
func TestTheLastResortAtTheServer(t *testing.T) {
	const name = "ca_panel_soncare"
	db := installed.Database(t, name)
	ctx := context.Background()
	dir := t.TempDir()
	bin := filepath.Join(dir, "panel")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("building the panel: %v\n%s", err, out)
	}
	hash, err := argon2id.Hash(devPassword)
	if err != nil {
		t.Fatal(err)
	}
	config := func(file, passwordHash string) string {
		t.Helper()
		path := filepath.Join(dir, file)
		if err := os.WriteFile(path, []byte(`listen_addr = "127.0.0.1:0"
panel_dsn = "postgres://panel_user:panel_user@127.0.0.1:5432/`+name+`?sslmode=disable"
[developer_gate]
password_hash = "`+passwordHash+`"
[logging]
dir = "`+filepath.Join(dir, "log")+`"
`), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	with, without := config("panel.toml", hash), config("parolasiz.toml", "")
	run := func(conf, password string, args ...string) (string, bool) {
		t.Helper()
		cmd := exec.Command(bin, append([]string{"-config", conf, "-base-url", "https://panel.example.com"}, args...)...)
		cmd.Stdin = strings.NewReader(password)
		out, err := cmd.CombinedOutput()
		return string(out), err == nil
	}
	count := func(sql string) (n int) {
		t.Helper()
		if err := db.QueryRow(ctx, sql).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Nobody has an account: the first owner's link asks for nothing.
	if out, ok := run(without, "", "-owner-link", "sahip@example.com"); !ok || !strings.Contains(out, "https://panel.example.com/sahiplen/") {
		t.Fatalf("the first owner's link:\n%s", out)
	}
	store, err := panel.NewStore(ctx, "postgres://panel_user:panel_user@127.0.0.1:5432/"+name)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	accountHash, err := panel.HashPassword("musterinin-parolasi-2026")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := store.CreateUser(ctx, "sahip@example.com", "Sahip", accountHash, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AddMember(ctx, "dukkan", owner.ID, panel.RoleOwner, panel.Grant{}); err != nil {
		t.Fatal(err)
	}

	// Refused, saying what is wrong, and nothing made.
	for _, c := range []struct {
		name, conf, password string
		args                 []string
		says                 string
	}{
		{"a code, wrong password", with, "yanlis-parola-yanlis", []string{"-recover-account", owner.Email, "-password-stdin"}, "parolası yanlış"},
		{"a code, no password", with, "", []string{"-recover-account", owner.Email, "-password-stdin"}, "parola yazılmadı"},
		{"a code, no terminal to ask at", with, devPassword, []string{"-recover-account", owner.Email}, "-password-stdin"},
		{"a code, no developer password set", without, devPassword, []string{"-recover-account", owner.Email, "-password-stdin"}, "devpass"},
		{"a code for nobody", with, devPassword, []string{"-recover-account", "yok@example.com", "-password-stdin"}, "bu adresle bir hesap yok"},
		{"an owner, wrong password", with, "yanlis-parola-yanlis", []string{"-owner-link", "yeni@example.com", "-password-stdin"}, "parolası yanlış"},
		{"an owner, no developer password set", without, devPassword, []string{"-owner-link", "yeni@example.com", "-password-stdin"}, "devpass"},
		{"an owner who already has an account", with, devPassword, []string{"-owner-link", owner.Email, "-password-stdin"}, "-recover-account"},
	} {
		if out, ok := run(c.conf, c.password, c.args...); ok || !strings.Contains(out, c.says) || printedCode.MatchString(out) || strings.Contains(out, "/sahiplen/") {
			t.Errorf("%s: succeeded = %v, want a refusal saying %q:\n%s", c.name, ok, c.says, out)
		}
	}
	if n := count(`SELECT (SELECT count(*) FROM panel_recovery_codes) + (SELECT count(*) FROM panel_owner_claims)`); n != 1 {
		t.Fatalf("the refusals left %d keys behind, want only the first owner's link", n)
	}

	out, ok := run(with, devPassword+"\n", "-recover-account", " Sahip@Example.com", "-password-stdin")
	code := printedCode.FindString(out)
	if !ok || code == "" || !strings.Contains(out, "https://panel.example.com/giris/kurtarma") || strings.Contains(out, devPassword) {
		t.Fatalf("the owner's code:\n%s", out)
	}
	if _, err := store.UseRecoveryCode(ctx, owner.Email, code, accountHash, true, netip.MustParseAddr("203.0.113.40")); err != nil {
		t.Errorf("the printed code does not open the account: %v", err)
	}
	if out, ok := run(with, devPassword, "-owner-link", "yeni@example.com", "-password-stdin"); !ok || !strings.Contains(out, "/sahiplen/") {
		t.Errorf("the new owner's link:\n%s", out)
	}
	if n := count(`SELECT count(*) FROM panel_audit_log WHERE action IN ('recovery.issued', 'setup.claim_minted') AND actor_label = 'sunucu kabuğu'`); n != 3 {
		t.Errorf("%d records of what was made at the server, want 3", n)
	}
	// Nor in the log tree, which more people read than the terminal.
	_ = filepath.WalkDir(filepath.Join(dir, "log"), func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if text, _ := os.ReadFile(path); strings.Contains(string(text), code) || strings.Contains(string(text), devPassword) {
				t.Errorf("%s holds the code or the password", path)
			}
		}
		return nil
	})
}
