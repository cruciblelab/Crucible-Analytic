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
	srv := httptest.NewServer(s.Handler())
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
	// The half-sent ones reach the handler on the server's own time.
	for deadline := time.Now().Add(3 * time.Second); whole() != http.StatusTooManyRequests; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("a third request was served while two were still arriving, with a limit of two")
		}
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
