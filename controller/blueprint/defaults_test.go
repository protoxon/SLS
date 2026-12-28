package blueprint

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/protoxon/sls/controller/software"
)

func testSoftwareRegistry() *software.Registry {
	reg := software.NewRegistry()
	reg.Register(&software.Software{
		Id:   "platform",
		Name: "platform",
		DockerImages: map[string]string{
			"java_21": "ghcr.io/example/java:21",
		},
		StopCommand:  "stop",
		Invocation:   "java -jar server.jar",
		OnlineSignal: "Done",
	})
	reg.Register(&software.Software{
		Id:   "paper",
		Name: "paper",
		DockerImages: map[string]string{
			"java_21": "ghcr.io/example/java:21",
		},
		StopCommand:  "stop",
		Invocation:   "java -jar server.jar",
		OnlineSignal: "Done",
	})
	return reg
}

func TestResolveDefaultsMatchAndMergeOrder(t *testing.T) {
	prev := softwareRegistry
	t.Cleanup(func() { softwareRegistry = prev })
	softwareRegistry = testSoftwareRegistry()

	raw := &LoadResult{
		Defaults: []*Defaults{
			{
				Meta: DefaultsMeta{ID: "network"},
				Server: &Server{
					Configs: map[string]ConfigFile{
						"server.properties": {Parser: "properties", Find: map[string]interface{}{"motd": "Network"}},
					},
				},
				State: &State{Env: map[string]string{"NETWORK": "1", "FROM": "defaults"}},
			},
			{
				Meta: DefaultsMeta{ID: "paper", Match: Match{Software: "paper"}},
				Server: &Server{
					Configs: map[string]ConfigFile{
						"server.properties": {Parser: "properties", Find: map[string]interface{}{"online-mode": true}},
					},
				},
				State: &State{Env: map[string]string{"PAPER": "1"}},
			},
			{
				Meta:  DefaultsMeta{ID: "minigame", Match: Match{Type: "minigame"}},
				State: &State{Env: map[string]string{"TYPE": "minigame"}},
			},
			{
				Meta:  DefaultsMeta{ID: "paper-new", Match: Match{Software: "paper", Version: ">=1.20.5"}},
				State: &State{Env: map[string]string{"VERSION": "new"}},
			},
		},
		Mixins: []*Mixin{{
			Meta:  MixinMeta{ID: "shared"},
			State: &State{Env: map[string]string{"FROM": "mixin"}},
		}},
		Blueprints: []*Blueprint{
			{
				Meta:     Meta{ID: "lobby", Name: "Lobby", Type: "game"},
				Includes: []string{"shared"},
				Server:   &Server{Software: "paper", Version: "1.21.9", Image: "java_21"},
				State:    &State{Env: map[string]string{"FROM": "blueprint"}},
			},
			{
				Meta:   Meta{ID: "other", Name: "Other", Type: "game"},
				Server: &Server{Software: "platform", Version: "1.0.0", Image: "java_21"},
			},
			{
				Meta:   Meta{ID: "arcade", Name: "Arcade", Type: "minigame"},
				Server: &Server{Software: "paper", Version: "1.20.4", Image: "java_21"},
			},
		},
	}

	out := Resolve(raw)
	if len(out.Blueprints) != 3 {
		t.Fatalf("blueprints: got %d errors=%+v", len(out.Blueprints), out.Errors)
	}

	byID := map[string]*Blueprint{}
	for _, bp := range out.Blueprints {
		byID[bp.Meta.ID] = bp
	}

	lobby := byID["lobby"]
	if lobby.State.Env["FROM"] != "blueprint" {
		t.Fatalf("blueprint env should win: %+v", lobby.State.Env)
	}
	if lobby.State.Env["NETWORK"] != "1" || lobby.State.Env["PAPER"] != "1" || lobby.State.Env["VERSION"] != "new" {
		t.Fatalf("lobby defaults env: %+v", lobby.State.Env)
	}
	if _, ok := lobby.State.Env["TYPE"]; ok {
		t.Fatalf("type default should not apply to lobby: %+v", lobby.State.Env)
	}
	find := lobby.Server.Configs["server.properties"].Find
	if find["motd"] != "Network" || find["online-mode"] != true {
		t.Fatalf("config find merge: %+v", find)
	}
	if got := lobby.Defaults; len(got) != 3 || got[0] != "network" || got[1] != "paper" || got[2] != "paper-new" {
		t.Fatalf("lobby defaults ids: %#v", lobby.Defaults)
	}

	other := byID["other"]
	if other.State == nil || other.State.Env["NETWORK"] != "1" {
		t.Fatalf("global defaults should apply to other: %+v", other.State)
	}
	if _, ok := other.State.Env["PAPER"]; ok {
		t.Fatalf("paper defaults should not apply to platform: %+v", other.State.Env)
	}
	if got := other.Defaults; len(got) != 1 || got[0] != "network" {
		t.Fatalf("other defaults ids: %#v", other.Defaults)
	}

	arcade := byID["arcade"]
	if arcade.State.Env["TYPE"] != "minigame" || arcade.State.Env["PAPER"] != "1" {
		t.Fatalf("arcade defaults env: %+v", arcade.State.Env)
	}
	if _, ok := arcade.State.Env["VERSION"]; ok {
		t.Fatalf("version default should not apply to 1.20.4: %+v", arcade.State.Env)
	}
}

func TestResolveDefaultsLoseToMixin(t *testing.T) {
	prev := softwareRegistry
	t.Cleanup(func() { softwareRegistry = prev })
	softwareRegistry = testSoftwareRegistry()

	raw := &LoadResult{
		Defaults: []*Defaults{{
			Meta:  DefaultsMeta{ID: "network"},
			State: &State{Env: map[string]string{"FROM": "defaults"}},
		}},
		Mixins: []*Mixin{{
			Meta:  MixinMeta{ID: "shared"},
			State: &State{Env: map[string]string{"FROM": "mixin"}},
		}},
		Blueprints: []*Blueprint{{
			Meta:     Meta{ID: "bp", Name: "BP", Type: "game"},
			Includes: []string{"shared"},
			Server:   &Server{Software: "platform", Version: "1.0.0", Image: "java_21"},
		}},
	}
	out := Resolve(raw)
	if len(out.Blueprints) != 1 {
		t.Fatalf("blueprints: got %d", len(out.Blueprints))
	}
	if out.Blueprints[0].State.Env["FROM"] != "mixin" {
		t.Fatalf("mixin should win over defaults: %+v", out.Blueprints[0].State.Env)
	}
}

func TestResolveDefaultsPeekSoftwareFromMixin(t *testing.T) {
	prev := softwareRegistry
	t.Cleanup(func() { softwareRegistry = prev })
	softwareRegistry = testSoftwareRegistry()

	raw := &LoadResult{
		Defaults: []*Defaults{{
			Meta:  DefaultsMeta{ID: "paper", Match: Match{Software: "paper"}},
			State: &State{Env: map[string]string{"PAPER": "1"}},
		}},
		Mixins: []*Mixin{{
			Meta:   MixinMeta{ID: "paper-base"},
			Server: &Server{Software: "paper", Version: "1.21.9"},
		}},
		Blueprints: []*Blueprint{{
			Meta:     Meta{ID: "bp", Name: "BP", Type: "game"},
			Includes: []string{"paper-base"},
			Server:   &Server{Image: "java_21"},
		}},
	}
	out := Resolve(raw)
	if len(out.Blueprints) != 1 {
		t.Fatalf("blueprints: got %d errors=%+v", len(out.Blueprints), out.Errors)
	}
	if out.Blueprints[0].State == nil || out.Blueprints[0].State.Env["PAPER"] != "1" {
		t.Fatalf("paper defaults should match software from mixin: %+v", out.Blueprints[0].State)
	}
}

func TestParseDefaultsRejectsSoftwareAndVersion(t *testing.T) {
	_, err := parseDefaults([]byte(`
defaults:
  id: bad
server:
  software: paper
`))
	if err == nil {
		t.Fatal("expected software to be rejected")
	}
	_, err = parseDefaults([]byte(`
defaults:
  id: bad
server:
  version: "1.21.9"
`))
	if err == nil {
		t.Fatal("expected version to be rejected")
	}
}

func TestParseDefaultsRejectsInvalidVersionMatch(t *testing.T) {
	_, err := parseDefaults([]byte(`
defaults:
  id: bad
  match:
    version: ">>>1.17"
`))
	if err == nil {
		t.Fatal("expected invalid version match to fail")
	}
}

func TestArtifactRefsIncludesDefaultsVolumes(t *testing.T) {
	prev := softwareRegistry
	t.Cleanup(func() { softwareRegistry = prev })
	softwareRegistry = testSoftwareRegistry()

	raw := &LoadResult{
		Defaults: []*Defaults{{
			Meta: DefaultsMeta{ID: "network"},
			State: &State{Volumes: []Volume{{
				Artifact: "ghcr.io/protoxon/sls/network:1",
				Target:   "/network",
			}}},
		}},
		Blueprints: []*Blueprint{{
			Meta:   Meta{ID: "bp", Name: "BP", Type: "game"},
			Server: &Server{Software: "platform", Version: "1.0.0", Image: "java_21"},
		}},
	}
	out := Resolve(raw)
	if len(out.Blueprints) != 1 {
		t.Fatalf("blueprints: got %d", len(out.Blueprints))
	}
	got := ArtifactRefs(out.Blueprints)
	if len(got) != 1 || got[0] != "ghcr.io/protoxon/sls/network:1" {
		t.Fatalf("artifacts %#v", got)
	}
}

func TestLoadAllDefaults(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "defaults"), 0o755); err != nil {
		t.Fatal(err)
	}
	bp := []byte(`blueprint:
  id: lobby
  name: Lobby
  type: game
server:
  software: paper
  version: "1.21.9"
  image: java_21
`)
	good := []byte(`defaults:
  id: paper
  match:
    software: paper
state:
  env:
    PAPER: "1"
`)
	broken := []byte("defaults:\n  id: broken\n  match:\n    version: \"> >>1.0\"\n")
	if err := os.WriteFile(filepath.Join(root, "lobby.yml"), bp, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "defaults", "paper.yml"), good, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "defaults", "broken.yml"), broken, 0o644); err != nil {
		t.Fatal(err)
	}

	prev := softwareRegistry
	t.Cleanup(func() { softwareRegistry = prev })
	loaded, err := LoadAll(root, testSoftwareRegistry())
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Defaults) != 1 || loaded.Defaults[0].Meta.ID != "paper" {
		t.Fatalf("defaults: %+v", loaded.Defaults)
	}
	if len(loaded.Blueprints) != 1 || loaded.Blueprints[0].State.Env["PAPER"] != "1" {
		t.Fatalf("blueprint: %+v", loaded.Blueprints)
	}
	if len(loaded.Errors) != 1 || loaded.Errors[0].Kind != "defaults" {
		t.Fatalf("errors: %+v", loaded.Errors)
	}
}
