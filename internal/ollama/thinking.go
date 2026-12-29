package ollama

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	// ThinkingStatusResolved records that the runtime advertised thinking
	// controls and the requested control resolved deterministically.
	ThinkingStatusResolved = "resolved"
	// ThinkingStatusNotAdvertised records that the runtime omitted /api/show
	// thinking controls; the resolved mode remains unmeasured rather than "off".
	ThinkingStatusNotAdvertised = "not_advertised"

	maxThinkingValues = 8
)

var thinkingLevelPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// ThinkingValue represents one Ollama Show thinking value: either a boolean
// (false/true) or a bounded level name (such as "low", "medium", or "high"),
// matching ollama/ollama@edf262abef6b0f6849c11e4d71c9fc73fa048b4a.
type ThinkingValue struct {
	Bool  *bool
	Level string
}

// ThinkingBool constructs a boolean thinking value.
func ThinkingBool(v bool) ThinkingValue {
	return ThinkingValue{Bool: &v}
}

// ThinkingLevel constructs a named thinking level value.
func ThinkingLevel(level string) ThinkingValue {
	return ThinkingValue{Level: level}
}

// ParseThinkingValue parses a canonical thinking label ("false", "true", or a
// bounded level name) into a ThinkingValue.
func ParseThinkingValue(label string) (ThinkingValue, error) {
	switch label {
	case "false":
		return ThinkingBool(false), nil
	case "true":
		return ThinkingBool(true), nil
	default:
		v := ThinkingLevel(label)
		if err := v.Validate(); err != nil {
			return ThinkingValue{}, err
		}
		return v, nil
	}
}

// Validate checks that v holds either a boolean or a bounded level name.
func (v ThinkingValue) Validate() error {
	if v.Bool != nil {
		if v.Level != "" {
			return errors.New("thinking value cannot hold both bool and level")
		}
		return nil
	}
	if !thinkingLevelPattern.MatchString(v.Level) {
		return fmt.Errorf("invalid thinking level name %q", v.Level)
	}
	return nil
}

// IsFalse reports whether v is the explicit boolean value false.
func (v ThinkingValue) IsFalse() bool {
	return v.Bool != nil && !*v.Bool
}

// IsTrue reports whether v is the explicit boolean value true.
func (v ThinkingValue) IsTrue() bool {
	return v.Bool != nil && *v.Bool
}

// Equal reports exact type-and-value equality (bool false != string "false").
func (v ThinkingValue) Equal(other ThinkingValue) bool {
	if (v.Bool == nil) != (other.Bool == nil) {
		return false
	}
	if v.Bool != nil {
		return *v.Bool == *other.Bool
	}
	return v.Level == other.Level
}

// Label returns the canonical string representation of v.
func (v ThinkingValue) Label() string {
	if v.Bool != nil {
		if *v.Bool {
			return "true"
		}
		return "false"
	}
	return v.Level
}

// Clone returns an independent copy of v.
func (v ThinkingValue) Clone() ThinkingValue {
	if v.Bool != nil {
		b := *v.Bool
		return ThinkingValue{Bool: &b}
	}
	return ThinkingValue{Level: v.Level}
}

// MarshalJSON encodes v as a JSON boolean or JSON string.
func (v ThinkingValue) MarshalJSON() ([]byte, error) {
	if err := v.Validate(); err != nil {
		return nil, err
	}
	if v.Bool != nil {
		return json.Marshal(*v.Bool)
	}
	return json.Marshal(v.Level)
}

// UnmarshalJSON decodes a JSON boolean or bounded level string.
func (v *ThinkingValue) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return errors.New("thinking value cannot be null")
	}
	switch trimmed[0] {
	case 't', 'f':
		var b bool
		if err := json.Unmarshal(trimmed, &b); err != nil {
			return fmt.Errorf("decode thinking bool: %w", err)
		}
		*v = ThinkingBool(b)
		return nil
	case '"':
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("decode thinking level: %w", err)
		}
		candidate := ThinkingLevel(s)
		if err := candidate.Validate(); err != nil {
			return err
		}
		*v = candidate
		return nil
	default:
		return errors.New("thinking value must be a boolean or level name")
	}
}

// ThinkingControls holds the reasoning controls advertised by Ollama /api/show
// (added in Ollama v0.34.3, checked against ollama/ollama@edf262a).
type ThinkingControls struct {
	Values  []ThinkingValue `json:"values"`
	Default ThinkingValue   `json:"default"`
}

// UnmarshalJSON strictly decodes an untrusted Ollama /api/show thinking object,
// refusing unknown or duplicate keys, nulls, empty lists, or unadvertised defaults.
func (c *ThinkingControls) UnmarshalJSON(data []byte) error {
	if err := strictjson.Validate(data); err != nil {
		return fmt.Errorf("thinking controls: %w", err)
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("thinking controls must be an object with values and default")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return fmt.Errorf("decode thinking controls: %w", err)
	}
	if len(fields) != 2 {
		return errors.New("thinking controls must contain only values and default")
	}
	rawValues, okValues := fields["values"]
	rawDefault, okDefault := fields["default"]
	if !okValues || !okDefault {
		return errors.New("thinking controls must contain both values and default")
	}
	var values []ThinkingValue
	if err := json.Unmarshal(rawValues, &values); err != nil {
		return fmt.Errorf("decode thinking values: %w", err)
	}
	var def ThinkingValue
	if err := json.Unmarshal(rawDefault, &def); err != nil {
		return fmt.Errorf("decode thinking default: %w", err)
	}
	candidate := ThinkingControls{Values: values, Default: def}
	if err := candidate.Validate(); err != nil {
		return err
	}
	*c = candidate
	return nil
}

// Validate checks bounds, distinctness, and default membership.
func (c *ThinkingControls) Validate() error {
	if c == nil {
		return errors.New("thinking controls are nil")
	}
	if len(c.Values) == 0 || len(c.Values) > maxThinkingValues {
		return errors.New("thinking values must contain 1 to 8 entries")
	}
	for i, entry := range c.Values {
		if err := entry.Validate(); err != nil {
			return err
		}
		for j := range i {
			if c.Values[j].Equal(entry) {
				return errors.New("thinking values must be distinct")
			}
		}
	}
	if err := c.Default.Validate(); err != nil {
		return err
	}
	if !c.contains(c.Default) {
		return errors.New("thinking default must be one of its values")
	}
	return nil
}

func (c *ThinkingControls) contains(target ThinkingValue) bool {
	return slices.ContainsFunc(c.Values, func(entry ThinkingValue) bool {
		return entry.Equal(target)
	})
}

// Equal reports exact equality between two ThinkingControls pointers.
func (c *ThinkingControls) Equal(other *ThinkingControls) bool {
	if c == nil || other == nil {
		return c == other
	}
	if len(c.Values) != len(other.Values) || !c.Default.Equal(other.Default) {
		return false
	}
	for i := range c.Values {
		if !c.Values[i].Equal(other.Values[i]) {
			return false
		}
	}
	return true
}

// Clone returns a deep copy of c.
func (c *ThinkingControls) Clone() *ThinkingControls {
	if c == nil {
		return nil
	}
	values := make([]ThinkingValue, len(c.Values))
	for i, v := range c.Values {
		values[i] = v.Clone()
	}
	return &ThinkingControls{
		Values:  values,
		Default: c.Default.Clone(),
	}
}

// ValueLabels returns the canonical labels for all advertised values.
func (c *ThinkingControls) ValueLabels() []string {
	if c == nil {
		return nil
	}
	out := make([]string, len(c.Values))
	for i, v := range c.Values {
		out[i] = v.Label()
	}
	return out
}

// ThinkingResolution records the pure resolution of a requested thinking
// control against a model's advertised /api/show thinking controls.
type ThinkingResolution struct {
	Requested     string
	Status        string
	Resolved      string
	CannotDisable bool
}

// ResolveThinking mirrors Ollama's ResolveThinking (model/renderers/thinking.go
// at ollama/ollama@edf262abef6b0f6849c11e4d71c9fc73fa048b4a, v0.40.17+):
//   - If controls are absent, status is not_advertised (never coerced to "off").
//   - If requested is advertised, it resolves directly to itself.
//   - If requested is false and false is not advertised (e.g. gpt-oss levels
//     ["low", "medium", "high"]), Ollama maps false to Values[0] ("low") and
//     marks CannotDisable = true.
//   - If requested is true and true is not advertised, it maps to Default when
//     Default is not false, otherwise Values[0].
func ResolveThinking(controls *ThinkingControls, requested ThinkingValue) (ThinkingResolution, error) {
	if err := requested.Validate(); err != nil {
		return ThinkingResolution{}, err
	}
	if controls == nil {
		return ThinkingResolution{
			Requested: requested.Label(),
			Status:    ThinkingStatusNotAdvertised,
		}, nil
	}
	if err := controls.Validate(); err != nil {
		return ThinkingResolution{}, err
	}
	if controls.contains(requested) {
		return ThinkingResolution{
			Requested: requested.Label(),
			Status:    ThinkingStatusResolved,
			Resolved:  requested.Label(),
		}, nil
	}
	if requested.IsFalse() {
		return ThinkingResolution{
			Requested:     requested.Label(),
			Status:        ThinkingStatusResolved,
			Resolved:      controls.Values[0].Label(),
			CannotDisable: true,
		}, nil
	}
	if requested.IsTrue() {
		resolved := controls.Default
		if resolved.IsFalse() {
			resolved = controls.Values[0]
		}
		return ThinkingResolution{
			Requested: requested.Label(),
			Status:    ThinkingStatusResolved,
			Resolved:  resolved.Label(),
		}, nil
	}
	return ThinkingResolution{}, fmt.Errorf("requested thinking level %q is not advertised", requested.Label())
}
