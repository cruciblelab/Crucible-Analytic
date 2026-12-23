// Package acceptretry keeps a listener listening through a shortage.
//
// accept(2) fails for two different reasons. The socket may be gone, and
// then there is nothing left to serve. Or the machine may be short of
// something for a moment - file descriptors, socket memory - and then the
// socket is as good as it was and the next call may succeed. Both proxies
// stand in front of the customer's website, so treating the second as the
// first takes the site down for a condition that passes by itself:
// measured with 64 descriptors, 60 idle connections ended the passthrough
// proxy for good.
package acceptretry

import (
	"errors"
	"log/slog"
	"net"
	"sync"
	"syscall"
	"time"
)

const (
	firstWait = 5 * time.Millisecond
	maxWait   = time.Second
	// quiet is how long accept must have gone without failing before the
	// shortage counts as over. A machine at its limit accepts one
	// connection for each that closes, so ending the episode at the first
	// success would write two lines per connection.
	quiet = 10 * time.Second
)

// Listener is a net.Listener whose Accept waits a shortage out.
type Listener struct {
	net.Listener
	logger *slog.Logger

	closing   sync.Once
	closed    chan struct{}
	now       func() time.Time
	firstWait time.Duration
	maxWait   time.Duration

	// The rest belongs to Accept, which one goroutine calls.
	wait     time.Duration
	failures int
	began    time.Time
	last     time.Time
}

// New wraps ln. logger is told once when an episode starts and once when
// it is over.
func New(ln net.Listener, logger *slog.Logger) *Listener {
	return &Listener{Listener: ln, logger: logger, closed: make(chan struct{}),
		now: time.Now, firstWait: firstWait, maxWait: maxWait}
}

// Accept returns the next connection, or an error that waiting will not
// cure.
func (l *Listener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err == nil {
			l.wait = 0
			l.over()
			return conn, nil
		}
		if !passes(err) {
			return nil, err
		}
		l.failed(err)
		l.wait = min(max(l.wait*2, l.firstWait), l.maxWait)
		select {
		case <-time.After(l.wait):
		case <-l.closed:
			return nil, net.ErrClosed
		}
	}
}

// Close closes the listener and ends a wait in progress.
func (l *Listener) Close() error {
	l.closing.Do(func() { close(l.closed) })
	return l.Listener.Close()
}

func (l *Listener) failed(err error) {
	now := l.now()
	if l.failures > 0 && now.Sub(l.last) >= quiet {
		l.over()
	}
	if l.failures == 0 {
		l.began = now
		l.logger.Error("cannot accept new connections, retrying until it passes; "+
			"visitors are waiting outside meanwhile", "err", err)
	}
	l.failures++
	l.last = now
}

// over ends the episode if accept has been quiet long enough.
func (l *Listener) over() {
	if l.failures == 0 || l.now().Sub(l.last) < quiet {
		return
	}
	l.logger.Info("accepting connections again",
		"count", l.failures, "took", l.last.Sub(l.began).Round(time.Millisecond))
	l.failures = 0
}

// passes reports whether an accept error says something about this moment
// rather than about the socket.
//
// Descriptors (EMFILE, ENFILE) and memory (ENOBUFS, ENOMEM) come back when
// something else lets go of them. The rest belong to the one connection
// that was being accepted: Linux hands a new socket's pending network
// error to accept, a firewall may refuse the handover (EPERM), and
// accept(2) asks for all of them to be treated as "try again". Anything
// not named here, a closed or invalid socket first of all, is returned:
// retrying those would be a process that looks alive and serves nobody.
func passes(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	switch errno {
	case syscall.EMFILE, syscall.ENFILE, syscall.ENOBUFS, syscall.ENOMEM,
		syscall.EINTR, syscall.EAGAIN, syscall.ECONNABORTED, syscall.ECONNRESET, syscall.EPERM,
		syscall.EPROTO, syscall.ENOPROTOOPT, syscall.EOPNOTSUPP, syscall.ETIMEDOUT,
		syscall.ENETDOWN, syscall.ENETUNREACH, syscall.EHOSTDOWN, syscall.EHOSTUNREACH:
		return true
	}
	return false
}
