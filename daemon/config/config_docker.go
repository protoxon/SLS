package config

import (
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"net/url"
	"sort"
	"strings"

	"github.com/distribution/reference"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/registry"
	"github.com/protoxon/sls/internal/api"
)

type dockerNetworkInterfaces struct {
	V4 struct {
		Subnet  string `default:"172.60.0.0/16"`
		Gateway string `default:"172.60.0.1"`
	}
	V6 struct {
		Subnet  string `default:"fdba:17c8:6c94::/64"`
		Gateway string `default:"fdba:17c8:6c94::1011"`
	}
}

type DockerNetworkConfiguration struct {
	// The interface that should be used to create the network. Must not conflict
	// with any other interfaces in use by Docker or on the system.
	Interface string `json:"interface" yaml:"interface" default:"172.60.0.1"`

	// The DNS settings for containers.
	Dns []string `default:"[\"1.1.1.1\", \"1.0.0.1\"]"`

	// The name of the network to use. If this network already exists it will not
	// be created. If it is not found, a new network will be created using the interface
	// defined.
	Name       string                  `default:"sls"`
	ISPN       bool                    `yaml:"ispn" default:"false"`
	Driver     string                  `default:"bridge"`
	Mode       string                  `yaml:"network_mode" default:"sls"`
	IsInternal bool                    `yaml:"is_internal" default:"false"`
	EnableICC  bool                    `yaml:"enable_icc" default:"true"`
	NetworkMTU int64                   `yaml:"network_mtu" default:"1500"`
	Interfaces dockerNetworkInterfaces `yaml:"interfaces"`
}

// DnsAddrs parses the configured DNS server addresses into netip.Addr values
// for Moby HostConfig.DNS.
func (n DockerNetworkConfiguration) DnsAddrs() []netip.Addr {
	addrs := make([]netip.Addr, 0, len(n.Dns))
	for _, s := range n.Dns {
		if addr, err := netip.ParseAddr(strings.TrimSpace(s)); err == nil {
			addrs = append(addrs, addr)
		}
	}
	return addrs
}

// DockerConfiguration defines the docker configuration used by the daemon when
// interacting with containers and networks on the system.
type DockerConfiguration struct {
	// Network configuration that should be used when creating a new network
	// for containers run through the daemon.
	Network DockerNetworkConfiguration `json:"network" yaml:"network"`

	// Domainname is the Docker domainname for all containers.
	Domainname string `json:"domainname" yaml:"domainname" default:""`

	// Registries .
	Registries map[string]RegistryConfiguration `json:"registries" yaml:"registries"`

	// TmpfsSize specifies the size for the /tmp directory mounted into containers. Please be
	// aware that Docker utilizes the host's system memory for this value, and that we do not
	// keep track of the space used there, so avoid allocating too much to a server.
	TmpfsSize uint `json:"tmpfs_size" yaml:"tmpfs_size" default:"100"`

	// ContainerPidLimit sets the total number of processes that can be active in a container
	// at any given moment. This is a security concern in shared-hosting environments where a
	// malicious process could create enough processes to cause the host node to run out of
	// available pids and crash.
	ContainerPidLimit int64 `json:"container_pid_limit" yaml:"container_pid_limit" default:"512"`

	// InstallerLimits defines the limits on the installer containers that prevents a server's
	// installation process from unintentionally consuming more resources than expected. This
	// is used in conjunction with the server's defined limits. Whichever value is higher will
	// take precedence in the installer containers.
	InstallerLimits struct {
		Memory int64 `json:"memory" yaml:"memory" default:"4096"`
		Cpu    int64 `json:"cpu" yaml:"cpu" default:"200"`
	} `json:"installer_limits" yaml:"installer_limits"`

	// CpuPeriod is the length of a CFS scheduling window in microseconds. Server
	// quotas scale with it, so the configured CPU limits stay the same. A shorter
	// period reduces the worst case throttle latency at the cost of additional
	// scheduler overhead.
	CpuPeriod int64 `json:"cpu_period" yaml:"cpu_period" default:"100000"`

	// CpuBurst allows containers to bank unused CFS quota within a period and spend
	// it on short spikes without raising their long term CPU limit. Percent sizes the
	// burst relative to a server's quota and is capped at 100 by the kernel. Requires
	// Linux 5.14 or newer, it is skipped silently otherwise.
	CpuBurst struct {
		Enabled bool  `json:"enabled" yaml:"enabled" default:"true"`
		Percent int64 `json:"percent" yaml:"percent" default:"100"`
	} `json:"cpu_burst" yaml:"cpu_burst"`

	// CpuShares is the relative CFS weight of server containers when the host is
	// fully saturated, it limits nothing on an idle host. Zero leaves containers
	// at the engine default. Wings historically set 1024, which cgroup v2 converts
	// to less than half of the default weight, set that value to restore the old
	// bias towards host system services.
	CpuShares int64 `json:"cpu_shares" yaml:"cpu_shares" default:"0"`

	// Overhead controls the memory overhead given to all containers to circumvent certain
	// software such as the JVM not staying below the maximum memory limit.
	Overhead Overhead `json:"overhead" yaml:"overhead"`

	UsePerformantInspect bool `json:"use_performant_inspect" yaml:"use_performant_inspect" default:"true"`

	// Sets the user namespace mode for the container when user namespace remapping option is
	// enabled.
	//
	// If the value is blank, the daemon's user namespace remapping configuration is used,
	// if the value is "host", then the sls containers are started with user namespace
	// remapping disabled
	UsernsMode string `json:"userns_mode" yaml:"userns_mode" default:""`

	LogConfig struct {
		Type   string            `json:"type" yaml:"type" default:"local"`
		Config map[string]string `json:"config" yaml:"config" default:"{\"max-size\":\"5m\",\"max-file\":\"1\",\"compress\":\"false\",\"mode\":\"non-blocking\"}"`
	} `json:"log_config" yaml:"log_config"`

	// ImagePullPolicy controls when images are pulled before a container is created.
	// Always: pull every time. IfNotPresent: pull only if missing locally. Never: require a local image.
	// Schedule: like IfNotPresent on start plus periodic pulls (default policy when omitted).
	ImagePullPolicy ImagePullPolicy `json:"image_pull_policy" yaml:"image_pull_policy" default:"Schedule"`

	// ImagePullSchedule is a five-field cron expression used when ImagePullPolicy is Schedule.
	// If Schedule is selected and this is empty, it defaults to 0 1 1 * * (see DefaultImagePullSchedule).
	ImagePullSchedule string `json:"image_pull_schedule" yaml:"image_pull_schedule" default:"0 1 1 * *"`
}

// CpuPeriodMicroseconds returns the configured CFS period clamped to the range
// the kernel accepts.
func (c DockerConfiguration) CpuPeriodMicroseconds() int64 {
	return min(max(c.CpuPeriod, 1_000), 1_000_000)
}

func (c DockerConfiguration) ContainerLogConfig() container.LogConfig {
	if c.LogConfig.Type == "" {
		return container.LogConfig{}
	}

	return container.LogConfig{
		Type:   c.LogConfig.Type,
		Config: c.LogConfig.Config,
	}
}

// RegistryConfiguration defines the authentication credentials for a given
// Docker registry.
type RegistryConfiguration struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

// Base64 returns the authentication for a given registry as a base64 encoded
// string value.
func (c RegistryConfiguration) Base64() (string, error) {
	b, err := json.Marshal(registry.AuthConfig{
		Username: c.Username,
		Password: c.Password,
	})
	if err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}

// RegistryCredentialsForImage returns registry credentials for an image only
// when the configured registry and image reference share the same registry
// identity.
func (c DockerConfiguration) RegistryCredentialsForImage(img string) (string, *RegistryConfiguration) {
	named, err := reference.ParseNormalizedNamed(img)
	if err != nil {
		return "", nil
	}

	imageDomain := strings.ToLower(reference.Domain(named))
	imagePath := reference.Path(named)
	var matchedRegistry string
	var matchedCredentials RegistryConfiguration
	matchedScore := -1

	for registry, cfg := range c.Registries {
		domain, path, ok := parseDockerRegistryReference(registry)
		if !ok || domain != imageDomain || !registryPathMatchesImage(path, imagePath) {
			continue
		}

		score := len(domain) + len(path)
		if score > matchedScore {
			matchedRegistry = registry
			matchedCredentials = cfg
			matchedScore = score
		}
	}

	if matchedScore == -1 {
		return "", nil
	}

	return matchedRegistry, &matchedCredentials
}

func parseDockerRegistryReference(registry string) (string, string, bool) {
	registry = strings.TrimSpace(registry)
	if registry == "" {
		return "", "", false
	}

	if u, err := url.Parse(registry); err == nil && u.Host != "" {
		p := strings.Trim(u.Path, "/")
		if p == "" || p == "v1" || p == "v2" {
			registry = u.Host
		} else {
			registry = u.Host + "/" + p
		}
	}

	registry = strings.Trim(registry, "/")
	if registry == "" {
		return "", "", false
	}

	hasPath := strings.Contains(registry, "/")
	ref := registry
	if !hasPath {
		ref += "/sls"
	}

	named, err := reference.ParseNormalizedNamed(ref)
	if err != nil {
		return "", "", false
	}

	path := ""
	if hasPath {
		path = reference.Path(named)
	}
	domain := strings.ToLower(reference.Domain(named))
	if domain == "docker.io" && (path == "v1" || path == "v2") {
		path = ""
	}

	return domain, path, true
}

func registryPathMatchesImage(registryPath string, imagePath string) bool {
	if registryPath == "" {
		return true
	}

	return imagePath == registryPath || strings.HasPrefix(imagePath, registryPath+"/")
}

// Overhead controls the memory overhead given to all containers to circumvent certain
// software such as the JVM not staying below the maximum memory limit.
type Overhead struct {
	// Override controls if the overhead limits should be overridden by the values in the config file.
	Override bool `json:"override" yaml:"override" default:"false"`

	// DefaultMultiplier sets the default multiplier for if no Multipliers are able to be applied.
	DefaultMultiplier float64 `json:"default_multiplier" yaml:"default_multiplier" default:"1.05"`

	// Multipliers allows overriding DefaultMultiplier depending on the amount of memory
	// configured for a server.
	//
	// Default values (used if Override is `false`)
	// - Less than 2048 MB of memory, multiplier of 1.15 (15%)
	// - Less than 4096 MB of memory, multiplier of 1.10 (10%)
	// - Otherwise, multiplier of 1.05 (5%) - specified in DefaultMultiplier
	//
	// If the defaults were specified in the config they would look like:
	// ```yaml
	// multipliers:
	//   2048: 1.15
	//   4096: 1.10
	// ```
	Multipliers map[int]float64 `json:"multipliers" yaml:"multipliers"`
}

// Policy is the overhead configuration Controller uses for admission.
func (o Overhead) Policy() api.OverheadPolicy {
	policy := api.OverheadPolicy{
		Override:          o.Override,
		DefaultMultiplier: o.DefaultMultiplier,
	}
	if policy.DefaultMultiplier <= 0 {
		policy.DefaultMultiplier = 1.05
	}
	if len(o.Multipliers) == 0 {
		return policy
	}
	keys := make([]int, 0, len(o.Multipliers))
	for at := range o.Multipliers {
		keys = append(keys, at)
	}
	sort.Ints(keys)
	policy.Steps = make([]api.OverheadStep, 0, len(keys))
	for _, at := range keys {
		policy.Steps = append(policy.Steps, api.OverheadStep{
			AtMB:       int64(at),
			Multiplier: o.Multipliers[at],
		})
	}
	return policy
}

func (o Overhead) GetMultiplier(memoryLimit int64) float64 {
	return api.HardCapMultiplier(memoryLimit, o.Policy())
}
