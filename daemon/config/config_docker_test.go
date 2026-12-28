package config

import "testing"

func TestCpuPeriodMicroseconds(t *testing.T) {
	tests := []struct {
		name     string
		period   int64
		expected int64
	}{
		{name: "default period", period: 100_000, expected: 100_000},
		{name: "shorter period", period: 20_000, expected: 20_000},
		{name: "below kernel minimum", period: 500, expected: 1_000},
		{name: "above kernel maximum", period: 5_000_000, expected: 1_000_000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DockerConfiguration{CpuPeriod: tt.period}
			if v := cfg.CpuPeriodMicroseconds(); v != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, v)
			}
		})
	}
}
