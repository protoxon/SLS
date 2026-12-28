package server

import (
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/apex/log"
	"github.com/protoxon/sls/daemon/config"
	"github.com/protoxon/sls/daemon/environment"
	"github.com/protoxon/sls/daemon/remote"
)

type CrashHandler struct {
	mu sync.RWMutex

	// Tracks the time of the last server crash event.
	lastCrash time.Time
}

// Returns the time of the last crash for this server instance.
func (cd *CrashHandler) LastCrashTime() time.Time {
	cd.mu.RLock()
	defer cd.mu.RUnlock()

	return cd.lastCrash
}

// Sets the last crash time for a server.
func (cd *CrashHandler) SetLastCrash(t time.Time) {
	cd.mu.Lock()
	cd.lastCrash = t
	cd.mu.Unlock()
}

// Looks at the environment exit state to determine if the process exited cleanly or
// if it was the result of an event that we should try to recover from.
//
// This function assumes it is called under circumstances where a crash is suspected
// of occurring. It will not do anything to determine if it was actually a crash, just
// look at the exit state and check if it meets the criteria of being called a crash
// by the daemon.
//
// If the server is determined to have crashed, a crash report is sent to Controller.
func (s *Server) handleServerCrash() {
	// No point in doing anything here if the server isn't currently offline, there
	// is no reason to do a crash detection event. If the server crash detection is
	// disabled we want to skip anything after this as well.
	crashDetectionEnabled := s.cfg.snapshot().CrashDetectionEnabled
	if s.Environment.State() != environment.ProcessOfflineState || !crashDetectionEnabled {
		if !crashDetectionEnabled {
			s.Log().Debug("server triggered crash detection but handler is disabled for server process")
			s.PublishConsoleOutputFromDaemon("Crash detection is disabled for this instance.")
		}
		return
	}

	exitCode, oomKilled, err := s.Environment.ExitState()
	if err != nil {
		s.Log().WithField("error", err).Warn("failed to get exit state for server process")
		return
	}

	// If the system is not configured to detect a clean exit code as a crash, and the
	// crash is not the result of the program running out of memory, do nothing.
	if exitCode == 0 && !oomKilled && !config.Get().System.CrashDetection.DetectCleanExitAsCrash {
		s.Log().Debug("server exited with successful exit code; system is configured to not detect this as a crash")
		return
	}

	s.PublishConsoleOutputFromDaemon("---------- Detected server process in a crashed state! ----------")
	s.PublishConsoleOutputFromDaemon(fmt.Sprintf("Exit code: %d", exitCode))
	s.PublishConsoleOutputFromDaemon(fmt.Sprintf("Out of memory: %t", oomKilled))

	c := s.crasher.LastCrashTime()
	timeout := config.Get().System.CrashDetection.Timeout

	// If the last crash time was within the last `timeout` seconds we do not want to
	// report another crash. Return so a boot-loop does not flood Controller.
	//
	// If timeout is set to 0, always report the crash.
	if timeout != 0 && !c.IsZero() && c.Add(time.Second*time.Duration(config.Get().System.CrashDetection.Timeout)).After(time.Now()) {
		s.PublishConsoleOutputFromDaemon("Skipping crash report, last crash occurred less than " + strconv.Itoa(timeout) + " seconds ago.")
		return
	}

	s.crasher.SetLastCrash(time.Now())

	// Build crash reason
	reason := fmt.Sprintf("Server process exited with code %d", exitCode)
	if oomKilled {
		reason = "Server process was killed due to out of memory"
	}

	// Send crash report to controller
	crashData := remote.CrashData{
		Reason:    reason,
		ExitCode:  int32(exitCode),
		Timestamp: time.Now(),
	}

	if err := s.client.CrashReport(s.ctx, crashData, s.id); err != nil {
		log.WithError(err).Warnf("Failed to send crash report for server %s", s.ID())
	}
}
