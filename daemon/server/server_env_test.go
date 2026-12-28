package server

import (
	"testing"

	"github.com/protoxon/sls/daemon/config"
)

func TestGetEnvironmentVariablesIncludesServerPort(t *testing.T) {
	prev := config.Get()
	config.Set(&config.Configuration{
		System: config.SystemConfiguration{Timezone: "UTC"},
	})
	t.Cleanup(func() { config.Set(prev) })

	s := &Server{}
	s.cfg.Invocation = "java -jar server.jar"
	s.cfg.Build.MemoryLimit = 2048
	s.cfg.Allocations.DefaultMapping.Ip = "10.0.0.5"
	s.cfg.Allocations.DefaultMapping.Port = 25565
	s.cfg.SoftwareVersion = "1.21.11"

	got := s.GetEnvironmentVariables()
	want := []string{
		"TZ=UTC",
		"STARTUP=java -jar server.jar",
		"SERVER_MEMORY=2048",
		"SERVER_IP=10.0.0.5",
		"SERVER_PORT=25565",
		"VERSION=1.21.11",
	}
	if len(got) != len(want) {
		t.Fatalf("GetEnvironmentVariables() = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("GetEnvironmentVariables()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
