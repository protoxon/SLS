package server

import (
	"path/filepath"

	"github.com/protoxon/sls/daemon/config"
	"github.com/protoxon/sls/daemon/environment"
	"github.com/protoxon/sls/daemon/server/filesystem"
)

// Mount To avoid confusion when working with mounts, assume that a server.Mount has not been properly
// cleaned up and had the paths set. An environment.Mount should only be returned with valid paths
// that have been checked.
type Mount environment.Mount

// Mounts Returns the default container mounts for the server instance. This includes the data directory
// for the server. Previously this would also mount in host timezone files, however we've moved from
// that approach to just setting `TZ=Timezone` environment values in containers which should work
// in most scenarios.
func (s *Server) Mounts() []environment.Mount {
	m := []environment.Mount{
		{
			Default:  true,
			Target:   "/home/container",
			Source:   s.Filesystem().Path(),
			ReadOnly: false,
		},
	}

	cfg := config.Get()

	// Handle mounting a generated `/etc/passwd` if the feature is enabled.
	if cfg.System.Passwd.Enable {
		s.Log().WithField("source_path", cfg.System.Passwd.Directory).Info("mouting generated /etc/{group,passwd} to workaround UID/GID issues")
		m = append(m, environment.Mount{
			Source:   filepath.Join(cfg.System.Passwd.Directory, "group"),
			Target:   "/etc/group",
			ReadOnly: true,
		})
		m = append(m, environment.Mount{
			Source:   filepath.Join(cfg.System.Passwd.Directory, "passwd"),
			Target:   "/etc/passwd",
			ReadOnly: true,
		})
	}

	if cfg.System.MachineID.Enable {
		// Hytale wants a machine-id in order to encrypt tokens for the server.
		// So add a mount to `/etc/machine-id` to a source that contains the
		// server's ID.
		m = append(m, environment.Mount{
			Source:   filepath.Join(cfg.System.MachineID.Directory, s.ID()),
			Target:   "/etc/machine-id",
			ReadOnly: true,
		})
	}

	// Include custom mounts (validated against AllowedMounts) and volume mounts (validated against data/state/volumes only).
	return append(append(m, s.customMounts()...), s.volumeMounts()...)
}

func (s *Server) volumeMounts() []environment.Mount {
	volMounts := s.Config().VolumeMounts
	if len(volMounts) == 0 {
		return nil
	}
	out := make([]environment.Mount, len(volMounts))
	for i := range volMounts {
		out[i] = environment.Mount(volMounts[i])
	}
	return out
}

// Returns the custom mounts for a given server after verifying that they are within a list of
// allowed mount points for the node.
func (s *Server) customMounts() []environment.Mount {
	var mounts []environment.Mount
	allowed := config.Get().System.AllowedMounts

	for _, mount := range s.Config().Mounts {
		source, err := filepath.Abs(filepath.Clean(mount.Source))
		if err != nil {
			s.Log().WithError(err).WithField("mount_source", mount.Source).Warn("rejecting custom mount: cannot resolve absolute path")
			continue
		}

		target := filepath.Clean(mount.Target)
		if target == "." {
			target = "/"
		}

		if !isSourceAllowed(source, allowed) {
			s.Log().WithField("mount_source", source).Warn("rejecting custom mount: source outside allowed paths")
			continue
		}

		mounts = append(mounts, environment.Mount{
			Source:   source,
			Target:   target,
			ReadOnly: mount.ReadOnly,
		})
	}

	return mounts
}

func isSourceAllowed(source string, allowed []string) bool {
	if len(allowed) == 0 {
		return false
	}

	for _, root := range allowed {
		if root == "" {
			continue
		}

		absoluteRoot, err := filepath.Abs(filepath.Clean(root))
		if err != nil {
			continue
		}

		if filesystem.WithinPath(source, absoluteRoot) {
			return true
		}
	}

	return false
}
