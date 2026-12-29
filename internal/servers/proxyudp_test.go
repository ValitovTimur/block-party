package servers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSharedMenuFollowsManagedServers(t *testing.T) {
	shared := HTTPSRoute{Host: "mc.example.org", Port: 443, AutoUDP: true, Shared: true}
	m := New(Options{DataDir: t.TempDir(), SharedHTTPS: shared})
	for i, id := range []string{"first", "second"} {
		port := 19134 + 2*i
		s := newServer(m, Meta{ID: id, Name: id, Type: TypeBedrock, Port: port, PortV6: port + 1})
		s.state, s.startedAt = StateRunning, time.Now()
		m.servers[id] = s
		if err := os.MkdirAll(s.dir(), 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(s.dir(), "server.properties")
		if err := os.WriteFile(path, []byte("server-udp-ports=1234\nonline-mode=true\nallow-list=true\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := s.applyPanelProperties(false); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(readFile(t, path), "server-udp-ports=") {
			t.Fatal("did not inherit automatic UDP")
		}
		if len(m.Joinable()) != i+1 {
			t.Fatal("world missing from live menu")
		}
	}
	for _, j := range m.Joinable() {
		if !j.Bedrock || !j.Running || j.HTTPSRoute != shared || j.StartedAt != m.servers[j.ID].startedAt {
			t.Fatal("missing shared identity", j)
		}
	}
	delete(m.servers, "first")
	m.servers["second"].meta.Name = "renamed"
	if got := m.Joinable(); len(got) != 1 || got[0].Name != "renamed" || got[0].ID != "second" {
		t.Fatal("stale entries", got)
	}
	for _, kind := range []string{TypeJava, TypeHytale} {
		s := newServer(m, Meta{ID: "other", Type: kind, Port: 25565})
		if s.Status().HTTPSRoute.Host != "" {
			t.Fatal("unexpected proxy", kind)
		}
	}
}

func TestProxyUDPAndMenu(t *testing.T) {
	routes, err := ParseHTTPSRoutes("first=mc.example.org", "true")
	if err != nil {
		t.Fatal(err)
	}
	m := New(Options{DataDir: t.TempDir(), HTTPSRoutes: routes})
	m.SetHostAddresses(func() HostAddresses { return HostAddresses{Internet: "203.0.113.1"} })
	for i, id := range []string{"first", "second"} {
		port := 19134 + 2*i
		s := newServer(m, Meta{ID: id, Name: id, Type: TypeBedrock, Port: port, PortV6: port + 1})
		m.servers[id] = s
		if err := os.MkdirAll(s.dir(), 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(s.dir(), "server.properties")
		const start = "# server-udp-ports=example\nserver-udp-ports=9999\nserver-udp-ports:1234\nonline-mode=true\nallow-list=true\n"
		if err := os.WriteFile(path, []byte(start), 0600); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := s.applyPanelProperties(false); err != nil {
				t.Fatal(err)
			}
		}
		props := readFile(t, path)
		if !strings.HasPrefix(props, "# server-udp-ports=example\n") || !strings.Contains(props, "online-mode=true\nallow-list=true") {
			t.Fatal(props)
		}
		if id == "first" && strings.Contains(props, "\nserver-udp-ports") {
			t.Error("automatic mode retained a mapping")
		}
		if id == "second" && !strings.Contains(props, "server-udp-ports=49202-49221,203.0.113.1:49202-49221:49202-49221") {
			t.Error("unmapped server changed", props)
		}
	}
	if len(m.Joinable()) != 2 {
		t.Fatal("missing or duplicate entry")
	}
	for _, j := range m.Joinable() {
		if j.HTTPSRoute != routes[j.Name] {
			t.Fatalf("wrong route for %s", j.Name)
		}
	}
}
