package parser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/protoxon/sls/daemon/config"
	"gopkg.in/ini.v1"
)

func setParserTestConfig(t *testing.T, iface string) {
	t.Helper()
	prev := config.Get()
	cfg := &config.Configuration{}
	cfg.RemoteApi.Token = "super-secret-sls-token"
	cfg.Docker.Network.Interface = iface
	config.Set(cfg)
	t.Cleanup(func() { config.Set(prev) })
}

func openTempConfigFile(t *testing.T, name, content string) (*os.File, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(p, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f, p
}

func TestParseAllFormats(t *testing.T) {
	setParserTestConfig(t, "172.18.0.1")

	t.Run("yaml updates nested keys, wildcards, and templated docker interface", func(t *testing.T) {
		f, p := openTempConfigFile(t, "config.yml", "listeners:\n  - host: 0.0.0.0:25565\n    query_port: 25565\n  - host: 127.0.0.1:25566\n    query_port: 25566\nnetwork_compression_threshold: 256\n")
		cf := ConfigurationFile{
			FileName: "config.yml",
			Parser:   Yaml,
			Replace: []ConfigurationFileReplacement{
				replacement(t, `{"match":"listeners.*.host","replace_with":"{{config.docker.interface}}:25577"}`),
				replacement(t, `{"match":"network_compression_threshold","replace_with":512}`),
			},
		}
		if err := cf.Parse(f, nil); err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		text := string(got)
		if !strings.Contains(text, "host: 172.18.0.1:25577") {
			t.Fatalf("missing templated host: %s", text)
		}
		if strings.Contains(text, "0.0.0.0:25565") || strings.Contains(text, "127.0.0.1:25566") {
			t.Fatalf("old hosts remain: %s", text)
		}
		if !strings.Contains(text, "network_compression_threshold: 512") {
			t.Fatalf("missing numeric replacement: %s", text)
		}
	})

	t.Run("json supports wildcards, array elements, and if_value conditions", func(t *testing.T) {
		f, p := openTempConfigFile(t, "config.json", `{
			"bind": "0.0.0.0",
			"motd": "hello world",
			"worlds": {
				"overworld": {"port": 25565},
				"nether": {"port": 25566}
			}
		}`)
		cf := ConfigurationFile{
			FileName: "config.json",
			Parser:   Json,
			Replace: []ConfigurationFileReplacement{
				replacement(t, `{"match":"worlds.*.port","replace_with":30000}`),
				replacement(t, `{"match":"servers[0].host","replace_with":"{{config.docker.network.interface}}"}`),
				replacement(t, `{"match":"bind","if_value":"127.0.0.1","replace_with":"10.0.0.1"}`),
				replacement(t, `{"match":"motd","if_value":"regex:world$","replace_with":"pterodactyl"}`),
			},
		}
		if err := cf.Parse(f, nil); err != nil {
			t.Fatal(err)
		}

		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}

		if out["bind"] != "0.0.0.0" {
			t.Fatalf("non-matching if_value should leave key unchanged, got %v", out["bind"])
		}
		if out["motd"] != "hello pterodactyl" {
			t.Fatalf("motd: got %v", out["motd"])
		}
		worlds := out["worlds"].(map[string]any)
		if worlds["overworld"].(map[string]any)["port"] != float64(30000) {
			t.Fatalf("overworld port: %v", worlds["overworld"])
		}
		if worlds["nether"].(map[string]any)["port"] != float64(30000) {
			t.Fatalf("nether port: %v", worlds["nether"])
		}
		servers := out["servers"].([]any)
		if len(servers) != 1 {
			t.Fatalf("servers: %v", servers)
		}
		if servers[0].(map[string]any)["host"] != "172.18.0.1" {
			t.Fatalf("server host: %v", servers[0])
		}
	})

	t.Run("ini updates default, named, and bracket-quoted dotted sections", func(t *testing.T) {
		f, p := openTempConfigFile(t, "game.ini", "top = old\n\n[Server]\nPort = 7777\n\n[/Script/Engine.GameSession]\nMaxPlayers = 10\n")
		cf := ConfigurationFile{
			FileName: "game.ini",
			Parser:   Ini,
			Replace: []ConfigurationFileReplacement{
				replacement(t, `{"match":"top","replace_with":"new"}`),
				replacement(t, `{"match":"Server.Port","replace_with":8888}`),
				replacement(t, `{"match":"Server.BindIP","replace_with":"{{config.docker.interface}}"}`),
				replacement(t, `{"match":"[/Script/Engine.GameSession].MaxPlayers","replace_with":32}`),
			},
		}
		if err := cf.Parse(f, nil); err != nil {
			t.Fatal(err)
		}

		parsed, err := ini.Load(p)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.Section("").Key("top").String() != "new" {
			t.Fatalf("top: %s", parsed.Section("").Key("top").String())
		}
		if parsed.Section("Server").Key("Port").String() != "8888" {
			t.Fatalf("port: %s", parsed.Section("Server").Key("Port").String())
		}
		if parsed.Section("Server").Key("BindIP").String() != "172.18.0.1" {
			t.Fatalf("bind ip: %s", parsed.Section("Server").Key("BindIP").String())
		}
		if parsed.Section("/Script/Engine.GameSession").Key("MaxPlayers").String() != "32" {
			t.Fatalf("max players: %s", parsed.Section("/Script/Engine.GameSession").Key("MaxPlayers").String())
		}
	})

	t.Run("xml updates element text, creates missing paths, and sets attributes", func(t *testing.T) {
		f, p := openTempConfigFile(t, "config.xml", `<Server><Port>7777</Port></Server>`)
		cf := ConfigurationFile{
			FileName: "config.xml",
			Parser:   Xml,
			Replace: []ConfigurationFileReplacement{
				replacement(t, `{"match":"Server.Port","replace_with":"9999"}`),
				replacement(t, `{"match":"Server.Network.Interface","replace_with":"{{config.docker.interface}}"}`),
				replacement(t, `{"match":"Server.Property","replace_with":"[value='enabled']"}`),
			},
		}
		if err := cf.Parse(f, nil); err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		text := string(got)
		if !strings.Contains(text, "<Port>9999</Port>") {
			t.Fatalf("port: %s", text)
		}
		if !strings.Contains(text, "<Interface>172.18.0.1</Interface>") {
			t.Fatalf("interface: %s", text)
		}
		if !strings.Contains(text, `<Property value="enabled"/>`) {
			t.Fatalf("property: %s", text)
		}
	})

	t.Run("file replaces prefix-matched lines and preserves others", func(t *testing.T) {
		f, p := openTempConfigFile(t, "server.cfg", "sv_hostname \"Old\"\nsv_maxclients 16\nexec extra.cfg\n")
		cf := ConfigurationFile{
			FileName: "server.cfg",
			Parser:   File,
			Replace: []ConfigurationFileReplacement{
				replacement(t, `{"match":"sv_hostname","replace_with":"sv_hostname \"New\""}`),
			},
		}
		if err := cf.Parse(f, nil); err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "sv_hostname \"New\"\nsv_maxclients 16\nexec extra.cfg\n" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("yaml preserves comments, blank lines, key order, and quoting", func(t *testing.T) {
		src := "# Top comment\nzeta: 'keep-me' # inline comment\n\n# Listener config\nalpha:\n  host: \"0.0.0.0:25565\" # bind address\n  port: 25565\n"
		f, p := openTempConfigFile(t, "preserved.yml", src)
		cf := ConfigurationFile{
			FileName: "preserved.yml",
			Parser:   Yaml,
			Replace: []ConfigurationFileReplacement{
				replacement(t, `{"match":"alpha.host","replace_with":"{{config.docker.interface}}:25577"}`),
				replacement(t, `{"match":"alpha.port","replace_with":25577}`),
			},
		}
		if err := cf.Parse(f, nil); err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		want := "# Top comment\nzeta: 'keep-me' # inline comment\n\n# Listener config\nalpha:\n  host: \"172.18.0.1:25577\" # bind address\n  port: 25577\n"
		if string(got) != want {
			t.Fatalf("got %q want %q", got, want)
		}
	})

	t.Run("toml updates nested tables and templated interface", func(t *testing.T) {
		src := "bind = \"0.0.0.0:25577\"\nshow-max-players = 100\n\n[advanced]\ncompression-threshold = 256\n"
		f, p := openTempConfigFile(t, "velocity.toml", src)
		cf := ConfigurationFile{
			FileName: "velocity.toml",
			Parser:   Toml,
			Replace: []ConfigurationFileReplacement{
				replacement(t, `{"match":"bind","replace_with":"{{config.docker.interface}}:25565"}`),
				replacement(t, `{"match":"show-max-players","replace_with":500}`),
				replacement(t, `{"match":"advanced.compression-threshold","replace_with":512}`),
			},
		}
		if err := cf.Parse(f, nil); err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		text := string(got)
		if !strings.Contains(text, "172.18.0.1:25565") {
			t.Fatalf("bind: %s", text)
		}
		if !strings.Contains(text, "show-max-players = 500") {
			t.Fatalf("players: %s", text)
		}
		if !strings.Contains(text, "compression-threshold = 512") {
			t.Fatalf("compression: %s", text)
		}
	})

	t.Run("empty json is treated as an object", func(t *testing.T) {
		f, p := openTempConfigFile(t, "empty.json", "")
		cf := ConfigurationFile{
			FileName: "empty.json",
			Parser:   Json,
			Replace: []ConfigurationFileReplacement{
				replacement(t, `{"match":"port","replace_with":25565}`),
			},
		}
		if err := cf.Parse(f, nil); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(got), `"port"`) {
			t.Fatalf("got %s", got)
		}
	})
}
