package api

import "testing"

func TestNormalizeSnapshotMode(t *testing.T) {
	linked, err := NormalizeSnapshotMode("")
	if err != nil || linked != SnapshotModeLinked {
		t.Fatalf("empty: %q %v", linked, err)
	}
	linked, err = NormalizeSnapshotMode("  linked  ")
	if err != nil || linked != SnapshotModeLinked {
		t.Fatalf("linked: %q %v", linked, err)
	}
	full, err := NormalizeSnapshotMode(SnapshotModeFull)
	if err != nil || full != SnapshotModeFull {
		t.Fatalf("full: %q %v", full, err)
	}
	if _, err := NormalizeSnapshotMode("tree"); err != ErrSnapshotMode {
		t.Fatalf("unknown: %v", err)
	}
}
