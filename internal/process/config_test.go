package process

import (
	"encoding/json"
	"testing"
)

func TestReplacementAcceptsNumericMatch(t *testing.T) {
	var cfr ConfigurationFileReplacement
	if err := json.Unmarshal([]byte(`{"match":25565,"replace_with":"port"}`), &cfr); err != nil {
		t.Fatal(err)
	}
	if cfr.Match != "25565" {
		t.Fatalf("match: got %q", cfr.Match)
	}
	if cfr.ReplaceWith.Type() != ValueString || cfr.ReplaceWith.String() != "port" {
		t.Fatalf("replace_with: type=%v value=%q", cfr.ReplaceWith.Type(), cfr.ReplaceWith.String())
	}
}

func TestReplacementAcceptsLegacyValueKey(t *testing.T) {
	var cfr ConfigurationFileReplacement
	if err := json.Unmarshal([]byte(`{"match":"motd","value":"hello"}`), &cfr); err != nil {
		t.Fatal(err)
	}
	if cfr.Match != "motd" {
		t.Fatalf("match: got %q", cfr.Match)
	}
	if cfr.ReplaceWith.String() != "hello" {
		t.Fatalf("legacy value: got %q", cfr.ReplaceWith.String())
	}
}

func TestConfigurationFileDropsBadReplaceArray(t *testing.T) {
	var f ConfigurationFile
	raw := `{"file":"server.properties","parser":"properties","replace":"not-an-array"}`
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		t.Fatal(err)
	}
	if f.FileName != "server.properties" {
		t.Fatalf("file: got %q", f.FileName)
	}
	if len(f.Replace) != 0 {
		t.Fatalf("expected empty replacements after a bad replace array, got %d", len(f.Replace))
	}
}

func TestNewReplaceValueRoundTrip(t *testing.T) {
	rv, err := NewReplaceValue("§hello")
	if err != nil {
		t.Fatal(err)
	}
	if rv.Type() != ValueString || rv.String() != "§hello" {
		t.Fatalf("string replace value: type=%v value=%q", rv.Type(), rv.String())
	}

	encoded, err := json.Marshal(rv)
	if err != nil {
		t.Fatal(err)
	}
	var decoded ReplaceValue
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.String() != "§hello" {
		t.Fatalf("round trip: got %q", decoded.String())
	}
}
