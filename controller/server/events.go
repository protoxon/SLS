package server

import (
	"github.com/protoxon/sls/internal/events"
)

const (
	StatusEvent  = "status"
	CrashEvent   = "crash"
	DeletedEvent = "deleted"
	InstallEvent = "install"

	InstallStatusInstalling = "installing"
	InstallStatusCompleted  = "completed"
	InstallStatusFailed     = "failed"
)

// HandleInstallStatus publishes an install phase on the server and global event buses.
func (s *Server) HandleInstallStatus(phase string) {
	s.PublishEvent(InstallEvent, phase)
}

// Events returns the server's emitter instance.
func (s *Server) Events() *events.Bus {
	s.emitterLock.Lock()
	defer s.emitterLock.Unlock()

	if s.emitter == nil {
		s.emitter = events.NewBus()
	}

	return s.emitter
}

// PublishEvent publishes an event to the server's event bus and the global event bus.
func (s *Server) PublishEvent(event string, payload any) {
	s.Events().Publish(event, payload)
	// wrap the global event with the servers id
	s.GlobalEvents().Publish(event, struct {
		ServerID string      `json:"server_id"`
		Payload  interface{} `json:"payload"`
	}{
		ServerID: s.id,
		Payload:  payload,
	})
}

// Events returns the server managers emitter instance.
func (m *Manager) Events() *events.Bus {
	m.emitterLock.Lock()
	defer m.emitterLock.Unlock()

	if m.emitter == nil {
		m.emitter = events.NewBus()
	}

	return m.emitter
}
