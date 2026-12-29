package serverlist

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/df-mc/go-nethernet"
	"github.com/pion/sdp/v3"
)

// SharedTarget comes exclusively from the live panel list. StartedAt prevents
// a stale button from selecting a different process after port or ID reuse.
type SharedTarget struct {
	ID        string
	Port      int
	StartedAt time.Time
}

const (
	transferTTL = 45 * time.Second
	maxPending  = 512
)

type selection struct {
	session uint64
	target  SharedTarget
	xbox    [32]byte
	expires time.Time
	timer   *time.Timer
}

type sharedRouter struct {
	live    func(SharedTarget) bool
	verify  func(context.Context, []byte) (string, string)
	mu      sync.Mutex
	pending map[[32]byte]*selection
}

func NewSharedGateway(host string, live func(SharedTarget) bool) *JoinGateway {
	g := NewJoinGateway(host, nil, time.Time{})
	g.shared = &sharedRouter{live: live, pending: make(map[[32]byte]*selection),
		verify: func(ctx context.Context, b []byte) (string, string) {
			return verifiedJoinXUID(ctx, b, sharedVerifier.get())
		},
	}
	return g
}

// Reserve one transfer for this NetherNet peer. A matching address, name or
// Xbox account alone is never sufficient. No raw identifiers are retained.
func (g *JoinGateway) reserve(session uint64, addr net.Addr, check signIn, t SharedTarget) bool {
	peer, ok := addr.(*nethernet.Addr)
	if g == nil || g.shared == nil || !ok || peer == nil || t.ID == "" || t.Port < 1 || t.Port > 65535 ||
		t.StartedAt.IsZero() || !g.shared.live(t) {
		return false
	}
	if _, err := strconv.ParseUint(peer.NetworkID, 10, 64); err != nil {
		return false
	}
	k := g.digest("network", peer.NetworkID)
	p := &selection{session: session, target: t, expires: time.Now().Add(transferTTL)}
	if check.Verified {
		if check.XUID == "" {
			return false
		}
		p.xbox = g.digest("xbox", check.XUID)
	}
	s := g.shared
	s.mu.Lock()
	defer s.mu.Unlock()
	if old := s.pending[k]; old != nil {
		if old.xbox != p.xbox && old.expires.After(time.Now()) {
			return false
		}
		old.timer.Stop()
	} else if len(s.pending) >= maxPending {
		return false
	}
	s.pending[k] = p
	p.timer = time.AfterFunc(transferTTL, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.pending[k] == p {
			delete(s.pending, k)
		}
	})
	slog.Info("shared join selection", "session", session, "server", t.ID, "port", t.Port, "verified", check.Verified)
	return true
}

// claim returns (0,0) for a first visit (open the native menu), a local
// BDS port for a transfer, or an HTTP error. Don't lock across verification:
// an unrelated player must not wait for a key refresh.
func (g *JoinGateway) claim(ctx context.Context, id string, body []byte) (port, status int) {
	s := g.shared
	k := g.digest("network", id)
	s.mu.Lock()
	p := s.pending[k]
	s.mu.Unlock()
	if p == nil {
		return 0, 0
	}
	if p.xbox != [32]byte{} {
		select {
		case g.busy <- struct{}{}:
			defer func() { <-g.busy }()
		default:
			return 0, http.StatusServiceUnavailable
		}
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		xid, reason := s.verify(ctx, body)
		if reason != "verified" || g.digest("xbox", xid) != p.xbox {
			slog.Warn("shared join identity mismatch", "session", p.session, "offer", reason)
			return 0, http.StatusForbidden
		}
	} else {
		// For a LAN session without a verified XUID, NetworkID is a routing
		// hint only. The destination still authenticates the player itself.
		var raw sdp.SessionDescription
		if raw.Unmarshal(body) != nil {
			return 0, http.StatusBadRequest
		}
		desc, err := nethernet.ParseDescription(&raw)
		if err != nil || len(desc.DTLS.Fingerprints) == 0 {
			return 0, http.StatusBadRequest
		}
	}
	s.mu.Lock()
	if s.pending[k] != p {
		s.mu.Unlock()
		return 0, http.StatusConflict
	}
	delete(s.pending, k)
	p.timer.Stop()
	s.mu.Unlock()
	if !p.expires.After(time.Now()) || !s.live(p.target) {
		slog.Warn("shared join selection expired or server changed", "session", p.session, "server", p.target.ID)
		return 0, http.StatusGone
	}
	slog.Info("shared join transfer", "session", p.session, "server", p.target.ID, "port", p.target.Port)
	return p.target.Port, 0
}
