package servers

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBedrockSeedFirstStart(t *testing.T) {
	fake := newFakeMojang(t, "1.26.52.3")
	m := New(Options{DataDir: t.TempDir(), DownloadAPI: fake.srv.URL + "/links"})
	if err := m.Load(); err != nil {
		t.Fatal(err)
	}
	defer m.StopAll()
	large, zero := int64(-6778246788154565662), int64(0)
	for _, tt := range []struct {
		name string
		seed *int64
		want string
	}{
		{"Deep Dark", &large, "-6778246788154565662"},
		{"Zero", &zero, "0"},
		{"Random", nil, ""},
	} {
		st, err := m.CreateBedrock(tt.name, false, tt.seed)
		if err != nil {
			t.Fatal(err)
		}
		s, _ := m.Get(st.ID)
		waitFor(t, s, "first start", state(StateRunning))
		path := filepath.Join(s.dir(), "server.properties")
		p, err := readProperties(path)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := p.get("level-seed"); got != tt.want {
			t.Errorf("%s: got seed %q, want %q", tt.name, got, tt.want)
		}
		s.Stop()
		waitFor(t, s, "stop", state(StateStopped))
		p.set("level-seed", "123")
		if err := p.write(path); err != nil {
			t.Fatal(err)
		}
		if err := s.Start(); err != nil {
			t.Fatal(err)
		}
		waitFor(t, s, "restart", state(StateRunning))
		if !strings.Contains(readFile(t, path), "level-seed=123\n") {
			t.Error("restart reapplied the initial world seed")
		}
	}
}

func TestBedrockSeedRetry(t *testing.T) {
	dir := t.TempDir()
	m := New(Options{DataDir: dir, DownloadAPI: "http://127.0.0.1:1/none"})
	if err := m.Load(); err != nil {
		t.Fatal(err)
	}
	value := int64(8531363911024590720)
	world := worldRequest(t, `{"startingMap":true}`)
	st, err := m.CreateBedrockWorld("Swamp", false, &value, world)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := m.Get(st.ID)
	waitFor(t, s, "failed download", state(StateError))
	m.StopAll()
	fake := newFakeMojang(t, "1.26.52.3")
	m = New(Options{DataDir: dir, DownloadAPI: fake.srv.URL + "/links"})
	if err := m.Load(); err != nil {
		t.Fatal(err)
	}
	defer m.StopAll()
	s, _ = m.Get(st.ID)
	if err := s.install(true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, filepath.Join(s.dir(), "server.properties")), "level-seed=8531363911024590720\n") {
		t.Error("lost the seed when retrying the download")
	}
	data := readInitialWorld(t, filepath.Join(s.dir(), "worlds", "Bedrock level", "level.dat"))
	if data["RandomSeed"] != value || data["startWithMapEnabled"] != byte(1) {
		t.Error("lost world options when retrying the download")
	}
}
