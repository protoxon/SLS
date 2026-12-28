package remote

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/apex/log"
	"github.com/protoxon/sls/daemon/config"
	"github.com/protoxon/sls/daemon/models"
	"github.com/protoxon/sls/daemon/oras/store"
	"github.com/protoxon/sls/internal/api"
	"github.com/protoxon/sls/internal/httpunix"
)

type Client interface {
	Register(ctx context.Context) error
	Start()
	Heartbeat(ctx context.Context)
	Disconnect(ctx context.Context)
	StatusUpdate(ctx context.Context, status string, id string) error // Sends a server status update
	CrashReport(ctx context.Context, data CrashData, id string) error // Sends a server crash report
	ServerDeleted(ctx context.Context, id, reason string) error       // Sends a server deleted event
	GetServers(context context.Context, perPage int) ([]models.ServerConfiguration, error)
	GetServerConfiguration(ctx context.Context, uuid string) (models.ServerConfiguration, error)
	GetInstallationScript(ctx context.Context, serverId string) (InstallationScript, error)
	SetInstallationStatus(ctx context.Context, uuid string, phase string) error
	GetRegistry(ctx context.Context) (models.RegistrySnapshot, error)
	SyncRegistry(ctx context.Context) error
	SyncRegistryIfChanged(ctx context.Context, revision string) error
	SetOnConnected(callback func(context.Context))
	SetVolumeStore(st *store.Store)
	ReportSnapshot(ctx context.Context, ev api.SnapshotProgress) error
}

type client struct {
	httpClient  *http.Client
	baseUrl     string
	token       string
	maxAttempts int
	ctx         context.Context
	cancel      context.CancelFunc
	onConnected func(context.Context)
	volumes     *store.Store
	mu          sync.RWMutex
}

// New returns a new HTTP request client that is used for making authenticated
// requests to the node
func New(base string, opts ...ClientOption) Client {
	ctx, cancel := context.WithCancel(context.Background())
	timeout := 15 * time.Second
	if cfg := config.Get(); cfg != nil && cfg.RemoteQuery.Timeout > 0 {
		timeout = time.Second * time.Duration(cfg.RemoteQuery.Timeout)
	}
	c := client{
		baseUrl: base,
		httpClient: &http.Client{
			Timeout: timeout,
		},
		maxAttempts: 0,
		ctx:         ctx,
		cancel:      cancel,
	}
	for _, opt := range opts {
		opt(&c)
	}

	return &c
}

// NewFromConfig dials remote.url. When remote.socket is set, requests use that
// Unix socket and the URL host stays a normal HTTP origin.
func NewFromConfig() Client {
	cfg := config.Get()
	opts := []ClientOption{WithCredentials(cfg.RemoteApi.Token)}
	timeout := 15 * time.Second
	if cfg.RemoteQuery.Timeout > 0 {
		timeout = time.Second * time.Duration(cfg.RemoteQuery.Timeout)
	}
	if socket := cfg.RemoteApi.Socket.ActivePath(); socket != "" {
		opts = append(opts, WithHttpClient(httpunix.Client(socket, timeout)))
	}
	return New(cfg.RemoteApi.Url, opts...)
}

// Start registers with Controller and begins heartbeats. Call this after
// SetOnConnected so the first successful register can sync servers.
func (c *client) Start() {
	go func() {
		registerCtx, registerCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer registerCancel()
		if err := c.Register(registerCtx); err != nil {
			log.WithError(err).Debug("initial registration attempt failed, will retry on heartbeat")
		}
	}()
	c.StartHeartbeats()
}

// SetOnConnected sets the callback to be executed when the node successfully connects.
// If the node is already connected, the callback runs immediately.
func (c *client) SetOnConnected(callback func(context.Context)) {
	c.mu.Lock()
	c.onConnected = callback
	c.mu.Unlock()
	if callback != nil && connected.Load() {
		callback(c.ctx)
	}
}

func (c *client) notifyConnected(ctx context.Context) {
	c.mu.RLock()
	callback := c.onConnected
	c.mu.RUnlock()
	if callback != nil {
		callback(ctx)
	}
}

// SetVolumeStore is the cache Register writes the blueprint artifact list into.
func (c *client) SetVolumeStore(st *store.Store) {
	c.mu.Lock()
	c.volumes = st
	c.mu.Unlock()
}

// WithCredentials sets the credentials to use when making request to the remote
// API endpoint.
func WithCredentials(token string) ClientOption {
	return func(c *client) {
		c.token = token
	}
}

// WithHttpClient sets the underlying HTTP client instance to use when making
// requests to controller API.
func WithHttpClient(httpClient *http.Client) ClientOption {
	return func(c *client) {
		c.httpClient = httpClient
	}
}
