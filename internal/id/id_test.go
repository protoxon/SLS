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

func TestNewLengthAndCharset(t *testing.T) {
	id := New()
	if !Valid(id) {
		t.Fatalf("generated id %q is not valid", id)
	}
}

func TestValidPrefix(t *testing.T) {
	for _, id := range []string{"a", "okserv", "okserver0001"} {
		if !ValidPrefix(id) {
			t.Fatalf("expected %q to be a valid prefix", id)
		}
	}
	for _, id := range []string{"", "ok.serv", "I", "aaaaaaaaaaaaa"} {
		if ValidPrefix(id) {
			t.Fatalf("expected %q to be rejected", id)
		}
	}
}
