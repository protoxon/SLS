package parser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func parseProperties(t *testing.T, content, replace string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "server.properties")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	var cf ConfigurationFile
	if err := json.Unmarshal([]byte(`{"file":"server.properties","parser":"properties","replace":`+replace+`}`), &cf); err != nil {
		t.Fatal(err)
	}
	cf.configuration = []byte(`{}`)

	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := cf.parsePropertiesFile(f); err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPropertiesReferenceInFileIsNotExpanded(t *testing.T) {
	t.Setenv("SLS_PROPERTIES_CANARY", "leaked")

	got := parseProperties(t, "motd=${SLS_PROPERTIES_CANARY}\nlevel-name=${level-seed}\nlevel-seed=1\n", `[]`)

	if strings.Contains(got, "leaked") {
		t.Fatalf("expanded env var: %s", got)
	}
	if !strings.Contains(got, "motd=${SLS_PROPERTIES_CANARY}\n") {
		t.Fatalf("got %s", got)
	}
	if !strings.Contains(got, "level-name=${level-seed}\n") {
		t.Fatalf("got %s", got)
	}
}

func TestPropertiesReferenceInReplacementIsNotExpanded(t *testing.T) {
	t.Setenv("SLS_PROPERTIES_CANARY", "leaked")

	got := parseProperties(t, "motd=hello\n", `[{"match":"motd","replace_with":"${SLS_PROPERTIES_CANARY}"}]`)

	if strings.Contains(got, "leaked") {
		t.Fatalf("expanded env var: %s", got)
	}
	if !strings.Contains(got, "motd=${SLS_PROPERTIES_CANARY}\n") {
		t.Fatalf("got %s", got)
	}
}

func TestPropertiesMalformedReferenceIsKept(t *testing.T) {
	got := parseProperties(t, "a=${b}\nb=${a}\nc=${unclosed\n", `[{"match":"server-port","replace_with":"25565"}]`)

	for _, want := range []string{"a=${b}\n", "b=${a}\n", "c=${unclosed\n", "server-port=25565\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
}
