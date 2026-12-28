package parser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/protoxon/sls/daemon/config"
)

func TestParseRejectsOversizedFileAndLimitedBufferCapsWrites(t *testing.T) {
	prev := config.Get()
	config.Set(&config.Configuration{})
	t.Cleanup(func() { config.Set(prev) })

	path := filepath.Join(t.TempDir(), "huge.json")
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.Truncate(maxConfigFileSize + 1); err != nil {
		t.Fatal(err)
	}

	cf := ConfigurationFile{FileName: "huge.json", Parser: Json, Replace: []ConfigurationFileReplacement{}}
	err = cf.Parse(f, nil)
	if err == nil {
		t.Fatal("expected oversized configuration file to be refused")
	}
	if !strings.Contains(err.Error(), "exceeds limit") {
		t.Fatalf("got %v", err)
	}

	lb := &limitedBuffer{limit: 8}
	if _, err := lb.Write([]byte("12345678")); err != nil {
		t.Fatal(err)
	}
	if _, err := lb.Write([]byte("9")); err == nil {
		t.Fatal("expected limited buffer to refuse writes past the cap")
	} else if !strings.Contains(err.Error(), "exceeds maximum allowed size") {
		t.Fatalf("got %v", err)
	}
}

func TestNestedXMLOverDepthLimitIsNotRewritten(t *testing.T) {
	const depth = 10000
	content := strings.Repeat("<a>", depth) + strings.Repeat("</a>", depth)
	path := filepath.Join(t.TempDir(), "config.xml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	var cf ConfigurationFile
	if err := json.Unmarshal([]byte(`{"file":"config.xml","parser":"xml","replace":[{"match":"a","replace_with":"value"}]}`), &cf); err != nil {
		t.Fatal(err)
	}
	cf.configuration = []byte(`{}`)

	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	start := time.Now()
	if err := cf.parseXmlFile(f); err == nil {
		t.Fatal("expected nested XML over the depth limit to be refused")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("XML depth check took too long")
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != content {
		t.Fatal("XML file was rewritten despite exceeding the depth limit")
	}
}
