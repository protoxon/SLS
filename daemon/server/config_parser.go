package server

import (
	"encoding/json"
	"os"
	"runtime"

	"emperror.dev/errors"
	"github.com/gammazero/workerpool"
	"github.com/protoxon/sls/daemon/parser"
)

// buildServerDataJSON creates a JSON structure containing server information
// that can be used to resolve {{server.X}} placeholders in configuration files.
// The structure matches the format expected by placeholders like:
// - {{server.build.default.port}} -> build.default.port
// - {{server.build.default.ip}} -> build.default.ip
// - {{server.build.memory}} -> build.memory
func (s *Server) buildServerDataJSON() ([]byte, error) {
	cfg := s.cfg.snapshot()

	serverData := map[string]interface{}{
		"build": map[string]interface{}{
			"default": map[string]interface{}{
				"ip":   cfg.Allocations.DefaultMapping.Ip,
				"port": cfg.Allocations.DefaultMapping.Port,
			},
			"memory":       cfg.Build.MemoryLimit,
			"memory_limit": cfg.Build.MemoryLimit,
			"swap":         cfg.Build.Swap,
			"cpu":          cfg.Build.CpuLimit,
			"cpu_limit":    cfg.Build.CpuLimit,
			"disk":         cfg.Build.DiskSpace,
			"disk_space":   cfg.Build.DiskSpace,
			"io_weight":    cfg.Build.IoWeight,
		},
	}

	return json.Marshal(serverData)
}

// UpdateConfigurationFiles updates all the defined configuration files for
// a server automatically to ensure that they always use the specified values.
func (s *Server) UpdateConfigurationFiles() {
	pool := workerpool.New(runtime.NumCPU())

	s.Log().Debug("acquiring process configuration files...")
	proc := s.ProcessConfiguration()
	if proc == nil {
		s.Log().Warn("skipping configuration file update because process configuration is missing")
		return
	}
	files := proc.ConfigurationFiles
	s.Log().Debug("acquired process configuration files")

	// Build server data JSON once for all files
	serverData, err := s.buildServerDataJSON()
	if err != nil {
		s.Log().WithError(err).Error("failed to build server data for configuration placeholders")
		// Continue with nil server data - placeholders will be left as-is
		serverData = nil
	}

	for _, cf := range files {
		raw, err := json.Marshal(cf)
		if err != nil {
			s.Log().WithField("file_name", cf.FileName).WithField("error", err).Error("failed to encode configuration file")
			continue
		}
		var f parser.ConfigurationFile
		if err := json.Unmarshal(raw, &f); err != nil {
			s.Log().WithField("file_name", cf.FileName).WithField("error", err).Error("failed to decode configuration file")
			continue
		}

		pool.Submit(func() {
			// Carry on with the other files if updating this one panics.
			defer func() {
				if r := recover(); r != nil {
					s.Log().WithField("file_name", f.FileName).WithField("panic", r).Error("recovered from panic while updating configuration file")
				}
			}()

			if f.Parser == parser.File {
				if _, err := s.Filesystem().StatInfo(f.FileName); errors.Is(err, os.ErrNotExist) {
					s.Log().WithField("file_name", f.FileName).Debug("skipping text configuration file that does not exist yet")
					return
				}
			}

			file, err := s.Filesystem().Touch(f.FileName, os.O_RDWR|os.O_CREATE)
			if err != nil {
				s.Log().WithField("file_name", f.FileName).WithField("error", err).Error("failed to open file for configuration")
				return
			}
			closed := false
			defer func() {
				if !closed {
					_ = file.Close()
				}
			}()

			if err := f.Parse(file, serverData); err != nil {
				s.Log().WithField("error", err).Error("failed to parse and update server configuration file")
			}
			closed = true
			if err := file.Close(); err != nil {
				s.Log().WithField("file_name", f.FileName).WithField("error", err).Error("failed to close configuration file")
			}
			if err := s.Filesystem().Chown(f.FileName); err != nil {
				s.Log().WithField("file_name", f.FileName).WithField("error", err).Warn("failed to set the owner of configuration file")
			}

			s.Log().WithField("file_name", f.FileName).Debug("finished processing server configuration file")
		})
	}

	pool.StopWait()
}
