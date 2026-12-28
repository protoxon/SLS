package docker

import (
	"net"
	"testing"

	"github.com/moby/moby/client"
)

func TestClearStreamKeepsNewerAttach(t *testing.T) {
	local, remote := net.Pipe()
	t.Cleanup(func() {
		_ = local.Close()
		_ = remote.Close()
	})
	newerLocal, newerRemote := net.Pipe()
	t.Cleanup(func() {
		_ = newerLocal.Close()
		_ = newerRemote.Close()
	})

	oldStream := &client.HijackedResponse{Conn: local}
	newStream := &client.HijackedResponse{Conn: newerLocal}
	e := &Environment{}
	e.SetStream(oldStream)
	e.SetStream(newStream)
	e.clearStream(oldStream)
	if !e.IsAttached() {
		t.Fatal("expected the newer stream to remain attached")
	}
	e.clearStream(newStream)
	if e.IsAttached() {
		t.Fatal("expected the matching stream to be cleared")
	}
}
