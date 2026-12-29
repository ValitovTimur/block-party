package serverlist

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/df-mc/go-nethernet"
	"github.com/pion/webrtc/v4"
)

func TestJoinGatewayBoundary(t *testing.T) {
	const host = "mc.example.org"
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Forwarded-For") != "" {
			t.Error("unexpected headers or query")
		}
		if r.Method == "POST" {
			b, _ := io.ReadAll(r.Body)
			if string(b) != "raw offer" || r.URL.Path != "/v1/join/test-id" || r.Header.Get("Content-Type") != "application/sdp" {
				t.Error("POST changed")
			}
		}
		w.Header().Set("Set-Cookie", "panel=bad")
		w.Header().Set("Content-Type", "application/sdp")
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, "answer")
	}))
	defer backend.Close()
	port := backend.Listener.Addr().(*net.TCPAddr).Port
	g := NewJoinGateway(host, func() int { return port }, time.Time{})
	h := g.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/v1/join", 202}, {"HEAD", "/v1/join", 202}, {"POST", "/v1/join/test-id?ignored=yes", 202},
		{"GET", "/v1/join/test-id", 405}, {"POST", "/v1/join", 405}, {"POST", "/v1/join/x/y", 404},
		{"POST", "/v1/join/..", 404}, {"GET", "/api/servers", 404}, {"POST", "/v1/join/x%2Fy", 404},
		{"POST", "/v1/join/", 404},
	} {
		r := httptest.NewRequest(tc.method, "http://"+host+":443"+tc.path, strings.NewReader("raw offer"))
		r.Header.Set("Content-Type", "application/sdp")
		r.Header.Set("Authorization", "Bearer private")
		r.Header.Set("Cookie", "panel=private")
		r.Header.Set("X-Forwarded-For", "192.0.2.1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want || w.Header().Get("Set-Cookie") != "" || (tc.want == 202 && tc.method != "HEAD" && w.Body.String() != "answer") {
			t.Errorf("%s %s: %d %q", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/v1/join", nil))
	if w.Code != 204 {
		t.Fatal("menu was intercepted")
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "http://"+host+"/v1/join/test-id", bytes.NewReader(make([]byte, 1<<20+1))))
	if w.Code != 413 {
		t.Fatal("oversized offer")
	}
	port = 0
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/v1/join", nil))
	if w.Code != 503 {
		t.Fatal("stopped server")
	}
}

func TestJoinProbeScope(t *testing.T) {
	g := NewJoinGateway("game.example.org", func() int { return 19134 }, time.Time{})
	addr := &nethernet.Addr{NetworkID: "one"}
	ok := signIn{Verified: true, XUID: "player"}
	g.pick(1, addr, ok, g.host, 19134)
	g.until = time.Now().Add(time.Minute)
	g.pick(2, addr, ok, "elsewhere.example.org", 19134)
	g.pick(3, addr, ok, g.host, 19136)
	if len(g.picks) != 0 {
		t.Fatal("probe active for wrong endpoint or expired")
	}
	g.pick(4, addr, ok, g.host, 19134)
	g.pick(5, &nethernet.Addr{NetworkID: "two"}, signIn{XUID: "player"}, g.host, 19134)
	a, b := g.picks[0], g.picks[1]
	if compareID(a.network, b.network) != "different" || compareID(a.xbox, b.xbox) != "unknown" || compareID(a.network, g.digest("network", "one")) != "match" || compareID(a.xbox, g.digest("xbox", "player")) != "match" {
		t.Fatal("identity comparison")
	}
}

func TestJoinProbeSignedOffer(t *testing.T) {
	signer, _ := rsa.GenerateKey(rand.Reader, 2048)
	key, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	v := oidc.NewVerifier(testIssuer, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&signer.PublicKey}}, &oidc.Config{ClientID: "api://auth-minecraft-services/multiplayer"})
	claims := offerClaims(key, "Alex")
	d := nethernet.Description{
		ICE:  webrtc.ICEParameters{UsernameFragment: "abcd", Password: "abcdefghijklmnopqrstuvwxyz"},
		DTLS: webrtc.DTLSParameters{Role: webrtc.DTLSRoleAuto, Fingerprints: []webrtc.DTLSFingerprint{{Algorithm: "sha-256", Value: strings.Repeat("AB:", 31) + "AB"}}},
	}
	sign := func() {
		i := nethernet.Identity{PrivateKey: key, Token: signedToken(t, signer, claims), Domain: testIssuer}
		var err error
		d.Identity, err = i.Sign(&d)
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		b, err := d.Encode()
		if err != nil {
			t.Fatal(err)
		}
		id, reason := verifiedJoinXUID(context.Background(), b, v)
		if reason != want || (want == "verified" && id != claims["xid"]) || (want != "verified" && id != "") {
			t.Fatalf("expected %s, got %s", want, reason)
		}
	}
	check("no-identity")
	sign()
	check("verified")
	d.DTLS.Fingerprints[0].Value = strings.Repeat("EF:", 31) + "EF"
	check("unverified-offer")
	claims["iss"] = "https://other.invalid/"
	sign()
	check("unverified-token")
}
