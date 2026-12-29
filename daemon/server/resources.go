package server

import (
	"sync/atomic"

	"github.com/protoxon/sls/daemon/system"
	"github.com/protoxon/sls/internal/stats"
)

// ResourceUsage defines the current resource usage for a given server instance. If a server is offline you
// should obviously expect memory and CPU usage to be 0. However, disk will always be returned
// since that is not dependent on the server being running to collect that data.
type ResourceUsage struct {
	// Embed the current environment stats into this server specific resource usage struct.
	stats.Stats

	// The current server status.
	State *system.AtomicString `json:"state"`

	// The current disk space being used by the server. This value is not guaranteed to be accurate
	// at all times. It is "manually" set whenever server.Proc() is called. This is kind of just a
	// hacky solution for now to avoid passing events all over the place.
	Disk int64 `json:"disk_bytes"`

	// Max size of the file system
	MaxDisk int64 `json:"disk_max"`

	// The disk usage of the upper directory in the overlay filesystem.
	// This represents the actual disk space this server takes up.
	Overlay int64 `json:"overlay_bytes"`
}

// Proc returns the current resource usage stats for the server instance. This returns
// a copy of the tracked resources.
func (s *Server) Proc() ResourceUsage {
	s.resourcesMu.Lock()
	defer s.resourcesMu.Unlock()
	s.resources.MaxDisk = s.Filesystem().MaxDisk()
	// Store the updated disk usage when requesting process usage.
	atomic.StoreInt64(&s.resources.Disk, s.Filesystem().CachedUsage())
	// Get the physical disk usage
	atomic.StoreInt64(&s.resources.Overlay, s.Filesystem().Overlay().CachedUsage())
	return s.resources
}

// updateStats updates the current stats for the server's resource usage.
func (s *Server) updateStats(next stats.Stats) {
	s.resourcesMu.Lock()
	s.resources.Stats = next
	s.resourcesMu.Unlock()
}

// resetStats resets the usages values to zero, used when a server is stopped to ensure we don't hold
// onto any values incorrectly.
func (s *Server) resetStats() {
	s.resourcesMu.Lock()
	defer s.resourcesMu.Unlock()
	ru := &s.resources

	ru.Memory = 0
	ru.CpuAbsolute = 0
	ru.Uptime = 0
	ru.Network.TxBytes = 0
	ru.Network.RxBytes = 0
}
