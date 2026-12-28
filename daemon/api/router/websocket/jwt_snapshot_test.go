package websocket

import (
	"testing"
	"time"

	"github.com/gbrlsnchs/jwt/v3"
	"github.com/protoxon/sls/daemon/server"
)

func TestValidJwtReturnsSnapshotForPermissionChecks(t *testing.T) {
	s, err := server.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.SetIDForTest("abc")
	h := &Handler{server: s}

	first := &Claims{
		Payload:     jwt.Payload{ExpirationTime: jwt.NumericDate(time.Now().Add(time.Minute))},
		Scope:       "websocket",
		ServerUUID:  "abc",
		Permissions: []string{PermissionConnect},
	}
	h.setClaims(first)

	snap, err := h.validJwt()
	if err != nil {
		t.Fatal(err)
	}
	if snap.Has(PermissionSendCommand) {
		t.Fatal("connect-only snapshot should not grant command permission")
	}

	h.setClaims(&Claims{
		Payload:     jwt.Payload{ExpirationTime: jwt.NumericDate(time.Now().Add(time.Minute))},
		Scope:       "websocket",
		ServerUUID:  "abc",
		Permissions: []string{PermissionConnect, PermissionSendCommand},
	})
	if snap.Has(PermissionSendCommand) {
		t.Fatal("permission checks must use the snapshot taken for this message")
	}

	later, err := h.validJwt()
	if err != nil {
		t.Fatal(err)
	}
	if !later.Has(PermissionSendCommand) {
		t.Fatal("a later snapshot should see the refreshed token")
	}
}
