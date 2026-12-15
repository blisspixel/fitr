package workload

import (
	"errors"
	"math"
	"strings"
)

const (
	HarnessBindingSchema = "fitr.workload.harness-binding.v1"

	EgressUnixSocketRelay = "unix_socket_relay"
	EgressHostGateway     = "host_gateway"
	EgressLoopbackDirect  = "loopback_direct"
	EgressInProcess       = "in_process"
)

// HarnessOverhead records the harness's own fixed system-prompt and
// tool-schema token overhead measured through the runtime's tokenizer for the
// bound model (#3 Dec 2). Pointers preserve absence vs explicit zero.
type HarnessOverhead struct {
	SystemPromptTokens *int   `json:"system_prompt_tokens,omitempty"`
	ToolSchemaTokens   *int   `json:"tool_schema_tokens,omitempty"`
	TokenizerSource    string `json:"tokenizer_source,omitempty"`
	BoundModelDigest   string `json:"bound_model_digest,omitempty"`
}

// CompactionConfig records the harness's effective compaction trigger and
// policy configuration (#3 Dec 2).
type CompactionConfig struct {
	TriggerRatio  *float64 `json:"trigger_ratio,omitempty"`
	TriggerTokens *int     `json:"trigger_tokens,omitempty"`
	Policy        string   `json:"policy,omitempty"`
}

// SandboxEgressProfile binds the harness's sandbox and endpoint egress path.
// The same harness with a different egress path is a different experiment.
type SandboxEgressProfile struct {
	Sandbox             string `json:"sandbox"`
	NetworkIsolated     bool   `json:"network_isolated"`
	EgressMode          string `json:"egress_mode"`
	SocketPath          string `json:"socket_path,omitempty"`
	RelayTargetEndpoint string `json:"relay_target_endpoint,omitempty"`
	VerifierSeesEgress  bool   `json:"verifier_sees_egress"`
}

// HarnessBinding seals overhead, compaction trigger, and sandbox/egress
// metadata onto a workload plan. Left nil on historical plans so sealed bytes
// stay unchanged.
type HarnessBinding struct {
	Schema        string                `json:"schema"`
	Overhead      *HarnessOverhead      `json:"overhead,omitempty"`
	Compaction    *CompactionConfig     `json:"compaction,omitempty"`
	SandboxEgress *SandboxEgressProfile `json:"sandbox_egress,omitempty"`
}

// TrialOutcomeSeparation keeps "verifier accepted the final state" separate
// from "harness ended on its own before the limit", alongside observed
// compaction events (#3 Dec 2). Left nil on historical signed trials.
type TrialOutcomeSeparation struct {
	VerifierAccepted         bool `json:"verifier_accepted"`
	HarnessEndedBeforeLimit  bool `json:"harness_ended_before_limit"`
	ObservedCompactionEvents int  `json:"observed_compaction_events"`
	ResolvedDidNotStop       bool `json:"resolved_did_not_stop,omitempty"`
}

// DeriveOutcomeSeparation constructs the separated per-trial outcome record.
func DeriveOutcomeSeparation(verifierAccepted, harnessEndedBeforeLimit bool, observedCompactions int) TrialOutcomeSeparation {
	return TrialOutcomeSeparation{
		VerifierAccepted:         verifierAccepted,
		HarnessEndedBeforeLimit:  harnessEndedBeforeLimit,
		ObservedCompactionEvents: observedCompactions,
		ResolvedDidNotStop:       verifierAccepted && !harnessEndedBeforeLimit,
	}
}

// Validate checks internal consistency against the trial's independent verifier
// result and observed compaction events.
func (s TrialOutcomeSeparation) Validate(verifierAccepted bool, observedCompactions int) error {
	if s.ObservedCompactionEvents < 0 || s.ObservedCompactionEvents != observedCompactions {
		return errors.New("trial outcome separation compaction count conflicts with observed compaction events")
	}
	if s.VerifierAccepted != verifierAccepted {
		return errors.New("trial outcome separation verifier_accepted conflicts with verifier receipt")
	}
	if s.ResolvedDidNotStop != (s.VerifierAccepted && !s.HarnessEndedBeforeLimit) {
		return errors.New("trial outcome separation resolved_did_not_stop conflicts with verifier_accepted and harness_ended_before_limit")
	}
	return nil
}

// Validate enforces bounds and egress profile invariants on HarnessBinding.
func (b HarnessBinding) Validate() error {
	if b.Schema != HarnessBindingSchema {
		return errors.New("unsupported harness binding schema")
	}
	if b.Overhead != nil {
		if err := b.Overhead.Validate(); err != nil {
			return err
		}
	}
	if b.Compaction != nil {
		if err := b.Compaction.Validate(); err != nil {
			return err
		}
	}
	if b.SandboxEgress != nil {
		if err := b.SandboxEgress.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Digest returns a canonical domain-separated SHA-256 digest of the binding so
// changing overhead, compaction trigger, or egress path changes experiment
// identity.
func (b HarnessBinding) Digest() (string, error) {
	if err := b.Validate(); err != nil {
		return "", err
	}
	return hashValue(HarnessBindingSchema, b)
}

func (o HarnessOverhead) Validate() error {
	if o.SystemPromptTokens != nil && (*o.SystemPromptTokens < 0 || *o.SystemPromptTokens > maximumRequestedContext) {
		return errors.New("harness system_prompt_tokens is out of range")
	}
	if o.ToolSchemaTokens != nil && (*o.ToolSchemaTokens < 0 || *o.ToolSchemaTokens > maximumRequestedContext) {
		return errors.New("harness tool_schema_tokens is out of range")
	}
	if hasControlRune(o.TokenizerSource) {
		return errors.New("harness tokenizer_source contains control characters")
	}
	if o.BoundModelDigest != "" && !validSHA256(o.BoundModelDigest) {
		return errors.New("harness bound_model_digest must be lowercase sha256")
	}
	return nil
}

func (c CompactionConfig) Validate() error {
	if c.TriggerRatio != nil {
		r := *c.TriggerRatio
		if math.IsNaN(r) || math.IsInf(r, 0) || r <= 0 || r > 1 {
			return errors.New("compaction trigger_ratio must be in (0, 1]")
		}
	}
	if c.TriggerTokens != nil && (*c.TriggerTokens < 1 || *c.TriggerTokens > maximumRequestedContext) {
		return errors.New("compaction trigger_tokens is out of range")
	}
	if hasControlRune(c.Policy) {
		return errors.New("compaction policy contains control characters")
	}
	return nil
}

func (p SandboxEgressProfile) Validate() error {
	if strings.TrimSpace(p.Sandbox) == "" || hasControlRune(p.Sandbox) {
		return errors.New("sandbox profile requires a plain-text sandbox name")
	}
	switch p.EgressMode {
	case EgressUnixSocketRelay, EgressHostGateway, EgressLoopbackDirect, EgressInProcess:
	default:
		return errors.New("unsupported sandbox egress_mode")
	}
	if p.EgressMode == EgressUnixSocketRelay {
		return p.validateUnixSocketRelay()
	}
	if p.SocketPath != "" && !validSandboxSocketPath(p.SocketPath) {
		return errors.New("sandbox socket_path is invalid")
	}
	if hasControlRune(p.RelayTargetEndpoint) {
		return errors.New("relay_target_endpoint contains control characters")
	}
	return nil
}

func (p SandboxEgressProfile) validateUnixSocketRelay() error {
	if !p.NetworkIsolated {
		return errors.New("unix_socket_relay egress profile requires network_isolated=true")
	}
	if p.VerifierSeesEgress {
		return errors.New("verifier step must not see the unix_socket_relay egress socket")
	}
	if !validSandboxSocketPath(p.SocketPath) {
		return errors.New("unix_socket_relay requires a clean absolute socket_path without traversal")
	}
	if strings.TrimSpace(p.RelayTargetEndpoint) == "" || hasControlRune(p.RelayTargetEndpoint) {
		return errors.New("unix_socket_relay requires a bound relay_target_endpoint")
	}
	return nil
}

func validSandboxSocketPath(path string) bool {
	if len(path) == 0 || len(path) > 256 || !strings.HasPrefix(path, "/") {
		return false
	}
	if hasControlRune(path) || strings.ContainsAny(path, " \t") {
		return false
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == ".." {
			return false
		}
	}
	return true
}
