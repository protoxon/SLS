package remote

import (
	"testing"

	"github.com/protoxon/sls/daemon/models"
	orasclient "github.com/protoxon/sls/daemon/oras/client"
)

func TestSyncRegistryIfChangedSkipsSameRevision(t *testing.T) {
	orasclient.ApplySnapshot(models.RegistrySnapshot{Revision: "abc"})
	t.Cleanup(func() { orasclient.ApplySnapshot(models.RegistrySnapshot{}) })
	c := &client{}
	if err := c.SyncRegistryIfChanged(t.Context(), "abc"); err != nil {
		t.Fatal(err)
	}
	if err := c.SyncRegistryIfChanged(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
}
