package autoruntime

import (
	"errors"
	"regexp"
)

const maxThinkingValues = 8

var thinkingLevel = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// Ollama v0.34.3 added ShowResponse.thinking, the reasoning controls a model
// advertises. ollama/ollama@edf262abef6b0f6849c11e4d71c9fc73fa048b4a fills it
// with values that are booleans or level names, and a default drawn from them.
// The controls decide what a disabled request resolves to, so they stay in the
// digest. Any other member is refused until it is reviewed.
func validateShowThinking(value any) error {
	object, ok := value.(map[string]any)
	if !ok || len(object) != 2 {
		return errors.New("model Show thinking must contain only values and default")
	}
	values, ok := object["values"].([]any)
	if !ok || len(values) == 0 || len(values) > maxThinkingValues {
		return errors.New("model Show thinking values must be a bounded nonempty array")
	}
	seen := make(map[any]bool, len(values))
	for _, entry := range values {
		switch level := entry.(type) {
		case bool:
		case string:
			if !thinkingLevel.MatchString(level) {
				return errors.New("model Show thinking contains an invalid level name")
			}
		default:
			return errors.New("model Show thinking values must be booleans or level names")
		}
		if seen[entry] {
			return errors.New("model Show thinking values must be distinct")
		}
		seen[entry] = true
	}
	switch chosen := object["default"].(type) {
	case bool, string:
		if seen[chosen] {
			return nil
		}
	}
	return errors.New("model Show thinking default must be one of its values")
}
