package servers

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/sandertv/gophertunnel/minecraft/nbt"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

// BedrockWorld is a creation request, never a set of overrides for a running world.
// The JSON defaults follow Create New World. Older clients omit the entire object
// and keep the defaults supplied in Mojang's server.properties.
type BedrockWorld struct {
	GameMode           string          `json:"gameMode"`
	Difficulty         string          `json:"difficulty"`
	Hardcore           bool            `json:"hardcore"`
	Flat               bool            `json:"flat"`
	StartingMap        bool            `json:"startingMap"`
	BonusChest         bool            `json:"bonusChest"`
	TickDistance       int             `json:"tickDistance"`
	SpawnRadius        int             `json:"spawnRadius"`
	SleepingPercentage int             `json:"sleepingPercentage"`
	Cheats             bool            `json:"cheats"`
	AlwaysDay          bool            `json:"alwaysDay"`
	Education          bool            `json:"education"`
	RandomTickSpeed    int             `json:"randomTickSpeed"`
	Rules              map[string]bool `json:"rules,omitempty"`
	Experiments        []string        `json:"experiments,omitempty"`
}

func (w *BedrockWorld) UnmarshalJSON(b []byte) error {
	type plain BedrockWorld
	v := plain{GameMode: "survival", Difficulty: "normal", TickDistance: 4, SpawnRadius: 10, SleepingPercentage: 100, RandomTickSpeed: 1}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return err
	}
	*w = BedrockWorld(v)
	return nil
}

func (w BedrockWorld) clone() *BedrockWorld {
	w.Rules = maps.Clone(w.Rules)
	w.Experiments = slices.Clone(w.Experiments)
	return &w
}

var bedrockModes = []string{"survival", "creative", "adventure"}
var bedrockDifficulties = []string{"peaceful", "easy", "normal", "hard"}

// Only these byte tags may be supplied by a client. In particular arbitrary
// property names, NBT fields, commands and experimental IDs are not accepted.
var worldRules = map[string]bool{
	"invisiblearmor": false, "showcoordinates": false, "showdaysplayed": false,
	"recipesunlock": true, "dofiretick": true, "tntexplodes": true,
	"domobloot": true, "naturalregeneration": true, "dotiledrops": true,
	"doimmediaterespawn": false, "respawnblocksexplode": true, "pvp": true,
}
var cheatRules = map[string]bool{
	"keepinventory": false, "domobspawning": true, "mobgriefing": true,
	"doentitydrops": true, "doweathercycle": true, "commandblocksenabled": true,
}
var worldExperiments = []string{
	"villager_trades_rebalance", "offhand_parity", "nether_spawning_balance",
	"upcoming_creator_features", "gametest", "experimental_creator_cameras", "voxel_shapes",
}

func (w BedrockWorld) Validate() error {
	switch {
	case !slices.Contains(bedrockModes, w.GameMode) || !slices.Contains(bedrockDifficulties, w.Difficulty):
		return errors.New("invalid Bedrock game mode or difficulty")
	case w.Hardcore && (w.GameMode != "survival" || w.Difficulty != "hard" || w.Cheats || w.StartingMap || w.BonusChest || w.Rules["doimmediaterespawn"]):
		return errors.New("hardcore requires hard survival without cheats, starting items or immediate respawn")
	case w.TickDistance < 4 || w.TickDistance > 12:
		return errors.New("simulation distance must be 4 to 12 chunks")
	case w.SpawnRadius < 0 || w.SpawnRadius > 128:
		return errors.New("spawn radius must be 0 to 128 blocks")
	case w.SleepingPercentage < 0 || w.SleepingPercentage > 101:
		return errors.New("choose 0 to 100 percent or 101 to disable skipping the night")
	case w.RandomTickSpeed < 0 || w.RandomTickSpeed > 4096:
		return errors.New("random tick speed must be 0 to 4096")
	case !w.Cheats && (w.AlwaysDay || w.Education || w.RandomTickSpeed != 1):
		return errors.New("enable cheats to change day cycle, Education or random tick speed")
	}
	for k, v := range w.Rules {
		if _, ok := worldRules[k]; ok {
			continue
		}
		def, ok := cheatRules[k]
		if !ok || (!w.Cheats && v != def) {
			return errors.New("unknown or unavailable world rule")
		}
	}
	for _, k := range w.Experiments {
		if !slices.Contains(worldExperiments, k) {
			return errors.New("unknown Bedrock experiment")
		}
	}
	return nil
}

func (w BedrockWorld) configure(p *properties) {
	p.set("gamemode", w.GameMode)
	p.set("difficulty", w.Difficulty)
	p.set("allow-cheats", strconv.FormatBool(w.Cheats))
	p.set("tick-distance", strconv.Itoa(w.TickDistance))
	if w.Flat {
		p.set("level-type", "FLAT")
	}
}

// Leave level.dat entirely to BDS when the properties alone are sufficient.
func (w BedrockWorld) needsLevel() bool {
	if w.Hardcore || w.StartingMap || w.BonusChest || w.SpawnRadius != 10 || w.SleepingPercentage != 100 ||
		w.AlwaysDay || w.Education || w.RandomTickSpeed != 1 || len(w.Experiments) > 0 {
		return true
	}
	for k, v := range w.Rules {
		def, ok := worldRules[k]
		if !ok {
			def = cheatRules[k]
		}
		if v != def {
			return true
		}
	}
	return false
}

func randomWorldSeed() *int64 {
	seed := int64(rand.Uint64())
	return &seed
}

// The disk format has an 8-byte little-endian header followed by uncompressed
// NBT. Supply only creation settings and new-world defaults which differ when
// BDS opens an existing header. No chunks, fixed spawn or inventory are copied.
func (w BedrockWorld) initialLevel(name string, seed int64) ([]byte, error) {
	const storage int32 = 10
	data := map[string]any{
		"StorageVersion": storage, "WorldVersion": int32(1), "NetworkVersion": int32(protocol.CurrentProtocol),
		"LevelName": name, "RandomSeed": seed, "Generator": int32(1), "NetherScale": int32(8),
		// Bedrock's unset Y sentinel lets the game find the surface for this seed.
		"SpawnY": int32(32767), "LimitedWorldOriginY": int32(32767),
		"LimitedWorldOriginX": int32(0), "LimitedWorldOriginZ": int32(0),
		"MultiplayerGameIntent": false, "PlatformBroadcastIntent": int32(0), "XBLBroadcastIntent": int32(0),
		"LANBroadcast": true, "LANBroadcastIntent": true, "tntexplosiondropdecay": false,
		"GameType": int32(slices.Index(bedrockModes, w.GameMode)), "Difficulty": int32(slices.Index(bedrockDifficulties, w.Difficulty)),
		"IsHardcore": w.Hardcore, "bonusChestEnabled": w.BonusChest, "bonusChestSpawned": false, "startWithMapEnabled": w.StartingMap,
		"commandsEnabled": w.Cheats, "cheatsEnabled": w.Cheats, "educationFeaturesEnabled": w.Education,
		"spawnradius": int32(w.SpawnRadius), "playerssleepingpercentage": int32(w.SleepingPercentage),
		"randomtickspeed": int32(w.RandomTickSpeed),
	}
	if w.Flat {
		data["Generator"] = int32(2)
	}
	if w.AlwaysDay {
		data["dodaylightcycle"] = false
		data["Time"] = int64(6000)
	}
	for k, v := range w.Rules {
		data[k] = v
	}
	if len(w.Experiments) > 0 {
		exp := map[string]bool{"experiments_ever_used": true, "saved_with_toggled_experiments": true}
		for _, k := range w.Experiments {
			exp[k] = true
		}
		data["experiments"] = exp
	}
	payload, err := nbt.MarshalEncoding(data, nbt.LittleEndian)
	if err != nil {
		return nil, err
	}
	header := binary.LittleEndian.AppendUint32(nil, uint32(storage))
	header = binary.LittleEndian.AppendUint32(header, uint32(len(payload)))
	return append(header, payload...), nil
}

// Hold s.mu. Publish a complete file exclusively. A restored or imported world
// must never be patched, even if a pending request survived a failed install.
func (s *Server) createLevel(p *properties, w *BedrockWorld, seed *int64) error {
	if seed == nil {
		return errors.New("missing initial Bedrock seed")
	}
	name, _ := p.get("level-name")
	if name == "" {
		name = "Bedrock level"
	}
	if err := worldFolderRule(name); err != nil {
		return err
	}
	b, err := w.initialLevel(name, *seed)
	if err != nil {
		return err
	}
	root, err := s.openFiles()
	if err != nil {
		return err
	}
	defer root.Close()
	dir := filepath.Join("worlds", name)
	if _, err := root.Lstat(dir); err == nil {
		return errors.New("refusing to overwrite an existing world folder")
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := root.MkdirAll("worlds", 0755); err != nil {
		return err
	}
	tmp := filepath.Join("worlds", fmt.Sprintf(".new-world-%x", rand.Uint64()))
	if err := root.Mkdir(tmp, 0755); err != nil {
		return err
	}
	defer root.Remove(tmp)
	path := filepath.Join(tmp, "level.dat")
	defer root.Remove(path)
	if err := root.WriteFile(path, b, 0644); err != nil {
		return err
	}
	return root.Rename(tmp, dir)
}
