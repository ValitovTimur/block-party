package serverlist

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/df-mc/go-nethernet"
	"github.com/pion/sdp/v3"
)

// JoinGateway serves either the original fixed destination or the shared
// menu. Only the manager can supply destinations.
type JoinGateway struct {
	shared    *sharedRouter
	host      string
	port      func() int
	until     time.Time
	transport *http.Transport
	key       [32]byte
	busy      chan struct{}
	mu        sync.Mutex
	picks     []joinPick
}

type joinPick struct {
	session       uint64
	at            time.Time
	network, xbox [32]byte
}

func NewJoinGateway(host string, port func() int, until time.Time) *JoinGateway {
	g := &JoinGateway{host: host, port: port, until: until, busy: make(chan struct{}, 4),
		transport: &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: 20 * time.Second}}
	rand.Read(g.key[:])
	return g
}

func (g *JoinGateway) digest(kind, value string) (out [32]byte) {
	if value != "" {
		mac := hmac.New(sha256.New, g.key[:])
		mac.Write([]byte(kind))
		mac.Write([]byte{0})
		mac.Write([]byte(value))
		mac.Sum(out[:0])
	}
	return out
}

const pickLifetime = 90 * time.Second

func (g *JoinGateway) pick(session uint64, addr net.Addr, check signIn, host string, port int) {
	if g.shared != nil || !time.Now().Before(g.until) || !strings.EqualFold(host, g.host) || port != g.port() {
		return
	}
	p := joinPick{session: session, at: time.Now()}
	if peer, ok := addr.(*nethernet.Addr); ok {
		p.network = g.digest("network", peer.NetworkID)
	}
	if check.Verified {
		p.xbox = g.digest("xbox", check.XUID)
	}
	g.mu.Lock()
	if len(g.picks) >= 16 {
		g.picks = g.picks[1:]
	}
	g.picks = append(g.picks, p)
	g.mu.Unlock()
	time.AfterFunc(pickLifetime, func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		for i, old := range g.picks {
			if old.session == session {
				g.picks = append(g.picks[:i], g.picks[i+1:]...)
				break
			}
		}
	})
	slog.Info("join probe pick", "session", session, "networkPresent", p.network != [32]byte{}, "xboxVerified", p.xbox != [32]byte{})
}

func (g *JoinGateway) wrap(menu http.Handler) http.Handler {
	return g.wrapMenu(menu, menu)
}

func (g *JoinGateway) wrapMenu(otherHosts, menu http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if !strings.EqualFold(host, g.host) {
			otherHosts.ServeHTTP(w, r)
			return
		}
		id, post := strings.CutPrefix(r.URL.Path, "/v1/join/")
		switch {
		case r.URL.Path == "/v1/join":
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
		case post && id != "" && id != "." && id != ".." && !strings.Contains(id, "/"):
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		var body []byte
		if post {
			_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(10 * time.Second))
			b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
			if err != nil {
				var tooLarge *http.MaxBytesError
				if errors.As(err, &tooLarge) {
					w.WriteHeader(http.StatusRequestEntityTooLarge)
				} else {
					w.WriteHeader(http.StatusBadRequest)
				}
				return
			}
			body = b
			_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
		}
		var port int
		if g.shared != nil {
			if post {
				if _, err := strconv.ParseUint(id, 10, 64); err != nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				p, status := g.claim(ctx, id, body)
				if status != 0 {
					w.WriteHeader(status)
					return
				}
				port = p
			}
			if port == 0 {
				r.Body = io.NopCloser(bytes.NewReader(body))
				menu.ServeHTTP(w, r)
				return
			}
		} else {
			port = g.port()
			if post {
				g.observe(id, body)
			}
		}
		if port < 1 || port > 65535 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		// Build a fresh request, including neither panel credentials nor
		// forwarded headers. Do not follow redirects or use environment proxies.
		dst := "http://127.0.0.1:" + strconv.Itoa(port) + r.URL.EscapedPath()
		req, err := http.NewRequestWithContext(ctx, r.Method, dst, bytes.NewReader(body))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		req.Host = g.host
		for _, name := range []string{"Content-Type", "Accept", "User-Agent"} {
			if v := r.Header.Get(name); v != "" {
				req.Header.Set(name, v)
			}
		}
		resp, err := g.transport.RoundTrip(req)
		if err != nil {
			slog.Warn("Bedrock join upstream unavailable", "port", port)
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		if g.shared != nil {
			slog.Info("shared join upstream", "port", port, "status", resp.StatusCode)
		} else if time.Now().Before(g.until) {
			slog.Info("join probe upstream", "method", r.Method, "port", port, "status", resp.StatusCode)
		}
		if ct := resp.Header.Get("Content-Type"); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	})
}

func compareID(a, b [32]byte) string {
	if a == [32]byte{} || b == [32]byte{} {
		return "unknown"
	}
	if a == b {
		return "match"
	}
	return "different"
}

// Only compare against recent choices. Never infer a player from timing, a
// display name or a shared IP. Verification cannot block or change a join.
func (g *JoinGateway) observe(id string, body []byte) {
	now := time.Now()
	if !now.Before(g.until) {
		return
	}
	g.mu.Lock()
	var picks []joinPick
	for _, p := range g.picks {
		if now.Sub(p.at) < pickLifetime {
			picks = append(picks, p)
		}
	}
	g.mu.Unlock()
	if len(picks) == 0 {
		return
	}
	select {
	case g.busy <- struct{}{}:
	default:
		return
	}
	network := g.digest("network", id)
	go func() {
		defer func() { <-g.busy }()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		xuid, reason := verifiedJoinXUID(ctx, body, sharedVerifier.get())
		xbox := g.digest("xbox", xuid)
		for _, p := range picks {
			slog.Info("join probe comparison", "session", p.session, "delayMS", now.Sub(p.at).Milliseconds(),
				"network", compareID(p.network, network), "xbox", compareID(p.xbox, xbox), "offer", reason)
		}
	}()
}

// This check is independent of the menu's login cache. No claims are used
// unless both the Microsoft token and the signed offer fingerprints verify.
func verifiedJoinXUID(ctx context.Context, body []byte, v *oidc.IDTokenVerifier) (string, string) {
	if !bytes.Contains(body, []byte("a=identity:")) {
		return "", "no-identity"
	}
	var raw sdp.SessionDescription
	if raw.Unmarshal(body) != nil {
		return "", "invalid-sdp"
	}
	desc, err := nethernet.ParseDescription(&raw)
	if err != nil || desc.Identity == nil || !desc.Identity.Valid() {
		return "", "invalid-offer"
	}
	if v == nil {
		return "", "verifier-unavailable"
	}
	token, err := v.Verify(ctx, desc.Identity.Assertion.Token)
	if err != nil {
		return "", "unverified-token"
	}
	var claims struct {
		XUID string `json:"xid"`
	}
	if token.Claims(&claims) != nil || claims.XUID == "" {
		return "", "missing-xuid"
	}
	key, err := desc.Identity.PublicKey(false)
	if err != nil || key == nil || len(desc.DTLS.Fingerprints) == 0 || desc.Identity.Verify(desc, key) != nil {
		return "", "unverified-offer"
	}
	return claims.XUID, "verified"
}
