package record

import (
	"errors"
	"fmt"

	"github.com/blisspixel/fitr/internal/ollama"
)

// ThinkingModeSchema versions the signed reasoning-mode receipt attached to
// runs whose backend sent an explicit thinking control (such as Ollama's
// "think": false).
const ThinkingModeSchema = "fitr.thinking-mode.v1"

// ThinkingModeReceipt seals the reasoning control requested on the wire,
// the runtime-advertised controls (if any), and the deterministically resolved
// reasoning mode. It is omitted on legacy records and backends that do not
// send a thinking control, keeping historical signed payloads byte-identical.
type ThinkingModeReceipt struct {
	Schema        string                   `json:"schema"`
	Requested     string                   `json:"requested"`
	Status        string                   `json:"status"`
	Resolved      string                   `json:"resolved,omitempty"`
	CannotDisable bool                     `json:"cannot_disable,omitempty"`
	Advertised    *ollama.ThinkingControls `json:"advertised,omitempty"`
}

// NewOllamaThinkingModeReceipt builds a sealed ThinkingModeReceipt for fitr's
// scored Ollama path, which always sends "think": false on /api/generate and
// /api/chat.
func NewOllamaThinkingModeReceipt(advertised *ollama.ThinkingControls) (*ThinkingModeReceipt, error) {
	res, err := ollama.ResolveThinking(advertised, ollama.ThinkingBool(false))
	if err != nil {
		return nil, err
	}
	receipt := &ThinkingModeReceipt{
		Schema:        ThinkingModeSchema,
		Requested:     res.Requested,
		Status:        res.Status,
		Resolved:      res.Resolved,
		CannotDisable: res.CannotDisable,
		Advertised:    advertised.Clone(),
	}
	if err := receipt.Validate(); err != nil {
		return nil, err
	}
	return receipt, nil
}

// Clone returns an independent deep copy of t.
func (t *ThinkingModeReceipt) Clone() *ThinkingModeReceipt {
	if t == nil {
		return nil
	}
	return &ThinkingModeReceipt{
		Schema:        t.Schema,
		Requested:     t.Requested,
		Status:        t.Status,
		Resolved:      t.Resolved,
		CannotDisable: t.CannotDisable,
		Advertised:    t.Advertised.Clone(),
	}
}

// Validate verifies schema, requested value, advertised controls, and exact
// recomputation of the resolved reasoning mode.
func (t *ThinkingModeReceipt) Validate() error {
	if t == nil {
		return nil
	}
	if t.Schema != ThinkingModeSchema {
		return fmt.Errorf("unsupported thinking mode schema %q", t.Schema)
	}
	reqVal, err := ollama.ParseThinkingValue(t.Requested)
	if err != nil {
		return fmt.Errorf("thinking mode requested value: %w", err)
	}
	switch t.Status {
	case ollama.ThinkingStatusNotAdvertised:
		if t.Advertised != nil || t.Resolved != "" || t.CannotDisable {
			return errors.New("not_advertised thinking mode cannot carry advertised controls or a resolved mode")
		}
		return nil
	case ollama.ThinkingStatusResolved:
		if t.Advertised == nil {
			return errors.New("resolved thinking mode requires advertised controls")
		}
		want, err := ollama.ResolveThinking(t.Advertised, reqVal)
		if err != nil {
			return fmt.Errorf("recompute thinking mode: %w", err)
		}
		if t.Resolved != want.Resolved || t.CannotDisable != want.CannotDisable {
			return fmt.Errorf("thinking mode resolution (%q, cannot_disable=%v) disagrees with advertised controls (%q, cannot_disable=%v)",
				t.Resolved, t.CannotDisable, want.Resolved, want.CannotDisable)
		}
		return nil
	default:
		return fmt.Errorf("unsupported thinking mode status %q", t.Status)
	}
}

// ComparisonKey returns the canonical reasoning-mode comparability key segment,
// or "" when no thinking mode receipt was recorded (preserving legacy keys).
func (t *ThinkingModeReceipt) ComparisonKey() string {
	if t == nil {
		return ""
	}
	if t.Status == ollama.ThinkingStatusResolved {
		return t.Requested + "->" + t.Resolved
	}
	return t.Requested + "->" + t.Status
}

func (t *ThinkingModeReceipt) describe() string {
	if t == nil {
		return "not recorded"
	}
	if t.Status == ollama.ThinkingStatusResolved {
		return fmt.Sprintf("requested %s, resolved %s", t.Requested, t.Resolved)
	}
	return fmt.Sprintf("requested %s (not advertised)", t.Requested)
}

// ThinkingModeCompatibilityError refuses silent comparisons across distinct
// reasoning modes (including resolved low vs medium, false vs low, resolved vs
// not_advertised, and recorded vs legacy not recorded).
func ThinkingModeCompatibilityError(a, b *ThinkingModeReceipt) error {
	if a.ComparisonKey() == b.ComparisonKey() {
		return nil
	}
	return fmt.Errorf("incompatible reasoning mode: %s vs %s", a.describe(), b.describe())
}

func (r *Record) validateThinkingMode() error {
	if r.ModelMeta.Thinking != nil {
		if err := r.ModelMeta.Thinking.Validate(); err != nil {
			return fmt.Errorf("model_meta thinking controls: %w", err)
		}
	}
	if r.ThinkingMode == nil {
		return nil
	}
	if err := r.ThinkingMode.Validate(); err != nil {
		return fmt.Errorf("thinking mode receipt: %w", err)
	}
	if !r.ModelMeta.Thinking.Equal(r.ThinkingMode.Advertised) {
		return errors.New("thinking mode advertised controls differ from model_meta.thinking")
	}
	return nil
}
