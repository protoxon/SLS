package software

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSoftwareIncludesOfficialDefinitions(t *testing.T) {
	dir := t.TempDir()
	loaded, err := LoadSoftware(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Errors) != 0 {
		t.Fatalf("load errors: %+v", loaded.Errors)
	}

	got := map[string]bool{}
	for _, sw := range loaded.Software {
		got[sw.Id] = true
	}
	for _, id := range []string{"paper", "spigot"} {
		if !got[id] {
			t.Fatalf("missing official software %q in %+v", id, got)
		}
	}

	for _, name := range []string{"paper.yml", "spigot.yml"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("official software %s should not be written to disk", name)
		}
	}
}

func TestLoadSoftwareRemovesLeftoverOfficialFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "paper.yml")
	if err := os.WriteFile(path, []byte("software:\n  id: paper\n  name: Custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadSoftware(dir)
	if err != nil {
		t.Fatal(err)
	}

	var paper *Software
	for _, sw := range loaded.Software {
		if sw.Id == "paper" {
			paper = sw
			break
		}
	}
	if paper == nil || paper.Name != "Paper" {
		t.Fatalf("paper: %+v", paper)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("leftover official paper.yml was not removed")
	}
}

func TestLoadSoftwareKeepsCustomFile(t *testing.T) {
	dir := t.TempDir()
	custom := []byte(`software:
  id: custom
  name: Custom
  images:
    java_21: ghcr.io/example/java:21
  stop-command: stop
  invocation: java -jar server.jar
  online-signal: Done
`)
	path := filepath.Join(dir, "custom.yml")
	if err := os.WriteFile(path, custom, 0o644); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadSoftware(dir)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]bool{}
	for _, sw := range loaded.Software {
		got[sw.Id] = true
	}
	if !got["custom"] || !got["paper"] || !got["spigot"] {
		t.Fatalf("software: %+v", got)
	}

	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(onDisk) != string(custom) {
		t.Fatalf("custom software file changed: %q", onDisk)
	}
}

func TestLoadSoftwareRejectsReservedOfficialID(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "my-paper.yml"), []byte(`software:
  id: paper
  name: Local Paper
  images:
    java_21: ghcr.io/example/java:21
  stop-command: stop
  invocation: java -jar server.jar
  online-signal: Done
`), 0o644); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadSoftware(dir)
	if err != nil {
		t.Fatal(err)
	}

	var paper *Software
	for _, sw := range loaded.Software {
		if sw.Id == "paper" {
			paper = sw
		}
	}
	if paper == nil || paper.Name != "Paper" {
		t.Fatalf("paper: %+v", paper)
	}
	if len(loaded.Errors) != 1 {
		t.Fatalf("errors: %+v", loaded.Errors)
	}
	if loaded.Errors[0].Path != "my-paper.yml" || loaded.Errors[0].ID != "paper" {
		t.Fatalf("error: %+v", loaded.Errors[0])
	}
}

func TestLoadAllSoftwareDoesNotFetchRemoteUpdates(t *testing.T) {
	dir := t.TempDir()
	original := []byte(`software:
  id: local
  name: Local
  images:
    java_21: ghcr.io/example/java:21
  stop-command: stop
  invocation: java -jar server.jar
  online-signal: Done
  update:
    enabled: true
    url: http://127.0.0.1:1/local.yml
`)
	path := filepath.Join(dir, "local.yml")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadAllSoftware(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Software) != 1 || loaded.Software[0].Name != "Local" {
		t.Fatalf("software: %+v", loaded.Software)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Fatal("LoadAllSoftware changed the on-disk software file")
	}
}
