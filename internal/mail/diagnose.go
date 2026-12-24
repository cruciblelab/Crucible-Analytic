package mail

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"strings"
	"syscall"
)

// Diagnosis names what went wrong in a way somebody can act on.
//
// The panel turns this into a sentence from its own catalogs; this
// package decides *which* sentence. The split matters: whether a refusal
// means "wrong password" or "your provider turned off SMTP passwords" is
// a question about SMTP, and it belongs beside the code that had the
// conversation. Which words to use for it is a question about the person
// reading, and that belongs in the panel.
type Diagnosis string

const (
	// DiagOK: nothing to say.
	DiagOK Diagnosis = ""
	// DiagUnreachable: TCP never connected. Usually a blocked port -
	// outbound 25 is blocked by most hosting providers, and some block
	// 587 too.
	DiagUnreachable Diagnosis = "ulasilamiyor"
	// DiagWrongPort: connected, and then the conversation failed in the
	// specific way an encryption mismatch fails. Both directions land
	// here: plaintext to a 465 port waits forever for a banner, and TLS
	// to a 587 port reads "220 ..." where a TLS record should be.
	DiagWrongPort Diagnosis = "yanlis_port"
	// DiagTLSFailed: encryption was attempted and the certificate did not
	// verify - self-signed or expired.
	//
	// This one exists because this package never skips verification. A
	// product that did would show a working connection here; this one
	// shows the reason and the fix.
	DiagTLSFailed Diagnosis = "sertifika"
	// DiagWrongName: the certificate is good and belongs to another name.
	// The shared-hosting case: the box says mail.customer.com and the
	// certificate says srv12.provider.com. Trusting an authority, which is
	// the advice for the one above, does not help here.
	DiagWrongName Diagnosis = "sertifika_adi"
	// DiagNoTLS: the connection was not encrypted and credentials were
	// configured, so no AUTH command was issued. Reported as itself
	// rather than as an auth failure, because "wrong password" would be
	// false - the password never left this machine.
	DiagNoTLS Diagnosis = "sifreleme_yok"
	// DiagNeedsOAuth: the server offers only OAuth mechanisms. No
	// password will ever work; the fix is an app password or a tenant
	// setting.
	DiagNeedsOAuth Diagnosis = "oauth_gerekiyor"
	// DiagNoSignIn: the server offers no password mechanism on this
	// port, OAuth or otherwise, so nothing was sent.
	DiagNoSignIn Diagnosis = "parola_istenmiyor"
	// DiagAuthRequired: no credentials are configured and the server wants
	// some. Reply 530, which RFC 4954 gives that one meaning.
	DiagAuthRequired Diagnosis = "kimlik_gerekiyor"
	// DiagBadCredentials: the server rejected the username or password,
	// having offered a mechanism we can speak, over an encrypted link.
	DiagBadCredentials Diagnosis = "kimlik_reddedildi"
	// DiagSenderRefused: authentication worked and the server would not
	// accept this From address. Common when a provider authenticates one
	// mailbox and only allows sending as that mailbox.
	DiagSenderRefused Diagnosis = "gonderen_reddedildi"
	// DiagRecipientRefused: the server would not accept the recipient.
	DiagRecipientRefused Diagnosis = "alici_reddedildi"
	// DiagMessageRejected: sender and recipient were accepted and the
	// message itself was not - a size limit, a spam score, a content
	// filter. The server's own words matter most here, so the panel shows
	// them.
	DiagMessageRejected Diagnosis = "ileti_reddedildi"
	// DiagRefused: a permanent refusal whose step does not say whom it is
	// about. Postfix, unless told otherwise, holds every objection - to
	// the sender, to our name, to relaying - until RCPT; Exim does much
	// the same. Calling those a bad recipient sent people to check an
	// address that was right.
	DiagRefused Diagnosis = "reddedildi"
	// DiagTemporary: a 4xx reply. The server says to try again, at
	// whatever step it says it: greylisting, a login service that is down.
	DiagTemporary Diagnosis = "gecici"
	// DiagDropped: the connection ended in the middle, without a reply.
	DiagDropped Diagnosis = "baglanti_koptu"
	// DiagSlowAuth: no answer to the password in time. Dovecot makes an
	// address that has just tried several wrong passwords wait, up to
	// fifteen seconds and for about a minute, and the right one waits
	// too: on the panel's page the third wrong try and the right one
	// after it both read "the server stopped answering".
	DiagSlowAuth Diagnosis = "giris_gecikti"
	// DiagTimeout: it connected and then stopped answering.
	DiagTimeout Diagnosis = "zaman_asimi"
	// DiagInvalidAddress: an address would not parse, so nothing was
	// attempted. Not a server problem at all, and telling somebody the
	// server refused their recipient when the truth is a typo would send
	// them looking in the wrong place.
	DiagInvalidAddress Diagnosis = "gecersiz_adres"
	// DiagOther: something happened that none of the above describes.
	// The server's own words are shown instead of a guess.
	DiagOther Diagnosis = "diger"
)

// Diagnose reads a probe and names the situation.
//
// Driven by the stage that failed, the *type* of the error and the numbers
// in the reply, never by its text. Reply wording differs between
// implementations and some servers write it in their own language, so a
// diagnosis that reads it is a diagnosis that is right on the servers it
// was written against and wrong elsewhere. The numbers are standard: the
// reply code (RFC 5321) and the enhanced one after it (RFC 3463).
//
// Within a stage, the most specific conclusion wins: a server that only
// offers OAuth is a more useful thing to say than "authentication
// failed", even though both are true and the second is what the library
// reported.
func (p Probe) Diagnose() Diagnosis {
	if p.Err == nil && (p.Authenticated || p.Anonymous || p.Sent) {
		return DiagOK
	}

	// Before anything about the network: this one is decided locally and
	// nothing was ever attempted, so the stage it carries describes which
	// address was wrong rather than how far a connection got.
	if errors.Is(p.Err, ErrInvalidAddress) {
		return DiagInvalidAddress
	}

	if !p.Reached {
		if isTimeout(p.Err) {
			return DiagTimeout
		}
		return DiagUnreachable
	}

	// Then the two the server settles itself, at whatever step.
	switch {
	case p.Stage == StageAuth && p.WantsOAuth():
		// No password can work here, whatever the reply was.
		return DiagNeedsOAuth
	case p.ServerCode >= 400 && p.ServerCode < 500:
		return DiagTemporary
	case p.ServerCode == 530:
		return DiagAuthRequired
	case p.ServerCode == 0 && isDropped(p.Err):
		return DiagDropped
	}

	switch p.Stage {
	case StageTLS:
		// An error at this stage means a handshake was attempted and
		// failed. A server that simply did not offer STARTTLS does not
		// error here; it carries on to StageAuth with TLSOffered false.
		//
		// Reading a plaintext SMTP banner where a TLS record header
		// should be. A typed signal rather than a guess, and the exact
		// signature of implicit TLS aimed at a submission port.
		var recordErr tls.RecordHeaderError
		if errors.As(p.Err, &recordErr) {
			return DiagWrongPort
		}
		var hostname x509.HostnameError
		if errors.As(p.Err, &hostname) {
			return DiagWrongName
		}
		if isCertificateError(p.Err) {
			return DiagTLSFailed
		}

	case StageGreeting:
		if p.ServerCode > 0 {
			return DiagRefused
		}
		// Reached, but the greeting never came. Plain TCP to a port
		// expecting TLS looks exactly like this: the connection opens and
		// then nothing that parses as SMTP arrives, because the server is
		// waiting for a ClientHello that is never coming.
		return DiagWrongPort

	case StageAuth:
		// The two that would otherwise be reported as a wrong password,
		// which they are not: it was never sent.
		if errors.Is(p.Err, ErrWouldSendPasswordInClear) {
			return DiagNoTLS
		}
		if errors.Is(p.Err, ErrNoPasswordAuth) {
			return DiagNoSignIn
		}
		if isTimeout(p.Err) {
			return DiagSlowAuth
		}
		if p.Err != nil {
			return DiagBadCredentials
		}

	case StageSender:
		if p.ServerCode > 0 {
			return DiagSenderRefused
		}

	case StageRecipient:
		if p.ServerCode > 0 {
			return refusedAtRecipient(p.ServerSaid)
		}

	case StageData:
		if p.ServerCode > 0 {
			return DiagMessageRejected
		}
	}

	if isTimeout(p.Err) {
		return DiagTimeout
	}
	if p.Err != nil {
		return DiagOther
	}
	return DiagOK
}

// refusedAtRecipient reads whom a refusal at RCPT is about from its
// enhanced status code, X.1.n for an address and X.2.n for a mailbox. Any
// other code, and a reply without one, does not say.
func refusedAtRecipient(reply string) Diagnosis {
	code, _, _ := strings.Cut(reply, " ")
	switch code {
	case "5.1.7", "5.1.8":
		return DiagSenderRefused
	case "5.1.1", "5.1.2", "5.1.3", "5.1.6", "5.1.10", "5.2.0", "5.2.1", "5.2.2", "5.2.3", "5.2.4":
		return DiagRecipientRefused
	}
	return DiagRefused
}

// isDropped reports that the other end closed the connection rather than
// answer.
func isDropped(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE)
}

func isTimeout(err error) bool {
	if err == nil {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return netErr.Timeout()
	}
	return false
}

// isCertificateError reports whether a TLS failure was about the
// certificate rather than about the transport.
//
// By type, for the same reason as everything else here: the message text
// of x509 errors has changed between Go releases, and a check that reads
// it would quietly stop working on an upgrade.
func isCertificateError(err error) bool {
	var unknownAuthority x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var verification *tls.CertificateVerificationError
	return errors.As(err, &unknownAuthority) ||
		errors.As(err, &invalid) ||
		errors.As(err, &verification)
}

// SuggestedPort is the port to try instead, when the diagnosis is that
// the encryption mode does not match the port.
//
// Returned as a suggestion rather than retried automatically: silently
// reconnecting somewhere else would leave the person with a working
// setup and no idea which port it is on, and the next person to read the
// configuration would find a number that was never typed.
func (c Config) SuggestedPort() (port int, encryption Encryption, ok bool) {
	port = c.Port
	if port == 0 {
		port = DefaultPort(c.Encryption)
	}
	switch port {
	case 587, 25:
		return 465, EncryptionImplicit, true
	case 465:
		return 587, EncryptionSTARTTLS, true
	}
	return 0, "", false
}
