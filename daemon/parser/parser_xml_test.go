package parser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestInvalidXMLMatchPathReturnsError(t *testing.T) {
	for _, match := range []string{"a.b[", "a.b[]"} {
		t.Run(match, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.xml")
			if err := os.WriteFile(path, []byte("<a/>"), 0o644); err != nil {
				t.Fatal(err)
			}

			var cf ConfigurationFile
			raw, err := json.Marshal(map[string]any{
				"file":   "config.xml",
				"parser": "xml",
				"replace": []map[string]any{
					{"match": match, "replace_with": "value"},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, &cf); err != nil {
				t.Fatal(err)
			}
			cf.configuration = []byte(`{}`)

			f, err := os.OpenFile(path, os.O_RDWR, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()

			if err := cf.parseXmlFile(f); err == nil {
				t.Fatal("expected invalid xml match path to fail")
			}
		})
	}
}
