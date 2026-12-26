package web

import (
	"testing"

	"github.com/ScottSchneck/block-party/internal/servers"
)

func TestProxyForwards(t *testing.T) {
	st := servers.Status{ID: "first", Name: "Test", Port: 19134, Outside: true, Type: servers.TypeBedrock}
	if len(outsideServer(st).Forwards()) == 0 {
		t.Fatal("unmapped Bedrock lost its standard forwards")
	}
	st.HTTPSRoute = servers.HTTPSRoute{Host: "mc.example.org", Port: 443}
	if s := outsideServer(st); !s.ExternalProxy || !s.Open || len(s.Forwards()) != 0 {
		t.Errorf("external proxy must not create forwards: %+v", s)
	}
	st.Type = servers.TypeJava
	if s := outsideServer(st); s.ExternalProxy || len(s.Forwards()) == 0 {
		t.Error("Java server inherited a Bedrock route")
	}
}
