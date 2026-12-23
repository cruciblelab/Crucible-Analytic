package beacon

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/netip"
	"sync"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/settings"
)

// visitorIDBytes is how much of the HMAC output ends up in the stored
// ID. 16 bytes (32 hex characters) leaves collisions unreachable at any
// visitor count a single site will ever have, while keeping the column
// half the width of a full SHA-256.
const visitorIDBytes = 16

// VisitorIDs derives cookieless, non-durable visitor identifiers.
//
// The problem it solves is the one internal/api cannot: an IP is not a
// visitor. Turkish mobile carriers in particular run CGNAT, collapsing
// very many real people behind one address, while dynamic reassignment
// splits one person across several addresses over time. Counting
// DISTINCT ip therefore both under- and over-counts, in ways that
// cannot be corrected at the IP layer at all.
//
// The construction is the one Plausible popularized:
//
//	visitor_id = HMAC(daily_salt, site_id || ip || user_agent)
//
// with the salt drawn at random, held only in memory, and replaced at
// every midnight of the deployment's own time zone (SetZone). Two people
// behind the same CGNAT address running different browsers get different
// IDs; the same person's requests within a day collapse to one ID even
// across pages. Because the salt is never written anywhere and is
// discarded when its day ends, an old ID cannot be re-derived from an IP
// afterwards even by whoever holds the database - which is what keeps
// this out of "durable identifier" territory and is why the beacon needs
// no cookie and therefore no cookie banner.
//
// # Why midnight, and whose
//
// "Daily unique visitors" is counted per calendar day of the panel's
// zone, so that is the day the salt has to live for. It used to live
// twenty-four hours from the moment it was drawn: a process started at
// two in the afternoon changed it at two every afternoon, and everybody
// active on both sides of two was two visitors, every day.
//
// A calendar day and not twenty-four hours also when the clocks change:
// the day that has twenty-five hours has one salt.
//
// The cost, stated plainly: restarting the process draws a new salt in
// the middle of the day, so one visitor is counted twice across that
// restart. The alternative - persisting the salt - would make the IDs
// recoverable from a database backup, which is the property this design
// is spending that accuracy to avoid.
//
// Safe for concurrent use.
type VisitorIDs struct {
	// Now supplies the current time; nil means time.Now. Injectable so
	// tests can cross midnight without waiting for it.
	Now func() time.Time

	mu sync.Mutex
	// zone is whose midnight ends the day; nil is UTC.
	zone    *time.Location
	salt    []byte
	drawnAt time.Time

	// followed is the panel's setting as FollowPanel last saw it; nil
	// before the first.
	followed *string
}

// NewVisitorIDs returns a VisitorIDs with its first salt already drawn,
// so a machine without working randomness is found out at startup.
func NewVisitorIDs() (*VisitorIDs, error) {
	v := &VisitorIDs{}
	if _, err := v.currentSalt(time.Now()); err != nil {
		return nil, err
	}
	return v, nil
}

func (v *VisitorIDs) now() time.Time {
	if v.Now != nil {
		return v.Now()
	}
	return time.Now()
}

// SetZone says whose midnight ends the day.
//
// The salt in use stays if it was drawn on what is today in the new zone
// as well, so changing the zone at noon does not count everybody twice;
// otherwise the next request draws another.
func (v *VisitorIDs) SetZone(zone *time.Location) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.zone = zone
}

// Zone is the zone in force.
func (v *VisitorIDs) Zone() *time.Location {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.zoneLocked()
}

func (v *VisitorIDs) zoneLocked() *time.Location {
	if v.zone == nil {
		return time.UTC
	}
	return v.zone
}

// midnightRace is how far behind the salt a request may be and still use
// it: requests that read the clock on either side of midnight arrive in
// either order. Anything further behind is a clock that was set back.
const midnightRace = time.Minute

// overLocked reports whether the salt's day is over at now, or whether
// there is no salt.
//
// By comparing calendar days rather than by computing when the next one
// starts: some zones change their clocks at midnight, and there the next
// midnight may be a moment that does not exist.
func (v *VisitorIDs) overLocked(now time.Time) bool {
	if v.salt == nil {
		return true
	}
	if behind := v.drawnAt.Sub(now); behind > 0 && behind < midnightRace {
		return false
	}
	zone := v.zoneLocked()
	y1, m1, d1 := v.drawnAt.In(zone).Date()
	y2, m2, d2 := now.In(zone).Date()
	return y1 != y2 || m1 != m2 || d1 != d2
}

// currentSalt returns the salt to use now, drawing one if the day's has
// not been drawn yet. Under the lock from the question to the answer: the
// first requests of a day arrive together, and each drawing its own salt
// would make one person several visitors.
func (v *VisitorIDs) currentSalt(now time.Time) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.overLocked(now) {
		return v.salt, nil
	}
	salt := make([]byte, 32)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("beacon: draw visitor salt: %w", err)
	}
	v.salt, v.drawnAt = salt, now
	return salt, nil
}

// Run forgets each day's salt within a minute of the day ending, until
// ctx is cancelled.
//
// currentSalt replaces it on the first request of the new day; on a site
// nobody visits at night that request may be hours away, and until then
// yesterday's IDs could be tied to addresses by whoever can read this
// process's memory. The disclosure says midnight.
func (v *VisitorIDs) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			v.forgetPast()
		}
	}
}

func (v *VisitorIDs) forgetPast() {
	now := v.now()
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.overLocked(now) {
		v.salt = nil
	}
}

// FollowPanel puts the panel's zone in force. Called with the setting as
// stored each time the settings are read; it acts, and logs, on a change:
// where every day begins is something to find in the log afterwards. A
// name this machine cannot load leaves the zone in force alone.
func (v *VisitorIDs) FollowPanel(stored string, logger *slog.Logger) {
	if v.followed != nil && *v.followed == stored {
		return
	}
	v.followed = &stored
	zone, err := ReportingZone(stored)
	if err != nil {
		logger.Warn("beacon: the panel's timezone cannot be used here; visitors are still counted by the day of the zone in force",
			"err", err, "in_force", v.Zone().String())
		return
	}
	v.SetZone(zone)
	logger.Info("beacon: a visitor is counted once per day of this zone", "zone", zone.String())
}

// ReportingZone is the zone the panel's "panel.timezone" setting names:
// the one its days start in. Empty is settings.DefaultTimezone, as it is
// for a panel whose own file does not say otherwise.
func ReportingZone(stored string) (*time.Location, error) {
	name := stored
	if name == "" {
		name = settings.DefaultTimezone
	}
	if name == "Local" {
		// time.LoadLocation takes it for "wherever this machine is set
		// to". The panel refuses it for the same reason.
		return nil, fmt.Errorf("beacon: timezone %q names no place", name)
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("beacon: timezone %q: %w", name, err)
	}
	return zone, nil
}

// ID derives the visitor identifier for one request.
//
// An error means the system's randomness source failed while drawing,
// which is not something the caller can paper over: the alternative -
// falling back to a fixed or empty salt - would silently turn every ID
// into a plain hash of (site, ip, user agent), i.e. a durable
// cross-day identifier, which is precisely what this type exists to
// prevent. Callers should drop the event instead.
func (v *VisitorIDs) ID(siteID string, ip netip.Addr, userAgent string) (string, error) {
	salt, err := v.currentSalt(v.now())
	if err != nil {
		return "", err
	}

	mac := hmac.New(sha256.New, salt)
	// Length-framed rather than concatenated or separator-joined: with
	// plain concatenation, site "ab" + IP "1.2.3.4" and site "a" +
	// IP "b1.2.3.4" would hash identically. No separator byte can be
	// ruled out of a User-Agent header, so framing is the only way to
	// make the encoding unambiguous rather than merely unlikely to
	// collide.
	for _, field := range []string{siteID, visitorNetwork(ip).String(), userAgent} {
		var length [4]byte
		binary.BigEndian.PutUint32(length[:], uint32(len(field)))
		mac.Write(length[:])
		mac.Write([]byte(field))
	}

	return hex.EncodeToString(mac.Sum(nil)[:visitorIDBytes]), nil
}

// visitorNetwork reduces an address to the unit that identifies a
// subscriber rather than an interface.
//
// IPv4 is used whole. IPv6 is truncated to its /64 prefix, because
// RFC 8981 privacy extensions - on by default in every major OS -
// rotate the low 64 bits regularly, often daily. Hashing the full
// address would therefore split a single IPv6 visitor into a new
// "unique visitor" every time their operating system rotated its
// temporary address, inflating counts on exactly the modern, mobile
// clients a site most cares about. The /64 is the prefix a subscriber
// is delegated, so it stays put while the interface identifier churns.
func visitorNetwork(ip netip.Addr) netip.Addr {
	ip = ip.Unmap()
	if !ip.Is6() {
		return ip
	}
	prefix, err := ip.Prefix(64)
	if err != nil {
		return ip
	}
	return prefix.Addr()
}
