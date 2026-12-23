// Package fullproxy implements the TLS-terminating "full mode" operating
// mode: unlike internal/proxy's content-blind passthrough, it decrypts
// client TLS connections with a real certificate/key and reverse-proxies
// HTTP to the backend via net/http, in exchange for real per-request
// visibility (HTTP/1.1 keep-alive and HTTP/2 multiplexing are both
// resolved into individual requests by net/http itself - no custom
// request-boundary detection needed) and a foundation later phases (e.g.
// path-scanning detection) can build on.
//
// It still fingerprints every connection via JA4, reusing
// ja4.ParseClientHelloFromRecords/Fingerprint unchanged: the ClientHello
// bytes are captured by snooping the raw connection (see snoop.go) before
// crypto/tls consumes them, since tls.ClientHelloInfo itself only exposes
// a parsed subset of fields, not the raw bytes JA4 needs. This guarantees
// full mode's JA4 output is computed by the exact same, already-validated
// code path as passthrough mode's, not a second parallel implementation.
package fullproxy

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/acceptretry"
	"github.com/cruciblelab/crucible-analytic/internal/asnlookup"
	"github.com/cruciblelab/crucible-analytic/internal/ja4"
	"github.com/cruciblelab/crucible-analytic/internal/limiter"
	"github.com/cruciblelab/crucible-analytic/internal/logging"
	"github.com/cruciblelab/crucible-analytic/internal/ratestore"
	"github.com/cruciblelab/crucible-analytic/internal/verdict"
)

// Resolver resolves an IP to country/ASN info for GeoBlocklist checks.
// *asnlookup.Resolver implements this; a narrow interface (rather than a
// direct dependency on *asnlookup.Resolver) so tests can substitute a
// fake instead of needing real loaded range tables - the same reasoning
// behind storage.GeoResolver and proxy.Resolver.
type Resolver interface {
	Resolve(ip netip.Addr) asnlookup.Result
}

// Server is a TLS-terminating HTTP reverse proxy fronting a single
// plaintext HTTP backend.
type Server struct {
	ListenAddr string
	// BackendAddr is a plain host:port; requests are proxied to it over
	// plaintext HTTP (the standard "TLS terminates at the edge" setup -
	// an HTTPS backend isn't supported yet).
	BackendAddr string
	// CertFile and KeyFile are the backend's real TLS certificate/key,
	// used to terminate client connections. Read again when they change -
	// see certificate.
	CertFile string
	KeyFile  string
	Store    ratestore.RateStore
	// Limiter bounds total concurrent requests/requests-per-second across
	// all IPs, admitted once per HTTP request (not per connection - see
	// limiter.Limiter.Admit's doc comment for why full mode differs from
	// passthrough here). Nil means unlimited (mainly for tests that don't
	// care about this dimension) - production wiring in cmd/collector
	// always sets a real one, even if its own limits are effectively
	// unbounded.
	Limiter *limiter.Limiter
	// GeoBlocklist and Resolver together gate requests by country/ASN,
	// checked before Limiter and independent of it - see geoBlocked. Both
	// nil (the default - asn_lookup disabled, or enabled with no
	// blocklist entries) skips the check entirely, including the
	// Resolve() call, so this costs nothing extra on the request path
	// unless blocking is actually configured.
	GeoBlocklist *limiter.GeoBlocklist
	Resolver     Resolver
	// DialTimeout bounds connecting to the backend. Defaults to 10s if <= 0.
	DialTimeout time.Duration
	// ReadHeaderTimeout bounds how long a client may take to send its TLS
	// ClientHello and then its request headers. Defaults to
	// defaultReadHeaderTimeout if <= 0. This is the slowloris bound - see
	// the http.Server construction in Serve for why it is set here and why
	// ReadTimeout/WriteTimeout deliberately are not.
	ReadHeaderTimeout time.Duration
	// IdleTimeout bounds how long an established keep-alive connection may
	// sit with no request in flight. Defaults to defaultIdleTimeout if <= 0.
	IdleTimeout time.Duration
	Logger      *slog.Logger

	// VerdictKey and IdentityScore sign the collector's opinion of each
	// forwarded POST onto it, for the beacon behind the site (W2,
	// internal/verdict). IdentityScore is the flusher's in production, so
	// the signed score and the stored components are one rule. It takes no
	// rate: an address's request rate grows with the people behind it and
	// the files their pages load, and signed onto events it dropped an
	// office's page views from the dashboard (scoring.Result.Identity).
	// Either nil writes no verdict - but
	// a header of that name the visitor sent is removed regardless: the
	// one guarantee the beacon gets from a collector in front of it is
	// that whatever arrives under that name, the collector wrote.
	VerdictKey    []byte
	IdentityScore func(ip netip.Addr, ja4 string) int

	// shutdownGrace is ShutdownGrace unless a test set it: a test cannot
	// spend ten real seconds proving that ten seconds are given.
	shutdownGrace time.Duration
	// certCheckEvery is CertCheckEvery unless a test set it.
	certCheckEvery time.Duration

	// lines bounds the log lines a connection or a request can cause.
	lines logging.Bounded
}

// Timeout defaults for the front-facing HTTP server. Generous rather than
// tight: the point is to bound the unbounded, not to disconnect slow
// mobile clients on a bad connection.
const (
	defaultReadHeaderTimeout = 20 * time.Second
	defaultIdleTimeout       = 120 * time.Second
)

// orDefault substitutes def for any non-positive d. Not cmp.Or, which
// only replaces exactly zero: a negative duration is a deadline already in
// the past, so it would turn a misconfiguration into a server that closes
// every connection instantly rather than into the documented default.
func orDefault(d, def time.Duration) time.Duration {
	if d <= 0 {
		return def
	}
	return d
}

func (s *Server) logger() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

// connStateKey is the context key recordingHandler uses to retrieve the
// connection's snoopConn (and thus its JA4 fingerprint) for each request.
type connStateKey struct{}

// ShutdownGrace is how long a shutdown waits for requests in flight.
// http.Server.Shutdown closes idle connections at once and waits this long
// for busy ones; the passthrough proxy makes the same promise with
// proxy.DrainTimeout, and a test holds the two together (Z7).
const ShutdownGrace = 10 * time.Second

// ListenAndServe binds ListenAddr and serves until ctx is cancelled or a
// fatal error occurs.
func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.ListenAddr)
	if err != nil {
		return fmt.Errorf("fullproxy: listen on %s: %w", s.ListenAddr, err)
	}
	return s.Serve(ctx, ln)
}

// Serve terminates TLS on ln (a plain TCP listener - Serve wraps it with
// TLS itself) and reverse-proxies to BackendAddr until ctx is cancelled,
// returning nil on a clean, ctx-triggered shutdown - the same contract as
// proxy.Server.Serve, so main.go can dispatch to either mode uniformly.
// Split out from ListenAndServe so tests can serve on an ephemeral (":0")
// listener and still learn the bound address.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	cert := &certificate{certFile: s.CertFile, keyFile: s.KeyFile,
		every: orDefault(s.certCheckEvery, CertCheckEvery), logger: s.logger()}
	if err := cert.load(); err != nil {
		return fmt.Errorf("fullproxy: load TLS cert/key: %w", err)
	}

	dialTimeout := s.DialTimeout
	if dialTimeout <= 0 {
		dialTimeout = 10 * time.Second
	}
	backendURL := &url.URL{Scheme: "http", Host: s.BackendAddr}
	reverseProxy := &httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) { s.rewrite(pr, backendURL) }}
	reverseProxy.Transport = &http.Transport{
		DialContext: (&net.Dialer{Timeout: dialTimeout}).DialContext,
		// The zero-value/default Transport caps at 2 idle connections per
		// host (http.DefaultMaxIdleConnsPerHost) - fronting a single
		// backend host, that's nowhere near enough under concurrent load
		// and is a well-known cause of high CPU/low throughput in Go
		// reverse proxies (constant redial instead of connection reuse).
		MaxIdleConns:        200,
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout:     90 * time.Second,
	}
	reverseProxy.ErrorLog = s.lines.HTTPErrorLog(s.logger(), slog.LevelWarn)

	tlsConfig := &tls.Config{
		GetCertificate: cert.get,
		// http.Server's own auto-HTTP/2 setup (triggered from Serve, since
		// we never set httpServer.TLSConfig below) only prepares it to
		// *route* an already-negotiated "h2" connection - it does not add
		// "h2" to this Config's own ALPN offer, since this Config is ours,
		// built and passed to tls.NewListener independently. Without
		// listing it here explicitly, the real TLS handshake would never
		// offer h2 to clients at all, regardless of that other mechanism.
		NextProtos: []string{"h2", "http/1.1"},
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			s.captureFingerprint(hello)
			return nil, nil // fall back to the base Config (GetCertificate above) unmodified
		},
	}
	tlsLn := tls.NewListener(&snoopListener{Listener: acceptretry.New(ln, s.logger())}, tlsConfig)

	// Why only two of the four timeouts.
	//
	// ReadHeaderTimeout and IdleTimeout bound things that are purely the
	// client's choice: how long it takes to say what it wants, and how long
	// it sits idle afterwards. Neither has a legitimate reason to be
	// unbounded, and leaving them so is a slowloris - a client that opens
	// connections and sends one byte holds a goroutine and a socket each,
	// costing the attacker almost nothing.
	//
	// ReadHeaderTimeout carries extra weight here beyond headers.
	// net/http derives the TLS handshake deadline from the smallest
	// non-zero of ReadHeaderTimeout/ReadTimeout/WriteTimeout
	// (server.go, tlsHandshakeTimeout), and applies none at all when every
	// one of them is zero - which is what this server did before. So an
	// unfinished ClientHello could be held open forever, and each one also
	// pinned up to maxSnoopBytes of capture buffer.
	//
	// ReadTimeout and WriteTimeout are deliberately left unset. Unlike the
	// beacon and the API - which have bounded request and response sizes
	// and can safely cap both - this is a reverse proxy carrying whatever
	// the customer's site serves. A ReadTimeout breaks a large upload and a
	// WriteTimeout breaks a large download or a streaming response, and it
	// breaks them by the size of the file rather than by anything the
	// customer did wrong. Bounding those is the backend's job, since only
	// the backend knows what it serves.
	httpServer := &http.Server{
		Handler:           s.recordingHandler(reverseProxy),
		ConnContext:       connectFingerprintContext,
		ReadHeaderTimeout: orDefault(s.ReadHeaderTimeout, defaultReadHeaderTimeout),
		IdleTimeout:       orDefault(s.IdleTimeout, defaultIdleTimeout),
		// INFO: what lands here is mostly every scanner that speaks
		// something other than TLS to a public port.
		ErrorLog: s.lines.HTTPErrorLog(s.logger(), slog.LevelInfo),
	}

	s.logger().Info("fullproxy listening", "addr", ln.Addr().String(), "backend", backendURL.String())

	serveErrCh := make(chan error, 1)
	go func() { serveErrCh <- httpServer.Serve(tlsLn) }()

	select {
	case err := <-serveErrCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), orDefault(s.shutdownGrace, ShutdownGrace))
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("fullproxy: shutdown: %w", err)
		}
		<-serveErrCh
		return nil
	}
}

// connectFingerprintContext stashes the connection's snoopConn into the
// request context, so recordingHandler can retrieve it for every request
// handled on that connection. It runs once per connection, right after
// Accept and before the TLS handshake - by the time any request is
// actually handled, the handshake (and thus captureFingerprint) has
// necessarily already completed.
func connectFingerprintContext(ctx context.Context, c net.Conn) context.Context {
	tlsConn, ok := c.(*tls.Conn)
	if !ok {
		return ctx
	}
	sc, ok := tlsConn.NetConn().(*snoopConn)
	if !ok {
		return ctx
	}
	return context.WithValue(ctx, connStateKey{}, sc)
}

// captureFingerprint runs inside the TLS handshake, once per connection,
// after crypto/tls has read and parsed the ClientHello. It's best-effort
// like the passthrough proxy's sniffing: a failure here never affects the
// handshake or the connection - hello.Conn.(*snoopConn) not matching, or
// parsing failing, just leaves that connection's fingerprint empty.
func (s *Server) captureFingerprint(hello *tls.ClientHelloInfo) {
	sc, ok := hello.Conn.(*snoopConn)
	if !ok {
		return
	}
	raw := sc.stopCapturing()

	ch, err := ja4.ParseClientHelloFromRecords(raw)
	if err != nil {
		if s.lines.Allow(s.logger(), slog.LevelDebug, logging.CategoryApp, "fullproxy: could not fingerprint ClientHello") {
			s.logger().Debug("fullproxy: could not fingerprint ClientHello", "err", err)
		}
		return
	}
	sc.setFingerprint(ja4.Fingerprint(ch))
}

// recordingHandler admits and records one RateStore request per actual
// HTTP request - not per connection - before forwarding to next. Because
// net/http itself resolves both HTTP/1.1 keep-alive and HTTP/2
// multiplexing into separate handler invocations, this "just works"
// without any custom request framing logic.
//
// The geo-block check runs first, ahead of and independent of Limiter's
// own decision (same reasoning as proxy.Server.handleConn - see
// GeoBlocklist's doc comment): a match is rejected with 403 before ever
// consuming a Limiter concurrency slot, distinct from the 503 the
// existing overload rejection below returns, so the two reasons a
// request was refused stay distinguishable in logs/responses. Limiter
// admission runs next: a rejected request never reaches next (or Store)
// at all, and a degraded one reaches next but skips RecordRequest - the
// same Proceed/Degrade/Reject split proxy.Server applies per connection,
// just at request granularity here since that's the unit HTTP/2
// multiplexing forces on full mode anyway.
func (s *Server) recordingHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sc, _ := r.Context().Value(connStateKey{}).(*snoopConn)
		var remoteIP netip.Addr
		var haveIP bool
		if sc != nil {
			remoteIP, haveIP = ipFromAddr(sc.RemoteAddr())
		}

		if haveIP && s.geoBlocked(remoteIP) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}

		decision, release := s.admit(r.Context())
		if release != nil {
			defer release()
		}
		if decision == limiter.DecisionReject {
			http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
			return
		}

		if decision == limiter.DecisionProceed && haveIP {
			s.Store.RecordRequest(remoteIP, sc.fingerprint(), time.Now())
		}
		next.ServeHTTP(w, r)
	})
}

// rewrite points a request at the backend and writes onto it what this
// proxy concluded about it.
//
// Here and not in recordingHandler, because a visitor can name any header
// in Connection and ReverseProxy then removes it. By the time Rewrite
// runs that has happened, so what is set here arrives; set earlier, the
// verdict of a bot that asked for its removal never did.
func (s *Server) rewrite(pr *httputil.ProxyRequest, backend *url.URL) {
	pr.SetURL(backend)
	// The two things about the request this proxy has no opinion on. The
	// site decides by the Host the visitor asked for, and ReverseProxy
	// hands Rewrite a query with everything it cannot parse taken out -
	// ";" separators, a stray "%" - which some sites do read.
	pr.Out.Host = pr.In.Host
	pr.Out.URL.RawQuery = pr.In.URL.RawQuery

	// The scheme, the host and the address as this proxy saw them; a
	// site behind it has no other way to know the visitor came over HTTPS.
	// ReverseProxy has already dropped what the visitor sent under these
	// names. X-Forwarded-For alone is a chain and keeps what came in, with
	// the peer after it: a proxy in front of this one writes the visitor
	// there, and clientip.Resolver believes it from the right-hand end.
	pr.Out.Header["X-Forwarded-For"] = pr.In.Header["X-Forwarded-For"]
	pr.SetXForwarded()
	pr.Out.Header.Del("X-Real-IP")

	// Whatever the visitor sent under the verdict's name goes, on every
	// request: a header the collector forwards under that name is one it
	// wrote.
	pr.Out.Header.Del(verdict.Header)

	sc, _ := pr.In.Context().Value(connStateKey{}).(*snoopConn)
	if sc == nil {
		return
	}
	remoteIP, ok := ipFromAddr(sc.RemoteAddr())
	if !ok {
		return
	}
	pr.Out.Header.Set("X-Real-IP", remoteIP.String())
	// POST only: the beacon's one ingest route is a POST, and every other
	// request reaches the site's own application, which has no use for
	// it. A degraded request is signed like any other: what is signed does
	// not depend on the store it skipped.
	if pr.In.Method == http.MethodPost && s.VerdictKey != nil && s.IdentityScore != nil {
		score := s.IdentityScore(remoteIP, sc.fingerprint())
		pr.Out.Header.Set(verdict.Header, verdict.Sign(s.VerdictKey, score, time.Now(), remoteIP))
	}
}

// admit consults Limiter, treating a nil Limiter (tests, or a config with
// every dimension explicitly unlimited) as always-proceed. Admitting on
// the request's own context (rather than context.Background()) means a
// client that disconnects while queued under the throttle policy stops
// waiting immediately instead of holding a queue slot for a response
// nobody will read.
func (s *Server) admit(ctx context.Context) (limiter.Decision, func()) {
	if s.Limiter == nil {
		return limiter.DecisionProceed, nil
	}
	return s.Limiter.Admit(ctx)
}

// geoBlocked reports whether remoteIP's country/ASN matches GeoBlocklist.
// Always false when there is no Resolver or nothing is blocked, so
// callers never need to check either themselves.
//
// Active rather than a nil check, since A5.2: the lists can be replaced
// while this server is running, so "is anything blocked" is a question
// per connection rather than one answered at startup. It stays one
// atomic load, which is what keeps a deployment that blocks nothing -
// the default - from paying for a geography lookup on every connection.
func (s *Server) geoBlocked(remoteIP netip.Addr) bool {
	if s.Resolver == nil || !s.GeoBlocklist.Active() {
		return false
	}
	geo := s.Resolver.Resolve(remoteIP)
	return s.GeoBlocklist.Refuses(geo.Country, geo.ASN)
}
