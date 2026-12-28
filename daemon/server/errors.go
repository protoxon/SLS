package server

import (
	"emperror.dev/errors"
	"github.com/protoxon/sls/daemon/system"
)

var (
	ErrIsRunning                    = system.ExpectedError(errors.NewPlain("server is running"))
	ErrIsPaused                     = system.ExpectedError(errors.NewPlain("server is paused"))
	ErrSuspended                    = errors.New("server is currently in a suspended state")
	ErrInvalidServerConfig          = errors.Sentinel("invalid server configuration")
	ErrServerFolderNotFound         = errors.Sentinel("server folder not found")
	ErrInstalledServerArtifactInUse = errors.New("servers are currently using the installed server artifact")
	ErrSnapshotInProgress           = errors.Sentinel("snapshot in progress")
)

type serverDoesNotExist struct{}

func (e *serverDoesNotExist) Error() string {
	return "server does not exist on remote system"
}

func IsServerDoesNotExistError(err error) bool {
	var target *serverDoesNotExist
	return errors.As(err, &target)
}
