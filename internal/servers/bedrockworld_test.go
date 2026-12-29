package servers

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

func worldRequest(t *testing.T, body string) *BedrockWorld {
	t.Helper()
	var w BedrockWorld
	if err := json.Unmarshal([]byte(body), &w); err != nil {
		t.Fatal(err)
	}
	if err := w.Validate(); err != nil {
		t.Fatal(err)
	}
	return &w
}

func readInitialWorld(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 8 || binary.LittleEndian.Uint32(b) != 10 || int(binary.LittleEndian.Uint32(b[4:])) != len(b)-8 {
		t.Fatal("bad Bedrock level.dat header")
	}
	var data map[string]any
	if err := nbt.UnmarshalEncoding(b[8:], &data, nbt.LittleEndian); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestBedrockWorldDefaults(t *testing.T) {
	w := worldRequest(t, "{}")
	if w.GameMode != "survival" || w.Difficulty != "normal" || w.TickDistance != 4 || w.needsLevel() {
		t.Errorf("wrong defaults: %+v", w)
	}
	if worldRequest(t, `{"flat":true,"gameMode":"adventure","rules":{"showcoordinates":false,"dofiretick":true}}`).needsLevel() {
		t.Error("BDS should create level.dat when all settings fit in properties")
	}
	if !worldRequest(t, `{"hardcore":true,"difficulty":"hard"}`).needsLevel() {
		t.Error("hardcore needs a world flag")
	}
}

func TestBedrockWorldFirstStart(t *testing.T) {
	fake := newFakeMojang(t, "1.26.71.1")
	m := New(Options{DataDir: t.TempDir(), DownloadAPI: fake.srv.URL + "/links"})
	if err := m.Load(); err != nil {
		t.Fatal(err)
	}
	defer m.StopAll()
	w := worldRequest(t, `{"gameMode":"creative","difficulty":"peaceful","flat":true,
        "startingMap":true,"bonusChest":true,"cheats":true,"alwaysDay":true,
        "tickDistance":8,"spawnRadius":0,"sleepingPercentage":101,"randomTickSpeed":0,
        "rules":{"keepinventory":true,"dofiretick":false,"showcoordinates":true},
        "experiments":["offhand_parity"]}`)
	seed := int64(-6778246788154565662)
	st, err := m.CreateBedrockWorld("Fresh", false, &seed, w)
	if err != nil {
		t.Fatal(err)
	}
	w.Rules["showcoordinates"] = false
	w.Experiments[0] = "gametest"
	s, _ := m.Get(st.ID)
	waitFor(t, s, "start", state(StateRunning))
	s.Stop()
	waitFor(t, s, "stop", state(StateStopped))
	props := filepath.Join(s.dir(), "server.properties")
	p, err := readProperties(props)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"level-seed": "-6778246788154565662", "level-type": "FLAT", "difficulty": "peaceful", "gamemode": "creative", "allow-cheats": "true", "tick-distance": "8"} {
		if actual, _ := p.get(k); actual != v {
			t.Errorf("%s = %q, want %q", k, actual, v)
		}
	}
	path := filepath.Join(s.dir(), "worlds", "Bedrock level", "level.dat")
	data := readInitialWorld(t, path)
	for k, v := range map[string]any{
		"RandomSeed": seed, "Generator": int32(2), "GameType": int32(1), "Difficulty": int32(0),
		"bonusChestEnabled": byte(1), "bonusChestSpawned": byte(0), "startWithMapEnabled": byte(1),
		"showcoordinates": byte(1), "dofiretick": byte(0), "keepinventory": byte(1),
		"spawnradius": int32(0), "playerssleepingpercentage": int32(101), "randomtickspeed": int32(0),
		"Time": int64(6000), "dodaylightcycle": byte(0), "SpawnY": int32(32767),
	} {
		if data[k] != v {
			t.Errorf("%s = %v, want %v", k, data[k], v)
		}
	}
	exp, ok := data["experiments"].(map[string]any)
	if !ok || exp["offhand_parity"] != byte(1) || exp["experiments_ever_used"] != byte(1) {
		t.Errorf("experiments: %v", exp)
	}
	meta := readFile(t, filepath.Join(s.dir(), metaFile))
	if strings.Contains(meta, "pendingWorld") || strings.Contains(meta, "pendingSeed") {
		t.Fatal("unconsumed settings")
	}

	// Simulate player progress and an operator changing the difficulty.
	if err := os.WriteFile(path, []byte("saved game"), 0644); err != nil {
		t.Fatal(err)
	}
	p.set("difficulty", "easy")
	if err := p.write(props); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	err = s.createLevel(p, w, &seed)
	s.mu.Unlock()
	if err == nil {
		t.Error("allowed replacement of existing world")
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, "restart", state(StateRunning))
	if readFile(t, path) != "saved game" || !strings.Contains(readFile(t, props), "difficulty=easy\n") {
		t.Fatal("restart reapplied initial settings")
	}
}
