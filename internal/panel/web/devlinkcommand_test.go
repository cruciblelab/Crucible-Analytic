package web

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// TestTheHostHeaderCannotWriteTheCommand.
//
// The waiting page prints a command somebody pastes into a root shell,
// and puts the address the browser used in it. That address is a header:
// anything that is not the shape of a host is left out of the command.
func TestTheHostHeaderCannotWriteTheCommand(t *testing.T) {
	s := &Server{ConfigPath: "/etc/crucible-analytic/panel.toml"}
	for host, base := range map[string]string{
		"panel.example.com":      " -base-url https://panel.example.com",
		"panel.example.com:8443": " -base-url https://panel.example.com:8443",
		"[2001:db8::1]:8443":     " -base-url https://[2001:db8::1]:8443",
		"":                       "",
		"a;reboot":               "",
		"$(reboot)":              "",
		"a b":                    "",
		"-x":                     "",
		"a'b":                    "",
		"a/b":                    "",
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		r.Header.Set("X-Forwarded-Proto", "https")
		got := s.devLinkCommand(r)
		if want := "panel -config /etc/crucible-analytic/panel.toml -dev-link" + base; got != want {
			t.Errorf("Host %q: the page prints %q, want %q", host, got, want)
		}
		if strings.ContainsAny(got, ";$'\"`|&<>()") {
			t.Errorf("Host %q put shell syntax into %q", host, got)
		}
	}
}
