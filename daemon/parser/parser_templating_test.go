package parser

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/protoxon/sls/daemon/config"
)

func TestTemplatableConfigOnlyExposesDockerInterface(t *testing.T) {
	prev := config.Get()
	cfg := &config.Configuration{}
	cfg.Docker.Network.Interface = "172.18.0.42"
	cfg.RemoteApi.Token = "super-secret-sls-token"
	config.Set(cfg)
	t.Cleanup(func() { config.Set(prev) })

	raw, err := json.Marshal(newTemplatableConfig(config.Get()))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "172.18.0.42") {
		t.Fatalf("expected docker interface in templatable config, got %s", text)
	}
	if strings.Contains(text, "super-secret-sls-token") {
		t.Fatalf("templatable config leaked a token: %s", text)
	}

	cf := ConfigurationFile{configuration: raw}
	for _, expr := range []string{
		"{{config.token}}",
		"{{config.authentication_token}}",
		"{{config.docker.registries}}",
		"{{config.docker}}",
	} {
		cfr := ConfigurationFileReplacement{}
		if err := json.Unmarshal([]byte(`{"match":"k","replace_with":"`+expr+`"}`), &cfr); err != nil {
			t.Fatal(err)
		}
		got, err := cf.LookupConfigurationValue(cfr)
		if err != nil {
			t.Fatal(err)
		}
		if got != expr {
			t.Fatalf("non-exposed config key %s must not be substituted, got %s", expr, got)
		}
	}

	cfr := ConfigurationFileReplacement{}
	if err := json.Unmarshal([]byte(`{"match":"k","replace_with":"{{config.docker.interface}}"}`), &cfr); err != nil {
		t.Fatal(err)
	}
	got, err := cf.LookupConfigurationValue(cfr)
	if err != nil {
		t.Fatal(err)
	}
	if got != "172.18.0.42" {
		t.Fatalf("expected docker interface substitution, got %s", got)
	}
}

func TestServerPlaceholderSkipsObjects(t *testing.T) {
	cf := ConfigurationFile{
		serverData: []byte(`{"build":{"default":{"port":25565},"memory":1024}}`),
	}
	cfr := ConfigurationFileReplacement{}
	if err := json.Unmarshal([]byte(`{"match":"k","replace_with":"{{server.build}}"}`), &cfr); err != nil {
		t.Fatal(err)
	}
	got, err := cf.LookupConfigurationValue(cfr)
	if err != nil {
		t.Fatal(err)
	}
	if got != "{{server.build}}" {
		t.Fatalf("expected object placeholder to be left unchanged, got %s", got)
	}

	if err := json.Unmarshal([]byte(`{"match":"k","replace_with":"{{server.build.default.port}}"}`), &cfr); err != nil {
		t.Fatal(err)
	}
	got, err = cf.LookupConfigurationValue(cfr)
	if err != nil {
		t.Fatal(err)
	}
	if got != "25565" {
		t.Fatalf("expected scalar server placeholder substitution, got %s", got)
	}
}
