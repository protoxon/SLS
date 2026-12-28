package system

import (
	"context"
	"testing"
	"time"

	"emperror.dev/errors"
)

func TestLockerCannotBeAcquiredAfterDestroy(t *testing.T) {
	l := NewLocker()
	l.Destroy()

	var acquireErr, tryErr error
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("unexpected panic: %v", rec)
		}
	}()
	acquireErr = l.Acquire()
	tryErr = l.TryAcquire(context.Background())
	if !errors.Is(acquireErr, ErrLockerDestroyed) {
		t.Fatalf("Acquire: got %v", acquireErr)
	}
	if !errors.Is(tryErr, ErrLockerDestroyed) {
		t.Fatalf("TryAcquire: got %v", tryErr)
	}
	if l.IsLocked() {
		t.Fatal("expected destroyed locker to be unlocked")
	}
}

func TestLockerDestroyIsIdempotent(t *testing.T) {
	l := NewLocker()
	if err := l.Acquire(); err != nil {
		t.Fatal(err)
	}
	l.Destroy()
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("Destroy panicked: %v", rec)
		}
	}()
	l.Destroy()

	if l.IsLocked() {
		t.Fatal("expected destroyed locker to be unlocked")
	}
	l.Release()
}

// A caller waiting for the lock gives up when the locker is destroyed.
func TestLockerWaitersAreReleasedOnDestroy(t *testing.T) {
	l := NewLocker()
	if err := l.Acquire(); err != nil {
		t.Fatal(err)
	}

	errs := make(chan error, 1)
	go func() {
		errs <- l.TryAcquire(context.Background())
	}()

	time.Sleep(50 * time.Millisecond)
	l.Destroy()

	select {
	case err := <-errs:
		if !errors.Is(err, ErrLockerDestroyed) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("expected the waiting caller to return once the locker was destroyed")
	}
	if l.IsLocked() {
		t.Fatal("expected destroyed locker to be unlocked")
	}
}
