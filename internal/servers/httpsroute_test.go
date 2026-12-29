package servers

import "testing"

func TestSharedProxyMode(t *testing.T) {
	routes, shared, err := ParseProxyMode("", "MC.example.org", "true")
	if err != nil || routes != nil || shared != (HTTPSRoute{Host: "mc.example.org", Port: 443, AutoUDP: true, Shared: true}) {
		t.Fatal(routes, shared, err)
	}
	for _, bad := range []string{"x=mc.example.org", "mc.example.org:0", "a.example.org,b=c.example.org", "127.0.0.1", "https://example.org"} {
		if _, _, err := ParseProxyMode("", bad, ""); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, _, err := ParseProxyMode("a=a.example.org", "mc.example.org", ""); err == nil {
		t.Error("allowed mixed routing")
	}
}

func TestHTTPSRoutes(t *testing.T) {
	routes, err := ParseHTTPSRoutes(" first = MC.Example.org , other-2=play.example.org:9443 ", "true")
	if err != nil || len(routes) != 2 || routes["first"] != (HTTPSRoute{Host: "mc.example.org", Port: 443, AutoUDP: true}) || routes["other-2"].Port != 9443 {
		t.Fatalf("mapped routes = %#v, error %v", routes, err)
	}
	if defaults, err := ParseHTTPSRoutes("", ""); err != nil || defaults != nil {
		t.Fatal("empty configuration must keep upstream behavior")
	}
	for _, invalid := range []string{
		"world", "=mc.example.org", "world=host", "a=mc.example.org:0",
		"a=mc.example.org:65536", "a=https://mc.example.org", "a=example.org/path",
		"a=127.0.0.1", "a=mc..example.org", "a=example.org,b=EXAMPLE.ORG:443",
		"bad id=mc.example.org", "a=mc.example.org,a=play.example.org",
	} {
		if _, err := ParseHTTPSRoutes(invalid, ""); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
	if _, err := ParseHTTPSRoutes("", "true"); err == nil {
		t.Error("auto UDP without a route")
	}
	if _, err := ParseHTTPSRoutes("world=mc.example.org", "typo"); err == nil {
		t.Error("invalid auto UDP flag")
	}
}
