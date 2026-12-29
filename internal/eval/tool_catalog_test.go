package eval

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
)

func TestBuildCatalogFanoutAndRestraint(t *testing.T) {
	if err := VerifyToolCatalogGraders(); err != nil {
		t.Fatalf("VerifyToolCatalogGraders: %v", err)
	}

	catalog := []ollama.Tool{
		{Type: "function", Function: ollama.ToolFunction{Name: "alpha_lookup", Description: "Lookup", Parameters: map[string]any{"type": "object"}}},
		{Type: "function", Function: ollama.ToolFunction{Name: "beta_search", Description: "Search", Parameters: map[string]any{"type": "object"}}},
	}

	baseline := BuildBaselineFanoutInstance(42)
	if len(baseline.Tools) != 12 {
		t.Fatalf("baseline fanout tool count = %d, want 12", len(baseline.Tools))
	}

	inst, err := BuildCatalogFanoutInstance(42, catalog)
	if err != nil {
		t.Fatalf("BuildCatalogFanoutInstance: %v", err)
	}
	if len(inst.Tools) != 3 {
		t.Fatalf("catalog fanout tool count = %d, want 3", len(inst.Tools))
	}
	if inst.Prompt != baseline.Prompt {
		t.Fatalf("same seed should produce identical target prompt:\n got: %q\nwant: %q", inst.Prompt, baseline.Prompt)
	}

	_, argsRaw, ok := strings.Cut(inst.Canon, " ")
	if !ok {
		t.Fatalf("malformed canon %q", inst.Canon)
	}
	good := ollama.Message{ToolCalls: []ollama.ToolCall{{}}}
	good.ToolCalls[0].Function.Name = CatalogTargetToolName
	good.ToolCalls[0].Function.Arguments = json.RawMessage(argsRaw)
	if passed, why := inst.GradeCall(good); !passed {
		t.Fatalf("valid target call failed: %s", why)
	}

	neighbour := ollama.Message{ToolCalls: []ollama.ToolCall{{}}}
	neighbour.ToolCalls[0].Function.Name = "alpha_lookup"
	neighbour.ToolCalls[0].Function.Arguments = json.RawMessage(`{}`)
	if passed, why := inst.GradeCall(neighbour); passed || ClassifyToolFailureMode(why) != "wrong_name" {
		t.Fatalf("neighbour call = (%t, %q), want wrong_name failure", passed, why)
	}
}

func TestBuildCatalogRefusesEmptyAndCollision(t *testing.T) {
	if _, err := BuildCatalogFanoutInstance(1, nil); err == nil {
		t.Fatal("expected empty catalog to fail")
	}
	if _, err := BuildCatalogRestraintInstance(1, nil); err == nil {
		t.Fatal("expected empty catalog restraint to fail")
	}
	colliding := []ollama.Tool{
		{Type: "function", Function: ollama.ToolFunction{Name: "SCHEDULE_MEETING", Description: "Collision", Parameters: map[string]any{"type": "object"}}},
	}
	if _, err := BuildCatalogFanoutInstance(1, colliding); err == nil || !strings.Contains(err.Error(), "collides") {
		t.Fatalf("expected target collision error, got %v", err)
	}
}
