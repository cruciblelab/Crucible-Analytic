package fullproxy

import (
	"crypto/tls"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// CertCheckEvery is how often the certificate and key files are looked at
// for a change: two stats a minute, made by the handshake that happens to
// come after the minute is up.
const CertCheckEvery = time.Minute

// certificate is the pair new visitors are shown, kept up with its files.
//
// A certificate from an automatic issuer lasts ninety days and is renewed
// in place, and a collector may run for longer than that. Loaded once at
// startup, the renewed file stays on the disk while every visitor is
// shown the expired one and turned away by their browser.
//
// Checked during a handshake rather than by a goroutine of its own: a
// certificate nobody is asking for does not need to be fresh, and there
// is nothing to stop at shutdown.
type certificate struct {
	certFile, keyFile string
	every             time.Duration
	logger            *slog.Logger

	inUse atomic.Pointer[tls.Certificate]

	// mu is taken with TryLock by handshakes: one looks, the others go on
	// with the pair in use, so a slow disk holds up one visitor at most.
	mu     sync.Mutex
	looked time.Time
	seen   certFiles
}

// certFiles is what the two files looked like; a missing one is nil.
type certFiles [2]os.FileInfo

// same reports whether nothing changed. The file itself is compared
// besides its time and size, because a renewal may only point a symlink
// at another file.
func (a certFiles) same(b certFiles) bool {
	for i := range a {
		if a[i] == nil || b[i] == nil {
			if a[i] != b[i] {
				return false
			}
			continue
		}
		if !os.SameFile(a[i], b[i]) || !a[i].ModTime().Equal(b[i].ModTime()) || a[i].Size() != b[i].Size() {
			return false
		}
	}
	return true
}

func (c *certificate) files() (f certFiles) {
	for i, name := range []string{c.certFile, c.keyFile} {
		if info, err := os.Stat(name); err == nil {
			f[i] = info
		}
	}
	return f
}

// load reads the pair and puts it in use, or leaves what is in use alone.
//
// The files are looked at before they are read: one written to in between
// then differs from what was seen, and is read again at the next look.
func (c *certificate) load() error {
	c.looked, c.seen = time.Now(), c.files()
	pair, err := tls.LoadX509KeyPair(c.certFile, c.keyFile)
	if err != nil {
		return err
	}
	c.inUse.Store(&pair)
	return nil
}

// get is tls.Config.GetCertificate.
func (c *certificate) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	if c.mu.TryLock() {
		defer c.mu.Unlock()
		if time.Since(c.looked) >= c.every {
			c.refresh()
		}
	}
	return c.inUse.Load(), nil
}

// refresh loads the files if they changed since they were last looked at.
//
// A pair that cannot be used is reported once for each change and not at
// each look. The usual reason mends itself: the certificate was written
// and its key is about to be, which is another change.
func (c *certificate) refresh() {
	if c.files().same(c.seen) {
		c.looked = time.Now()
		return
	}
	if err := c.load(); err != nil {
		c.logger.Error("fullproxy: the certificate files changed and cannot be used; the previous certificate is still served",
			"err", err, "file", c.certFile)
		return
	}
	c.logger.Info("fullproxy: the certificate files changed and the new certificate is served",
		"file", c.certFile, "until", c.inUse.Load().Leaf.NotAfter.UTC().Format(time.RFC3339))
}
