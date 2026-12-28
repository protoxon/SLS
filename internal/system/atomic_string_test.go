package system

import "testing"

func TestAtomicStringCompareAndSwap(t *testing.T) {
	s := NewAtomicString("starting")
	if !s.CompareAndSwap("starting", "running") {
		t.Fatal("expected swap from starting to running to succeed")
	}
	if s.Load() != "running" {
		t.Fatalf("got %s", s.Load())
	}
	if s.CompareAndSwap("starting", "offline") {
		t.Fatal("expected swap from starting to fail after the value changed")
	}
	if s.Load() != "running" {
		t.Fatalf("got %s", s.Load())
	}
}
