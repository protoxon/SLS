package blueprint

import (
	"strings"

	"emperror.dev/errors"
	"github.com/protoxon/sls/controller/software"
)

// UnmarshalYAML implements a custom YAML unmarshaler for Defaults.
// It requires the defaults metadata section and validates field shape for any
// optional server/state overlays. Completeness checks are deferred until the
// composed blueprint is validated.
func (d *Defaults) UnmarshalYAML(unmarshal func(interface{}) error) error {
	type rawDefaults struct {
		Meta        *DefaultsMeta          `yaml:"defaults"`
		Server      *Server                `yaml:"server"`
		State       *State                 `yaml:"state"`
		Annotations map[string]interface{} `yaml:"annotations"`
	}

	var raw rawDefaults
	if err := unmarshal(&raw); err != nil {
		return err
	}

	if raw.Meta == nil {
		return errors.New("missing required section: defaults")
	}
	if err := raw.Meta.Validate(); err != nil {
		return err
	}

	if raw.Server != nil {
		if strings.TrimSpace(raw.Server.Software) != "" {
			return errors.New("defaults cannot set server.software")
		}
		if strings.TrimSpace(raw.Server.Version) != "" {
			return errors.New("defaults cannot set server.version")
		}
		if err := raw.Server.validateServer(); err != nil {
			return err
		}
	}

	if raw.State != nil {
		if err := raw.State.Validate(); err != nil {
			return err
		}
	}

	d.Meta = *raw.Meta
	d.Server = raw.Server
	d.State = raw.State
	d.Annotations = raw.Annotations

	return nil
}

func (m *DefaultsMeta) Validate() error {
	if m.ID == "" {
		return errors.New("missing required field: defaults.id")
	}
	m.Match = normalizeMatch(m.Match)
	if m.Match.Version != "" {
		if err := software.ValidateVersionConstraint(m.Match.Version); err != nil {
			return errors.Wrap(err, "defaults.match.version")
		}
	}
	return nil
}
