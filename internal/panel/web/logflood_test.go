package web

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The access log is written for everybody who can reach the panel, signed
// in or not, and says a path they chose. Neither the number of lines nor
// the length of one may be theirs.
func TestAFloodOfRequestsDoesNotFillTheAccessLog(t *testing.T) {
	var out bytes.Buffer
	s := newTestServer(t)
	s.Logger = slog.New(slog.NewTextHandler(&out, nil))
	h := s.requestLog(http.NotFoundHandler())
	const requests = 3 * accessLinesPerMinute
	for range requests {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/"+strings.Repeat("a", 5000), nil))
	}
	if n := strings.Count(out.String(), "panel request"); n != accessLinesPerMinute {
		t.Errorf("%d lines for %d requests, want %d", n, requests, accessLinesPerMinute)
	}
	if perLine := out.Len() / accessLinesPerMinute; perLine > 600 {
		t.Errorf("%d bytes a line; the path is the client's and has to be cut", perLine)
	}
}

// With the database away every page anybody opens is an ERROR line, the
// sign-in page included.
func TestErrorsAnybodyCanRepeatDoNotFillTheLog(t *testing.T) {
	var out bytes.Buffer
	s := newTestServer(t)
	s.Logger = slog.New(slog.NewTextHandler(&out, nil))
	for range 100 {
		s.logger().Error("panel: count users", "err", "the database is away")
		s.logger().Error("panel: login throttle", "err", "the database is away")
	}
	if n := strings.Count(out.String(), "\n"); n != 10 {
		t.Errorf("%d lines, want the first five of each message", n)
	}
}
