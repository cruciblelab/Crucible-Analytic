package acceptretry

import (
	"bytes"
	"errors"
	"log/slog"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// scripted is a listener whose Accept answers from a list and then blocks
// until it is closed.
type scripted struct {
	net.Listener
	answers []error // nil is a connection
	closed  chan struct{}
}

func (s *scripted) Accept() (net.Conn, error) {
	if len(s.answers) == 0 {
		<-s.closed
		return nil, net.ErrClosed
	}
	err := s.answers[0]
	s.answers = s.answers[1:]
	if err != nil {
		return nil, err
	}
	c, _ := net.Pipe()
	return c, nil
}

func (s *scripted) Close() error { close(s.closed); return nil }

func acceptError(errno syscall.Errno) error {
	return &net.OpError{Op: "accept", Net: "tcp", Err: os.NewSyscallError("accept4", errno)}
}

func newScripted(answers ...error) (*Listener, *bytes.Buffer) {
	var log bytes.Buffer
	l := New(&scripted{answers: answers, closed: make(chan struct{})}, slog.New(slog.NewTextHandler(&log, nil)))
	l.firstWait = time.Microsecond
	return l, &log
}

// A shortage is waited out and said once, however many tries it took.
func TestAShortageIsWaitedOutAndSaidOnce(t *testing.T) {
	for _, errno := range []syscall.Errno{syscall.EMFILE, syscall.ENFILE, syscall.ECONNABORTED, syscall.ENOBUFS} {
		t.Run(errno.Error(), func(t *testing.T) {
			l, log := newScripted(acceptError(errno), acceptError(errno), acceptError(errno), nil)
			if _, err := l.Accept(); err != nil {
				t.Fatalf("Accept gave up: %v", err)
			}
			if n := strings.Count(log.String(), "\n"); n != 1 {
				t.Errorf("%d log lines, want 1:\n%s", n, log)
			}
		})
	}
}

// A machine at its limit alternates: one connection closes, one gets in,
// the next fails. That is one episode and not one per connection, and its
// end is said when it has really ended.
func TestAShortageThatComesAndGoesIsOneEpisode(t *testing.T) {
	var answers []error
	for range 50 {
		answers = append(answers, acceptError(syscall.EMFILE), nil)
	}
	answers = append(answers, nil, acceptError(syscall.EMFILE), nil)
	l, log := newScripted(answers...)
	clock := time.Now()
	l.now = func() time.Time { return clock }

	for range 50 {
		if _, err := l.Accept(); err != nil {
			t.Fatal(err)
		}
		clock = clock.Add(100 * time.Millisecond)
	}
	if n := strings.Count(log.String(), "\n"); n != 1 {
		t.Fatalf("%d log lines while it came and went, want 1:\n%s", n, log)
	}
	clock = clock.Add(time.Minute)
	if _, err := l.Accept(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "accepting connections again") || !strings.Contains(log.String(), "count=50") {
		t.Errorf("the end of the episode was not said:\n%s", log)
	}
	if _, err := l.Accept(); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(log.String(), "cannot accept"); n != 2 {
		t.Errorf("%d episodes were announced, want 2:\n%s", n, log)
	}
}

// What waiting cannot cure is returned at once: a proxy that retried a
// dead socket would be up, healthy to its supervisor, and serve nobody.
func TestASocketThatIsGoneIsNotRetried(t *testing.T) {
	for _, err := range []error{net.ErrClosed, acceptError(syscall.EBADF), acceptError(syscall.EINVAL), errors.New("?")} {
		l, log := newScripted(err)
		if _, got := l.Accept(); !errors.Is(got, err) {
			t.Errorf("Accept = %v, want %v", got, err)
		}
		if log.Len() != 0 {
			t.Errorf("logged %s", log)
		}
	}
}

// A shutdown does not sit out the wait.
func TestClosingEndsTheWait(t *testing.T) {
	l, _ := newScripted(acceptError(syscall.EMFILE))
	l.firstWait, l.maxWait = time.Hour, time.Hour
	done := make(chan error, 1)
	go func() { _, err := l.Accept(); done <- err }()
	time.Sleep(10 * time.Millisecond)
	l.Close()
	select {
	case err := <-done:
		if !errors.Is(err, net.ErrClosed) {
			t.Errorf("Accept = %v, want net.ErrClosed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Accept is still waiting")
	}
}
