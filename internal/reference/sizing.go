package reference

import (
	"errors"
	"strings"
)

// RelayProfileBwrapUnshareAll identifies the --unshare-all bubblewrap profile
// whose sole model egress is one bind-mounted Unix socket relayed to the local
// server outside the sandbox and invisible to the verifier step (#38 Dec 2).
const RelayProfileBwrapUnshareAll = "bwrap-unshare-all-unix-relay"

// EndpointRelayBinding records Unix-socket relay metadata for a network-free
// --unshare-all bubblewrap sandbox without storing hostnames or credentials.
type EndpointRelayBinding struct {
	Profile            string `json:"profile"`
	UnshareAll         bool   `json:"unshare_all"`
	SocketPath         string `json:"socket_path"`
	TargetEndpointID   string `json:"target_endpoint_id"`
	VerifierSeesSocket bool   `json:"verifier_sees_socket"`
}

// ValidateEndpointRelay verifies that an optional Unix-socket relay binding
// enforces --unshare-all isolation, a clean absolute socket path, a pinned
// sha256 target endpoint identity, and verifier isolation from the socket.
func ValidateEndpointRelay(binding *EndpointRelayBinding) error {
	if binding == nil {
		return nil
	}
	if binding.Profile != RelayProfileBwrapUnshareAll {
		return errors.New("unsupported endpoint relay profile")
	}
	if !binding.UnshareAll {
		return errors.New("bubblewrap unix-socket relay requires --unshare-all network isolation")
	}
	if binding.VerifierSeesSocket {
		return errors.New("verifier step must not see the model egress Unix socket")
	}
	if !validRelaySocketPath(binding.SocketPath) {
		return errors.New("endpoint relay socket_path must be a clean absolute path without traversal")
	}
	if !validSHA256(binding.TargetEndpointID) {
		return errors.New("endpoint relay target_endpoint_id must be lowercase sha256")
	}
	return nil
}

func validRelaySocketPath(path string) bool {
	if len(path) == 0 || len(path) > 256 || !strings.HasPrefix(path, "/") {
		return false
	}
	for _, r := range path {
		if r < 0x20 || r == 0x7f || r == ' ' || r == '\t' {
			return false
		}
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == ".." {
			return false
		}
	}
	return true
}

// ProjectTaskSeconds computes the overflow-checked per-task and total wall
// projections in seconds using the depth-specific prefill rate at context_cap
// (when supplied) and accounting for harness system-prompt token overhead paid
// on cold turns.
func ProjectTaskSeconds(plan Plan) (int64, int64, error) {
	if err := validateDepthPrefillRate(plan); err != nil {
		return 0, 0, err
	}
	repeats, ok := mulInt64(int64(len(plan.Instances)), int64(plan.K))
	if !ok {
		return 0, 0, errors.New("token estimate is not measurable")
	}
	prefillRate := effectivePrefillRate(plan)
	effectivePrompt, ok := effectivePromptTokens(plan)
	if !ok {
		return 0, 0, errors.New("token estimate is not measurable")
	}
	prompt, ok := ceilDiv(effectivePrompt, prefillRate)
	if !ok {
		return 0, 0, errors.New("token estimate is not measurable")
	}
	completion, ok := ceilDiv(plan.CompletionTokens, plan.DecodeTokensPerSecond)
	if !ok {
		return 0, 0, errors.New("token estimate is not measurable")
	}
	perTask, ok := addInt64(prompt, completion)
	if !ok {
		return 0, 0, errors.New("token estimate is not measurable")
	}
	total, ok := mulInt64(repeats, perTask)
	if !ok {
		return 0, 0, errors.New("token estimate is not measurable")
	}
	return perTask, total, nil
}

func validateDepthPrefillRate(plan Plan) error {
	if plan.PrefillMeasuredAtContext > 0 && plan.PrefillMeasuredAtContext < plan.ContextCap &&
		plan.PrefillAtCapTokensPerSecond == 0 {
		return errors.New("prefill rate was measured below the plan context cap; measure prefill at context_cap")
	}
	return nil
}

func effectivePrefillRate(plan Plan) int64 {
	if plan.PrefillAtCapTokensPerSecond > 0 {
		return plan.PrefillAtCapTokensPerSecond
	}
	return plan.PrefillTokensPerSecond
}

func effectivePromptTokens(plan Plan) (int64, bool) {
	if plan.HarnessSystemPromptTokens <= 0 {
		return plan.PromptTokens, true
	}
	turns := int64(plan.ColdTurns)
	if turns <= 0 {
		turns = 1
	}
	overhead, ok := mulInt64(plan.HarnessSystemPromptTokens, turns)
	if !ok {
		return 0, false
	}
	return addInt64(plan.PromptTokens, overhead)
}
