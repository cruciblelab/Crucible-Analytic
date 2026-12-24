//go:build mailserver

// Mail through a real Postfix, with Dovecot checking the passwords.
//
//	apt-get install postfix dovecot-core
//	go test -c -tags mailserver -o mail.test ./internal/mail/
//	sudo ./mail.test -test.run RealPostfix -test.v
//
// The fake server in server_test.go replies the way this package expects
// a server to. The first run against a real one found six things it could
// not have shown: Postfix says "sender not allowed" when asked about the
// recipient, a server can offer LOGIN and not PLAIN, one can refuse a
// client called "localhost". Everything here runs from a directory of its
// own on ports of its own; the machine's mail setup is not touched.
//
// Root, because Postfix's master will not start as anybody else. It fails
// rather than skips when something is missing: the one job that runs it
// exists for nothing else.
package mail

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"mime"
	"net"
	"net/mail"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	mailboxUser = "panel@dukkan.example"
	mailboxPass = "posta-Şifresi-2026"
)

// The doors of the one server, each a kind of provider somebody has.
var doors = []struct{ name, options string }{
	{"submission", "-o smtpd_tls_security_level=encrypt"},
	{"implicit", "-o smtpd_tls_wrappermode=yes"},
	{"login only", "-o smtpd_tls_security_level=encrypt -o smtpd_sasl_mechanism_filter=login"},
	{"cram only", "-o smtpd_tls_security_level=encrypt -o smtpd_sasl_mechanism_filter=cram-md5"},
	{"no sign-in", "-o smtpd_tls_security_level=encrypt -o smtpd_sasl_auth_enable=no"},
	{"no encryption", "-o smtpd_tls_security_level=none -o smtpd_tls_auth_only=no"},
	{"busy", "-o smtpd_tls_security_level=encrypt -o smtpd_recipient_restrictions=defer"},
}

type realServer struct {
	dir   string
	ports map[string]int
	pool  *x509.CertPool
}

func startPostfix(t *testing.T) *realServer {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Fatal("this suite starts Postfix, which needs root")
	}
	// Not t.TempDir: its parent is closed to the accounts the servers run as.
	dir, err := os.MkdirTemp("", "ca-posta")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &realServer{dir: dir, ports: map[string]int{}, pool: x509.NewCertPool()}

	cert := selfSigned(t)
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	s.pool.AddCert(leaf)
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	// The key first; Postfix turns TLS off for the other order.
	s.write(t, "cert.pem", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}))+
		string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]})))

	s.write(t, "users", mailboxUser+":{PLAIN}"+mailboxPass+"\n")
	s.write(t, "dovecot.conf", fmt.Sprintf(`base_dir = %[1]s/run
state_dir = %[1]s/run
log_path = %[1]s/dovecot.log
protocols =
listen = 127.0.0.1
ssl = no
disable_plaintext_auth = no
auth_mechanisms = plain login cram-md5
passdb {
  driver = passwd-file
  args = %[1]s/users
}
service auth {
  unix_listener %[1]s/queue/private/auth {
    mode = 0660
    user = postfix
    group = postfix
  }
}
`, dir))

	s.write(t, "postfix/main.cf", fmt.Sprintf(`compatibility_level = 3.6
queue_directory = %[1]s/queue
data_directory = %[1]s/data
command_directory = /usr/sbin
daemon_directory = /usr/lib/postfix/sbin
mail_owner = postfix
setgid_group = postdrop
maillog_file = %[1]s/postfix.log
maillog_file_prefixes = %[1]s
myhostname = posta.dukkan.example
mydestination =
alias_maps =
alias_database =
inet_interfaces = 127.0.0.1
inet_protocols = ipv4
virtual_mailbox_domains = dukkan.example
virtual_mailbox_base = %[1]s/mail
virtual_mailbox_maps = texthash:%[1]s/boxes
virtual_uid_maps = static:65534
virtual_gid_maps = static:65534
default_transport = error:no mail leaves this test
smtpd_tls_chain_files = %[1]s/cert.pem
smtpd_sasl_type = dovecot
smtpd_sasl_path = private/auth
smtpd_sasl_auth_enable = yes
smtpd_sasl_security_options = noanonymous
smtpd_tls_auth_only = yes
smtpd_helo_required = yes
smtpd_helo_restrictions = reject_invalid_helo_hostname, reject_non_fqdn_helo_hostname
smtpd_sender_login_maps = texthash:%[1]s/senders
smtpd_sender_restrictions = reject_sender_login_mismatch
smtpd_relay_restrictions = permit_sasl_authenticated, reject
smtpd_recipient_restrictions = permit_sasl_authenticated, reject
`, dir))
	s.write(t, "boxes", "ayse@dukkan.example ayse/\n")
	s.write(t, "senders", mailboxUser+" "+mailboxUser+"\nmudur@dukkan.example mudur@dukkan.example\n")

	var master strings.Builder
	for _, door := range doors {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		s.ports[door.name] = ln.Addr().(*net.TCPAddr).Port
		ln.Close()
		fmt.Fprintf(&master, "127.0.0.1:%d inet n - n - - smtpd %s\n", s.ports[door.name], door.options)
	}
	for _, service := range []string{
		"cleanup unix n - n - 0 cleanup", "qmgr unix n - n 300 1 qmgr", "tlsmgr unix - - n 1000? 1 tlsmgr",
		"rewrite unix - - n - - trivial-rewrite", "bounce unix - - n - 0 bounce", "defer unix - - n - 0 bounce",
		"trace unix - - n - 0 bounce", "error unix - - n - - error", "retry unix - - n - - error",
		"proxymap unix - - n - - proxymap", "virtual unix - n n - - virtual", "anvil unix - - n - 1 anvil",
		"postlog unix-dgram n - n - 1 postlogd",
	} {
		master.WriteString(service + "\n")
	}
	s.write(t, "postfix/master.cf", master.String())

	for _, sub := range []string{"queue", "data", "mail", "run"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s.run(t, "chown", "postfix", filepath.Join(dir, "data"))
	s.run(t, "chown", "65534:65534", filepath.Join(dir, "mail"))
	s.run(t, "postfix", "-c", filepath.Join(dir, "postfix"), "check")
	s.run(t, "dovecot", "-c", filepath.Join(dir, "dovecot.conf"))
	t.Cleanup(func() { s.stopDovecot(t) })
	s.run(t, "postfix", "-c", filepath.Join(dir, "postfix"), "start")
	t.Cleanup(func() {
		s.run(t, "postfix", "-c", filepath.Join(dir, "postfix"), "stop")
		if t.Failed() {
			for _, name := range []string{"postfix.log", "dovecot.log"} {
				text, _ := os.ReadFile(filepath.Join(dir, name))
				t.Logf("%s:\n%s", name, text)
			}
		}
	})
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", s.ports["submission"]))
		if err == nil {
			conn.Close()
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("Postfix is not listening: %v", err)
		}
	}
}

func (s *realServer) stopDovecot(t *testing.T) {
	if _, err := os.Stat(filepath.Join(s.dir, "run", "master.pid")); err == nil {
		s.run(t, "doveadm", "-c", filepath.Join(s.dir, "dovecot.conf"), "stop")
	}
}

func (s *realServer) write(t *testing.T, name, text string) {
	t.Helper()
	path := filepath.Join(s.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// run waits for the command and not for its output: both servers go to the
// background still holding it, and a pipe would be waited on for ever.
func (s *realServer) run(t *testing.T, name string, args ...string) {
	t.Helper()
	out, err := os.CreateTemp(s.dir, "out")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Run(); err != nil {
		said, _ := os.ReadFile(out.Name())
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, said)
	}
}

// inbox waits for the next message in ayse's box and takes it out.
func (s *realServer) inbox(t *testing.T) *mail.Message {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		files, _ := filepath.Glob(filepath.Join(s.dir, "mail", "ayse", "new", "*"))
		if len(files) == 0 {
			continue
		}
		raw, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(files[0]); err != nil {
			t.Fatal(err)
		}
		m, err := mail.ReadMessage(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%v\n%s", err, raw)
		}
		return m
	}
	t.Fatal("nothing arrived")
	return nil
}

func TestMailThroughARealPostfix(t *testing.T) {
	s := startPostfix(t)
	trust := func(pool *x509.CertPool) {
		tlsConfigFor = func(host string) *tls.Config {
			return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, RootCAs: pool}
		}
	}
	previous := tlsConfigFor
	t.Cleanup(func() { tlsConfigFor = previous })
	trust(s.pool)

	account := func(door string) Config {
		c := Config{Host: "127.0.0.1", Port: s.ports[door], Encryption: EncryptionSTARTTLS,
			Username: mailboxUser, Password: mailboxPass, From: mailboxUser,
			FromName: "Dükkân Ölçüm — Çğıöşü",
			// Dovecot answers more slowly after each wrong password.
			Timeout: 30 * time.Second}
		if door == "implicit" {
			c.Encryption = EncryptionImplicit
		}
		return c
	}
	const subject = "Panele davet edildiniz — ığüşöç"
	const link = "https://panel.dukkan.example/katil/AlrMUS7mku-A65dc65JrGb8svbcQSrUcCYpQPU8VDdc"
	invitation := Message{To: "ayse@dukkan.example", Subject: subject, Body: "Merhaba,\n.\nBağlantı aşağıda.\n\n" + link + "\n"}

	for _, door := range []string{"submission", "implicit", "login only", "cram only"} {
		t.Run("arrives through "+door, func(t *testing.T) {
			if p := account(door).Send(invitation); p.Diagnose() != DiagOK || !p.Sent || !p.Authenticated || !p.Encrypted() {
				t.Fatalf("%q, offered %v: %v", p.Diagnose(), p.AuthOffered, p.Err)
			}
			m := s.inbox(t)
			words := new(mime.WordDecoder)
			from, _ := words.DecodeHeader(m.Header.Get("From"))
			got, _ := words.DecodeHeader(m.Header.Get("Subject"))
			body, err := io.ReadAll(m.Body)
			if err != nil {
				t.Fatal(err)
			}
			text := strings.ReplaceAll(string(body), "\r\n", "\n")
			if got != subject || from != "Dükkân Ölçüm — Çğıöşü <"+mailboxUser+">" || strings.TrimSpace(text) != strings.TrimSpace(invitation.Body) {
				t.Errorf("from %q, subject %q, body:\n%s", from, got, text)
			}
		})
	}

	for _, c := range []struct {
		name, door string
		change     func(*Config, *Message)
		want       Diagnosis
	}{
		{"wrong password", "submission", func(c *Config, _ *Message) { c.Password = "yanlis" }, DiagBadCredentials},
		{"wrong password by LOGIN", "login only", func(c *Config, _ *Message) { c.Password = "yanlis" }, DiagBadCredentials},
		// Asked about the recipient, it answers about the sender.
		{"somebody else's address as the sender", "submission", func(c *Config, _ *Message) { c.From = "mudur@dukkan.example" }, DiagRefused},
		{"nobody by that name", "submission", func(_ *Config, m *Message) { m.To = "yok@dukkan.example" }, DiagRecipientRefused},
		{"no sign-in here", "no sign-in", func(*Config, *Message) {}, DiagNoSignIn},
		{"no encryption here", "no encryption", func(*Config, *Message) {}, DiagNoTLS},
		{"try again later", "busy", func(*Config, *Message) {}, DiagTemporary},
		{"TLS from the start on the STARTTLS port", "submission", func(c *Config, _ *Message) { c.Encryption = EncryptionImplicit }, DiagWrongPort},
		{"STARTTLS on the TLS port", "implicit", func(c *Config, _ *Message) { c.Encryption, c.Timeout = EncryptionSTARTTLS, time.Second }, DiagWrongPort},
		{"another name in the certificate", "submission", func(c *Config, _ *Message) { c.Host = "localhost" }, DiagWrongName},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg, m := account(c.door), invitation
			c.change(&cfg, &m)
			if p := cfg.Send(m); p.Diagnose() != c.want || p.Sent {
				t.Errorf("%q, want %q (%d %q, %v)", p.Diagnose(), c.want, p.ServerCode, p.ServerSaid, p.Err)
			}
		})
	}

	t.Run("a certificate nobody vouches for", func(t *testing.T) {
		trust(x509.NewCertPool())
		defer trust(s.pool)
		if p := account("submission").Probe(); p.Diagnose() != DiagTLSFailed || p.Authenticated {
			t.Errorf("%q, want %q: %v", p.Diagnose(), DiagTLSFailed, p.Err)
		}
	})

	// Last, because it takes the login service away from every door.
	t.Run("the login service is down", func(t *testing.T) {
		s.stopDovecot(t)
		s.run(t, "postfix", "-c", filepath.Join(s.dir, "postfix"), "reload")
		time.Sleep(time.Second)
		if p := account("submission").Probe(); p.Diagnose() != DiagDropped && p.Diagnose() != DiagTemporary {
			t.Errorf("%q (%d %q): %v", p.Diagnose(), p.ServerCode, p.ServerSaid, p.Err)
		}
	})
}
