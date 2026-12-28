package server

import (
	"context"
	"errors"
	"testing"

	"github.com/protoxon/sls/daemon/environment"
)

// notifyClient records whether each Controller report got a live context.
type notifyClient struct {
	recordingClient
	deletedErr, phaseErr error
	deleted, phased      bool
	deletedReason        string
}

func (c *notifyClient) ServerDeleted(ctx context.Context, _, reason string) error {
	c.deleted, c.deletedErr, c.deletedReason = true, ctx.Err(), reason
	return ctx.Err()
}

// orderClient fails the test assertion data if Controller is told the server
// is gone before the container has been removed.
type orderClient struct {
	notifyClient
	env                  *reportEnv
	deletedBeforeDestroy bool
}

func (c *orderClient) ServerDeleted(ctx context.Context, id, reason string) error {
	if c.env == nil || !c.env.destroyed {
		c.deletedBeforeDestroy = true
	}
	return c.notifyClient.ServerDeleted(ctx, id, reason)
}

func TestDeleteNotifiesControllerAfterContainerRemoved(t *testing.T) {
	env := &reportEnv{state: environment.ProcessOfflineState}
	rec := &orderClient{env: env}
	s, err := New(rec)
	if err != nil {
		t.Fatal(err)
	}
	s.id = "abc"
	s.Environment = env
	removed := false
	s.Remove = func() { removed = true }

	if err := s.delete(""); err != nil {
		t.Fatal(err)
	}
	if !env.destroyed {
		t.Fatal("container was not removed")
	}
	if rec.deletedBeforeDestroy {
		t.Fatal("controller was notified before the container was removed")
	}
	if !rec.deleted {
		t.Fatal("controller was not notified")
	}
	if !removed {
		t.Fatal("server was not removed")
	}
}

func TestDeleteKeepsAllocationWhenContainerRemoveFails(t *testing.T) {
	rec := &notifyClient{}
	env := &reportEnv{
		state:      environment.ProcessOfflineState,
		destroyErr: errors.New("removal of container is already in progress"),
	}
	s, err := New(rec)
	if err != nil {
		t.Fatal(err)
	}
	s.id = "abc"
	s.Environment = env
	removed := false
	s.Remove = func() { removed = true }

	err = s.delete("start failed: address already in use")
	if err == nil {
		t.Fatal("expected container removal to fail the delete")
	}
	if rec.deleted {
		t.Fatal("controller was notified even though the container is still present")
	}
	if removed {
		t.Fatal("server was removed from the daemon while its container remains")
	}
}

func TestDeleteAfterFailureReportsReason(t *testing.T) {
	rec := &notifyClient{}
	s, err := New(rec)
	if err != nil {
		t.Fatal(err)
	}
	s.id = "abc"
	s.Environment = &reportEnv{state: environment.ProcessOfflineState}
	removed := false
	s.Remove = func() { removed = true }

	s.deleteAfterFailure(PowerActionStart, errors.New("failed to mount filesystem: invalid argument"))

	if !removed {
		t.Fatal("server was not removed")
	}
	if want := "start failed: failed to mount filesystem: invalid argument"; rec.deletedReason != want {
		t.Fatalf("reason = %q, want %q", rec.deletedReason, want)
	}
}

func (c *notifyClient) SetInstallationStatus(ctx context.Context, _ string, _ string) error {
	c.phased, c.phaseErr = true, ctx.Err()
	return ctx.Err()
}

func TestControllerReportsOutliveServerContext(t *testing.T) {
	rec := &notifyClient{}
	s, err := New(rec)
	if err != nil {
		t.Fatal(err)
	}
	s.id = "abc"
	s.Environment = &reportEnv{state: environment.ProcessOfflineState}
	s.CtxCancel()

	if err := s.SyncInstallState(InstallStatusFailed); err != nil {
		t.Fatalf("install phase report after cancel: %v", err)
	}
	s.CleanupForDestroy("")

	if !rec.phased || rec.phaseErr != nil {
		t.Fatalf("install phase report: sent=%v ctx err=%v", rec.phased, rec.phaseErr)
	}
	if !rec.deleted || rec.deletedErr != nil {
		t.Fatalf("deletion report: sent=%v ctx err=%v", rec.deleted, rec.deletedErr)
	}
}
