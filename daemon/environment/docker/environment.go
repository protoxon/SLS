package docker

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"emperror.dev/errors"
	"github.com/apex/log"
	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/client"
	"github.com/protoxon/sls/daemon/environment"
	"github.com/protoxon/sls/daemon/system"
	"github.com/protoxon/sls/internal/events"
	"github.com/protoxon/sls/internal/process"
	"golang.org/x/sys/unix"
)

type Metadata struct {
	Image string
	Stop  process.ProcessStopConfiguration
}

// Ensure that the Docker environment is always implementing all the methods
// from the base environment interface.
var _ environment.ProcessEnvironment = (*Environment)(nil)

type Environment struct {
	mu sync.RWMutex

	// The public identifier for this environment. In this case it is the Docker container
	// name that will be used for all instances created under it.
	Id string

	// The environment configuration.
	Configuration *environment.Configuration

	meta *Metadata

	// The Docker client being used for this instance.
	client *client.Client

	// Controls the hijacked response stream which exists only when we're attached to
	// the running container instance.
	stream *client.HijackedResponse

	// Holds the stats stream used by the polling commands so that we can easily close it out.
	stats io.ReadCloser

	emitter *events.Bus

	logCallbackMx sync.Mutex
	logCallback   func([]byte)

	// Tracks the environment state.
	st *system.AtomicString

	cmdWriteOnce sync.Once
	cmdWriteSem  chan struct{}

	// Tracks how often the attached stream has ended while the container kept
	// running, guarded by mu.
	reattachedAt    time.Time
	reattachedCount int

	cgroupMu   sync.Mutex
	cgroupPath string
	cpuLast    uint64
	cgroupWarn bool
}

// New creates a new base Docker environment. The ID passed through will be the
// ID that is used to reference the container from here on out. This should be
// unique per-server (we use the UUID by default). The container does not need
// to exist at this point.
func New(id string, m *Metadata, c *environment.Configuration) (*Environment, error) {
	cli, err := environment.Docker()
	if err != nil {
		return nil, err
	}

	e := &Environment{
		Id:            id,
		Configuration: c,
		meta:          m,
		client:        cli,
		st:            system.NewAtomicString(environment.ProcessOfflineState),
		emitter:       events.NewBus(),
	}

	return e, nil
}

func (e *Environment) log() *log.Entry {
	return log.WithField("environment", e.Type()).WithField("container_id", e.Id)
}

func (e *Environment) Type() string {
	return "docker"
}

// SetStream sets the current stream value from the Docker client. If a nil
// value is provided we assume that the stream is no longer operational and the
// instance is effectively offline.
func (e *Environment) SetStream(s *client.HijackedResponse) {
	e.mu.Lock()
	e.stream = s
	e.mu.Unlock()
}

// clearStream clears e.stream only if it still points to target, avoiding
// clearing a newer stream set by a subsequent Attach.
func (e *Environment) clearStream(target *client.HijackedResponse) {
	e.mu.Lock()
	if e.stream == target {
		e.stream = nil
	}
	e.mu.Unlock()
}

// closeStream detaches and closes the currently attached stream, if any.
func (e *Environment) closeStream() {
	e.mu.Lock()
	stream := e.stream
	e.stream = nil
	e.mu.Unlock()
	if stream != nil {
		stream.Close()
	}
}

// IsAttached determines if this process is currently attached to the
// container instance by checking if the stream is nil or not.
func (e *Environment) IsAttached() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.stream != nil
}

// Events returns an event bus for the environment.
func (e *Environment) Events() *events.Bus {
	return e.emitter
}

// Exists determines if the container exists in this environment. The ID passed
// through should be the server UUID since containers are created utilizing the
// server UUID as the name and docker will work fine when using the container
// name as the lookup parameter in addition to the longer ID auto-assigned when
// the container is created.
func (e *Environment) Exists() (bool, error) {
	_, err := e.ContainerInspect(context.Background())
	if err != nil {
		// If this error is because the container instance wasn't found via Docker we
		// can safely ignore the error and just return false.
		if cerrdefs.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// IsRunning determines if the server's docker container is currently running
// and not paused. If the container is paused, state is synced to ProcessPausedState
// and false is returned. If there is no container present, an error will be raised.
//
// You can confirm if the instance wasn't found by using cerrdefs.IsNotFound.
func (e *Environment) IsRunning(ctx context.Context) (bool, error) {
	c, err := e.ContainerInspect(ctx)
	if err != nil {
		return false, err
	}
	if c.State == nil {
		return false, nil
	}
	if c.State.Paused {
		e.SetState(environment.ProcessPausedState)
		return false, nil
	}
	return c.State.Running, nil
}

// ExitState returns the container exit state, the exit code and whether or not
// the container was killed by the OOM killer.
func (e *Environment) ExitState() (uint32, bool, error) {
	c, err := e.ContainerInspect(context.Background())
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return 1, false, nil
		}
		return 0, false, errors.WrapIf(err, "environment/docker: failed to inspect container")
	}
	if c.State == nil {
		return 1, false, nil
	}
	return uint32(c.State.ExitCode), c.State.OOMKilled, nil
}

// Config returns the environment configuration allowing a process to make
// modifications of the environment on the fly.
func (e *Environment) Config() *environment.Configuration {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return e.Configuration
}

// SetStopConfiguration sets the stop configuration for the environment.
func (e *Environment) SetStopConfiguration(c process.ProcessStopConfiguration) {
	e.mu.Lock()
	e.meta.Stop = c
	e.mu.Unlock()
}

func (e *Environment) SetImage(i string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.meta.Image = i
}

func (e *Environment) State() string {
	return e.st.Load()
}

// SetState sets the state of the environment. This emits an event that server's
// can hook into to take their own actions and track their own state based on
// the environment.
func (e *Environment) SetState(state string) {
	if state != environment.ProcessOfflineState &&
		state != environment.ProcessStartingState &&
		state != environment.ProcessRunningState &&
		state != environment.ProcessStoppingState &&
		state != environment.ProcessPausedState {
		panic(errors.New(fmt.Sprintf("invalid server state received: %s", state)))
	}

	// Emit the event to any listeners that are currently registered.
	if e.State() != state {
		// If the state changed make sure we update the messages tracking to note that.
		e.st.Store(state)
		e.Events().Publish(environment.StateChangeEvent, state)
	}
}

// SetStateIf atomically transitions the environment from expected to state and
// publishes a state change event only when the transition succeeds.
func (e *Environment) SetStateIf(expected, state string) bool {
	if state != environment.ProcessOfflineState &&
		state != environment.ProcessStartingState &&
		state != environment.ProcessRunningState &&
		state != environment.ProcessStoppingState &&
		state != environment.ProcessPausedState {
		panic(errors.New(fmt.Sprintf("invalid server state received: %s", state)))
	}
	if expected == state {
		return e.State() == state
	}
	if !e.st.CompareAndSwap(expected, state) {
		return false
	}
	e.Events().Publish(environment.StateChangeEvent, state)
	return true
}

func (e *Environment) SetLogCallback(f func([]byte)) {
	e.logCallbackMx.Lock()
	defer e.logCallbackMx.Unlock()

	e.logCallback = f
}

// EnterMountNamespace switches the current goroutine into the container's mount namespace.
// It returns a cleanup function that restores the original namespace.
func (e *Environment) EnterMountNamespace() (func(), error) {
	// Inspect the container to get its PID
	inspected, err := e.ContainerInspect(context.Background())
	if err != nil {
		return nil, fmt.Errorf("failed to inspect container: %w", err)
	}
	if inspected.State == nil {
		return nil, fmt.Errorf("container is not running")
	}

	pid := inspected.State.Pid
	if pid == 0 {
		return nil, fmt.Errorf("container is not running")
	}

	// Open the container's mount namespace
	nsPath := fmt.Sprintf("/proc/%d/ns/mnt", pid)
	fd, err := os.Open(nsPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open container mount ns: %w", err)
	}

	// Save current namespace so we can restore it later
	origNS, err := os.Open("/proc/self/ns/mnt")
	if err != nil {
		fd.Close()
		return nil, fmt.Errorf("failed to open current mount ns: %w", err)
	}

	// Enter container namespace
	if err := unix.Setns(int(fd.Fd()), unix.CLONE_NEWNS); err != nil {
		fd.Close()
		origNS.Close()
		return nil, fmt.Errorf("failed to setns: %w", err)
	}

	// Return cleanup function
	cleanup := func() {
		unix.Setns(int(origNS.Fd()), unix.CLONE_NEWNS)
		fd.Close()
		origNS.Close()
	}

	return cleanup, nil
}
