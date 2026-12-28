package process

import (
	"bytes"
	"encoding/json"

	"emperror.dev/errors"
	"github.com/apex/log"
)

// ValueType identifies the JSON scalar type of a ReplaceValue.
type ValueType int

const (
	ValueUnknown ValueType = iota
	ValueString
	ValueNumber
	ValueBoolean
	ValueNull
)

type ReplaceValue struct {
	raw       []byte // original JSON token bytes (e.g. `"foo"`, `42`, `true`, `null`)
	str       string // unescaped string value for ValueString
	valueType ValueType
}

func parseReplaceValue(raw json.RawMessage) (ReplaceValue, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ReplaceValue{valueType: ValueUnknown}, nil
	}
	switch trimmed[0] {
	case '"':
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return ReplaceValue{}, err
		}
		// Keep raw unquoted contents (matching historical Value() semantics).
		return ReplaceValue{raw: trimmed[1 : len(trimmed)-1], str: s, valueType: ValueString}, nil
	case 't', 'f':
		var b bool
		if err := json.Unmarshal(trimmed, &b); err != nil {
			return ReplaceValue{}, err
		}
		return ReplaceValue{raw: trimmed, valueType: ValueBoolean}, nil
	case 'n':
		if bytes.Equal(trimmed, []byte("null")) {
			return ReplaceValue{raw: trimmed, valueType: ValueNull}, nil
		}
		return ReplaceValue{}, errors.New("parser: invalid null token in replace_with")
	default:
		if trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9') {
			var n json.Number
			if err := json.Unmarshal(trimmed, &n); err != nil {
				return ReplaceValue{}, err
			}
			return ReplaceValue{raw: trimmed, valueType: ValueNumber}, nil
		}
		return ReplaceValue{raw: append([]byte(nil), trimmed...), valueType: ValueUnknown}, nil
	}
}

// NewReplaceValue creates a new ReplaceValue from an interface{} value.
// It marshals the value to JSON and determines its type by inspecting the JSON bytes.
func NewReplaceValue(value interface{}) (*ReplaceValue, error) {
	jsonBytes, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	rv, err := parseReplaceValue(jsonBytes)
	if err != nil {
		return nil, err
	}
	return &rv, nil
}

// Value returns the raw bytes of the replacement (without surrounding JSON quotes
// for strings).
func (cv *ReplaceValue) Value() []byte {
	return cv.raw
}

// Type returns the underlying JSON scalar type for the Value field.
func (cv *ReplaceValue) Type() ValueType {
	return cv.valueType
}

// String returns the replacement value as a decoded Go string.
func (cv *ReplaceValue) String() string {
	switch cv.Type() {
	case ValueString:
		return cv.str
	case ValueNull:
		return "<nil>"
	case ValueBoolean, ValueNumber:
		return string(cv.raw)
	default:
		return "<invalid>"
	}
}

// Bytes returns the decoded bytes of the replacement value.
func (cv *ReplaceValue) Bytes() []byte {
	switch cv.Type() {
	case ValueString:
		return []byte(cv.str)
	case ValueNull:
		return []byte("<nil>")
	case ValueBoolean, ValueNumber:
		return cv.raw
	default:
		return []byte("<invalid>")
	}
}

// MarshalJSON returns the raw JSON bytes for the value.
func (cv ReplaceValue) MarshalJSON() ([]byte, error) {
	if cv.valueType == ValueString {
		return json.Marshal(cv.str)
	}
	if len(cv.raw) == 0 {
		return []byte("null"), nil
	}
	return cv.raw, nil
}

// UnmarshalJSON decodes a JSON scalar into a ReplaceValue.
func (cv *ReplaceValue) UnmarshalJSON(data []byte) error {
	rv, err := parseReplaceValue(data)
	if err != nil {
		return err
	}
	*cv = rv
	return nil
}

type ConfigurationParser string

func (cp ConfigurationParser) String() string {
	return string(cp)
}

// ConfigurationFile defines a configuration file for the server startup. These
// will be looped over and modified before the server finishes booting.
type ConfigurationFile struct {
	FileName string                         `json:"file"`
	Parser   ConfigurationParser            `json:"parser"`
	Replace  []ConfigurationFileReplacement `json:"replace"`
}

// UnmarshalJSON is a custom unmarshaler for configuration files. If there is an
// error while parsing out the replacements, don't fail the entire operation,
// just log a global warning so someone can find the issue, and return an empty
// array of replacements.
func (f *ConfigurationFile) UnmarshalJSON(data []byte) error {
	var m map[string]*json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	for _, key := range []string{"file", "parser", "replace"} {
		if m[key] == nil {
			return errors.Errorf("parser: configuration file is missing the %q field", key)
		}
	}

	if err := json.Unmarshal(*m["file"], &f.FileName); err != nil {
		return err
	}

	if err := json.Unmarshal(*m["parser"], &f.Parser); err != nil {
		return err
	}

	if err := json.Unmarshal(*m["replace"], &f.Replace); err != nil {
		log.WithField("file", f.FileName).WithField("error", err).Warn("failed to unmarshal configuration file replacement")

		f.Replace = []ConfigurationFileReplacement{}
	}

	return nil
}

// scalarString decodes a JSON scalar (string, number, boolean, or null) as text.
// Controller encodes numeric keys such as "25565" as JSON numbers.
func scalarString(raw json.RawMessage, key string) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", nil
	}
	switch trimmed[0] {
	case '"':
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", err
		}
		return s, nil
	case 't', 'f':
		var b bool
		if err := json.Unmarshal(trimmed, &b); err != nil {
			return "", err
		}
		return string(trimmed), nil
	default:
		if trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9') {
			var n json.Number
			if err := json.Unmarshal(trimmed, &n); err != nil {
				return "", err
			}
			return string(trimmed), nil
		}
		return "", errors.New("parser: " + key + " must be a string, number, or boolean")
	}
}

// ConfigurationFileReplacement defines a single find/replace instance for a
// given server configuration file.
type ConfigurationFileReplacement struct {
	Match       string       `json:"match"`
	IfValue     string       `json:"if_value"`
	ReplaceWith ReplaceValue `json:"replace_with"`
}

// UnmarshalJSON decodes a single find/replace configuration entry.
func (cfr *ConfigurationFileReplacement) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}

	matchRaw, ok := fields["match"]
	if !ok {
		return errors.New("parser: replacement is missing the \"match\" field")
	}
	m, err := scalarString(matchRaw, "match")
	if err != nil {
		return err
	}
	cfr.Match = m

	if ifRaw, ok := fields["if_value"]; ok {
		iv, err := scalarString(ifRaw, "if_value")
		if err != nil {
			return err
		}
		cfr.IfValue = iv
	}

	rwRaw, ok := fields["replace_with"]
	if !ok {
		// Fallback to the legacy "value" key.
		rwRaw, ok = fields["value"]
		if !ok {
			return errors.New("parser: replacement is missing the \"replace_with\" field")
		}
	}

	rv, err := parseReplaceValue(rwRaw)
	if err != nil {
		return err
	}
	cfr.ReplaceWith = rv

	return nil
}
