package server

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/protoxon/sls/daemon/environment"
	"github.com/protoxon/sls/daemon/remote"
	"github.com/protoxon/sls/internal/events"
	"github.com/protoxon/sls/internal/process"
)

// stateEnvironment is an environment that records the states it is set to.
type stateEnvironment struct {
	environment.ProcessEnvironment
	mu     sync.Mutex
	state  string
	states []string
}

func (e *stateEnvironment) State() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state
}

func (e *stateEnvironment) SetState(st string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.state = st
	e.states = append(e.states, st)
}

func (e *stateEnvironment) SetStateIf(from, to string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != from {
		return false
	}
	e.state = to
	e.states = append(e.states, to)
	return true
}

func (e *stateEnvironment) WaitForStop(context.Context, time.Duration, bool) error {
	return nil
}

func (e *stateEnvironment) Events() *events.Bus { return events.NewBus() }

func TestConsoleOutputDoesNotChangeState(t *testing.T) {
	for _, st := range []string{environment.ProcessStartingState, environment.ProcessRunningState} {
		t.Run(st, func(t *testing.T) {
			s, err := New(nil)
			if err != nil {
				t.Fatal(err)
			}
			env := &stateEnvironment{state: st}
			s.Environment = env
			s.procConfig = &process.ProcessConfiguration{}
			s.procConfig.Stop.Type = remote.ProcessStopCommand
			s.procConfig.Stop.Value = "stop"

			// Output that matches the stop command.
			for i := 0; i < 3; i++ {
				s.onConsoleOutput([]byte("stop"))
			}

			if env.State() != st {
				t.Fatalf("expected server to remain %s, got %s (transitions: %v)", st, env.State(), env.states)
			}
		})
	}
}
