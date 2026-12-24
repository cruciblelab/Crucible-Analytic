package mail

import (
	"errors"
	"net"
	"net/netip"
	"net/smtp"
	"slices"
	"strings"
)

// authFor picks the way of handing over the password: the first of PLAIN,
// LOGIN and CRAM-MD5 that the server advertises, and nil when it advertises
// none of them.
//
// net/smtp sends whichever it is given, whatever the server said it takes.
// PLAIN went to a server that speaks only LOGIN, which is what Exchange
// offers, and its refusal was shown as a wrong password.
func (c Config) authFor(offered []string) smtp.Auth {
	offers := func(mechanism string) bool {
		return slices.ContainsFunc(offered, func(m string) bool { return strings.EqualFold(m, mechanism) })
	}
	switch {
	case offers("PLAIN"):
		return smtp.PlainAuth("", c.Username, c.Password, c.Host)
	case offers("LOGIN"):
		return &loginAuth{username: c.Username, password: c.Password}
	case offers("CRAM-MD5"):
		return smtp.CRAMMD5Auth(c.Username, c.Password)
	}
	return nil
}

// loginAuth is AUTH LOGIN, which net/smtp does not have: the server asks
// twice, and the answers are the username and then the password.
//
// By position and not by reading the prompt. The draft that describes it
// says "User Name" and "Password", servers write "Username:" as well, and
// some translate it.
type loginAuth struct {
	username, password string
	asked              int
}

func (a *loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	// authenticate has refused already; this is so the type is not unsafe
	// on its own.
	if !server.TLS {
		return "", nil, ErrWouldSendPasswordInClear
	}
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	a.asked++
	switch a.asked {
	case 1:
		return []byte(a.username), nil
	case 2:
		return []byte(a.password), nil
	}
	return nil, errors.New("mail: the server asked for more than a username and a password")
}

// helloName is what the panel calls itself in EHLO: its own address in
// brackets, which is what RFC 5321 (4.1.4) gives a client that has no full
// name, and what mail programs send. net/smtp says "localhost", and a
// server that asks for a full name refuses that.
func helloName(local net.Addr) string {
	ap, err := netip.ParseAddrPort(local.String())
	if err != nil {
		return "localhost"
	}
	addr := ap.Addr().Unmap().WithZone("")
	if addr.Is6() {
		return "[IPv6:" + addr.String() + "]"
	}
	return "[" + addr.String() + "]"
}
