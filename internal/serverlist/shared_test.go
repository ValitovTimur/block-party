package serverlist

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/df-mc/go-nethernet"
	"github.com/pion/webrtc/v4"
)

func sharedFixture(live func(SharedTarget) bool) *JoinGateway {
	g := NewSharedGateway("mc.example.org", live)
	// Token, issuer and offer verification have their own signed-offer test.
	g.shared.verify = func(_ context.Context, b []byte) (string, string) { return string(b), "verified" }
	return g
}

func TestSharedMenuTwoWorlds(t *testing.T) {
	var count atomic.Int32
	world := func(name string) SharedTarget {
		b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			count.Add(1)
			if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Forwarded-For") != "" || r.URL.RawQuery != "" {
				t.Error("proxy leaked headers or query")
			}
			io.WriteString(w, name)
		}))
		t.Cleanup(b.Close)
		return SharedTarget{ID: name, Port: b.Listener.Addr().(*net.TCPAddr).Port, StartedAt: time.Now()}
	}
	a, b := world("survival"), world("creative")
	g := sharedFixture(func(v SharedTarget) bool { return v == a || v == b })
	h := g.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		io.WriteString(w, "menu"+string(raw))
	}))
	request := func(method, path, body string, want int, out string) {
		r := httptest.NewRequest(method, "http://"+g.host+":443"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "private")
		r.Header.Set("X-Forwarded-For", "192.0.2.1")
		r.Header.Set("Cookie", "private")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || w.Body.String() != out {
			t.Errorf("%s %s: %d %q expected %d %q", method, path, w.Code, w.Body.String(), want, out)
		}
	}
	choose := func(k string, target SharedTarget) {
		entry := panelTarget(PanelServer{Name: target.ID, Port: target.Port, Running: true, Shared: target, HTTPSHost: g.host, OutsideHTTPSHost: g.host, HTTPSPort: 443}, "home", true)
		if entry.Address != g.host || entry.NetherNetPort != 443 || !g.reserve(1, &nethernet.Addr{NetworkID: k}, signIn{Verified: true, XUID: "x" + k}, entry.shared) {
			t.Fatal("menu did not map managed entry")
		}
	}
	request("POST", "/v1/join/123", "first", 200, "menufirst")
	choose("123", a)
	choose("456", b)
	request("GET", "/v1/join", "", 200, "menu")
	request("HEAD", "/v1/join", "", 200, "menu")
	request("POST", "/v1/join/123", "x456", 403, "")
	request("POST", "/v1/join/789", "x456", 200, "menux456")
	request("POST", "/v1/join/bad", "", 400, "")
	request("POST", "/v1/join/123/extra", "", 404, "404 page not found\n")
	request("POST", "/v1/join/123", strings.Repeat("a", 1<<20+1), 413, "")
	var wg sync.WaitGroup
	wg.Go(func() { request("POST", "/v1/join/456", "x456", 200, "creative") })
	wg.Go(func() { request("POST", "/v1/join/123?port=1", "x123", 200, "survival") })
	wg.Wait()
	request("POST", "/v1/join/123", "x123", 200, "menux123")
	choose("123", a)
	choose("123", b)
	request("POST", "/v1/join/123", "x123", 200, "creative")
	if count.Load() != 3 {
		t.Error("unexpected number of upstream transfers")
	}
}

func TestSharedLifecycle(t *testing.T) {
	live := SharedTarget{ID: "first", Port: 19134, StartedAt: time.Now()}
	g := sharedFixture(func(v SharedTarget) bool { return live == v })
	addr := &nethernet.Addr{NetworkID: "123"}
	check := signIn{Verified: true, XUID: "yes"}
	if g.reserve(1, addr, check, SharedTarget{}) || g.reserve(1, &net.TCPAddr{}, check, live) {
		t.Fatal("unmanaged transfer")
	}
	for _, cause := range []string{"stopped", "replaced", "restarted", "expired"} {
		original := live
		if !g.reserve(1, addr, check, live) || g.reserve(2, addr, signIn{}, live) {
			t.Fatal("missing or stolen reservation")
		}
		switch cause {
		case "stopped":
			live = SharedTarget{}
		case "replaced":
			live.ID = "second"
		case "restarted":
			live.StartedAt = live.StartedAt.Add(time.Second)
		case "expired":
			g.shared.mu.Lock()
			g.shared.pending[g.digest("network", "123")].expires = time.Now().Add(-time.Second)
			g.shared.mu.Unlock()
		}
		if port, status := g.claim(context.Background(), "123", []byte("yes")); port != 0 || status != 410 {
			t.Errorf("used stale selection: %s", cause)
		}
		if live != original && g.reserve(3, addr, check, original) {
			t.Error("stale button accepted")
		}
		live = original
	}
}

func TestSharedSingleUseConcurrent(t *testing.T) {
	v := SharedTarget{ID: "a", Port: 19134, StartedAt: time.Now()}
	g := sharedFixture(func(SharedTarget) bool { return true })
	if !g.reserve(1, &nethernet.Addr{NetworkID: "123"}, signIn{Verified: true, XUID: "yes"}, v) {
		t.Fatal("not reserved")
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			if port, _ := g.claim(context.Background(), "123", []byte("yes")); port == v.Port {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("%d transfers", wins.Load())
	}
}

func TestSharedUnverifiedLAN(t *testing.T) {
	v := SharedTarget{ID: "a", Port: 19136, StartedAt: time.Now()}
	g := sharedFixture(func(SharedTarget) bool { return true })
	if !g.reserve(1, &nethernet.Addr{NetworkID: "234"}, signIn{XUID: "ignored"}, v) {
		t.Fatal("not reserved")
	}
	if port, status := g.claim(context.Background(), "234", []byte("bad")); port != 0 || status != 400 {
		t.Fatal("consumed malformed offer")
	}
	desc := nethernet.Description{
		ICE:  webrtc.ICEParameters{UsernameFragment: "abcd", Password: "abcdefghijklmnopqrstuvwxyz"},
		DTLS: webrtc.DTLSParameters{Role: webrtc.DTLSRoleAuto, Fingerprints: []webrtc.DTLSFingerprint{{Algorithm: "sha-256", Value: strings.Repeat("AB:", 31) + "AB"}}},
	}
	body, err := desc.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if port, status := g.claim(context.Background(), "234", body); port != v.Port || status != 0 {
		t.Fatal("LAN transfer failed", port, status)
	}
	for i := range maxPending {
		if !g.reserve(uint64(i), &nethernet.Addr{NetworkID: strconv.Itoa(i)}, signIn{}, v) {
			t.Fatal("full early")
		}
	}
	if g.reserve(maxPending, &nethernet.Addr{NetworkID: "9999"}, signIn{}, v) {
		t.Fatal("capacity exceeded")
	}
	g.shared.mu.Lock()
	for _, p := range g.shared.pending {
		p.timer.Stop()
	}
	g.shared.mu.Unlock()
}
