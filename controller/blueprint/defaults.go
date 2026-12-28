package blueprint

import (
	"strings"

	"github.com/protoxon/sls/controller/software"
)

// Defaults define implicit overlays applied to matching blueprints.
type Defaults struct {
	// Defaults metadata (id, description, match)
	Meta DefaultsMeta `yaml:"defaults" json:"defaults"`
	// Server runtime configuration (partial, software/version not allowed)
	Server *Server `yaml:"server,omitempty" json:"server,omitempty"`
	// Data state configuration (volumes, host mounts, env var's and files to copy)
	State *State `yaml:"state,omitempty" json:"state,omitempty"`
	// Optional data for external systems to read
	Annotations map[string]interface{} `yaml:"annotations,omitempty" json:"annotations,omitempty"`

	// sourcePath is the path of the file this defaults document was loaded from,
	// relative to the blueprints root. It is set by the loader and is not part of the document.
	sourcePath string
}

type DefaultsMeta struct {
	ID          string `yaml:"id" json:"id"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Match       Match  `yaml:"match,omitempty" json:"match"`
}

// Match selects which blueprints a defaults document applies to.
// Empty fields are ignored. Non-empty fields are ANDed.
type Match struct {
	Software string `yaml:"software,omitempty" json:"software,omitempty"`
	Type     string `yaml:"type,omitempty" json:"type,omitempty"`
	Version  string `yaml:"version,omitempty" json:"version,omitempty"`
}

func (m Match) specificity() int {
	n := 0
	if m.Software != "" {
		n++
	}
	if m.Type != "" {
		n++
	}
	if m.Version != "" {
		n++
	}
	return n
}

func (d *Defaults) matches(softwareID, version, typ string) bool {
	if d == nil {
		return false
	}
	if d.Meta.Match.Software != "" && d.Meta.Match.Software != softwareID {
		return false
	}
	if d.Meta.Match.Type != "" && d.Meta.Match.Type != typ {
		return false
	}
	if d.Meta.Match.Version != "" && !software.MatchesVersionConstraint(version, d.Meta.Match.Version) {
		return false
	}
	return true
}

func normalizeMatch(m Match) Match {
	m.Software = strings.ToLower(strings.TrimSpace(m.Software))
	m.Type = strings.TrimSpace(m.Type)
	m.Version = strings.TrimSpace(m.Version)
	return m
}
