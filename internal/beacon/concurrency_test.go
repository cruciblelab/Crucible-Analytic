package beacon

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/limiter"
)

// The limit is on requests being served, and a request is being served
// while its body is still arriving: that is the one part of it whoever
// sends it can make last. Counted only up to the body, any number of
// half-sent posts passed under a limit of two.
func TestAHalfSentEventHoldsItsPlaceUnderTheConcurrencyLimit(t *testing.T) {
	const body = `{"site":"acme","type":"pageview","url":"/"}`
	sink := &fakeSink{}
	s := newTestServer(t, sink)
	s.Limiter = limiter.New(limiter.Config{MaxConcurrentConnections: 2, Policy: limiter.PolicyFailClosed})
	// A handler that has begun on the body is past the limiter. Asked this
	// way and not by posting until one is refused: such a post takes a place
	// itself, and a half-sent one arriving at that moment was the one refused.
	reading := make(chan struct{}, 2)
	handler := s.Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = &announcedBody{ReadCloser: r.Body, reading: reading}
		handler.ServeHTTP(w, r)
	}))
	defer srv.Close()

	var finish []func() int
	for range 2 {
		r, w := io.Pipe()
		// Before srv.Close, which waits for every request to be answered.
		defer w.Close()
		status := make(chan int, 1)
		go func() {
			resp, err := http.Post(srv.URL+DefaultPathPrefix+"/event", "text/plain", r)
			if err != nil {
				t.Error(err)
				status <- 0
				return
			}
			resp.Body.Close()
			status <- resp.StatusCode
		}()
		if _, err := io.WriteString(w, body[:10]); err != nil {
			t.Fatal(err)
		}
		finish = append(finish, func() int {
			io.WriteString(w, body[10:])
			w.Close()
			return <-status
		})
	}
	whole := func() int {
		return post(t, s, body).Code
	}
	for range 2 {
		select {
		case <-reading:
		case <-time.After(10 * time.Second):
			t.Fatal("a half-sent event never reached the handler's body")
		}
	}
	if got := whole(); got != http.StatusTooManyRequests {
		t.Fatalf("a third request was answered %d while two were still arriving, with a limit of two", got)
	}
	for _, f := range finish {
		if got := f(); got != http.StatusNoContent {
			t.Errorf("a half-sent event that finished was answered %d", got)
		}
	}
	for deadline := time.Now().Add(3 * time.Second); whole() != http.StatusNoContent; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the places were never given back")
		}
	}
}

// announcedBody says when its first read begins.
type announcedBody struct {
	io.ReadCloser
	reading chan<- struct{}
	said    bool
}

func (b *announcedBody) Read(p []byte) (int, error) {
	if !b.said {
		b.said = true
		b.reading <- struct{}{}
	}
	return b.ReadCloser.Read(p)
}
