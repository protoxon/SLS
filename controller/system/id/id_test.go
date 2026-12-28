package id

import "testing"

func TestValid(t *testing.T) {
	if !Valid("okserver0001") {
		t.Fatal("expected a 12-character charset id to be valid")
	}
	for _, id := range []string{"", "..", "../other", "/srv", "short", "okserver0001/../../x", "IIIIIIIIIIII", "aaaaaaaaaaaaa"} {
		if Valid(id) {
			t.Fatalf("expected %q to be rejected", id)
		}
	}
}
