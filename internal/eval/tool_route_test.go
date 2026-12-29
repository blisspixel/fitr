package eval

import (
	"errors"
	"testing"
)

func TestCanonicalToolRouteSpecsAndGraders(t *testing.T) {
	spec, err := LoadSpec()
	if err != nil {
		t.Fatalf("LoadSpec: %v", err)
	}
	checks, err := CanonicalToolRouteSpecs(spec)
	if err != nil {
		t.Fatalf("CanonicalToolRouteSpecs: %v", err)
	}
	if len(checks) != 12 {
		t.Fatalf("got %d canonical tool families, want 12", len(checks))
	}
	seen := make(map[string]bool, len(checks))
	calling, restraint := 0, 0
	for _, cs := range checks {
		if seen[cs.Family] {
			t.Fatalf("duplicate family %q", cs.Family)
		}
		seen[cs.Family] = true
		switch cs.Need {
		case "tool_calling":
			calling++
		case "tool_restraint":
			restraint++
		default:
			t.Fatalf("unexpected need %q", cs.Need)
		}
	}
	if calling != 6 || restraint != 6 {
		t.Fatalf("calling=%d restraint=%d, want 6 and 6", calling, restraint)
	}
	if err := VerifyToolRouteGraders(); err != nil {
		t.Fatalf("VerifyToolRouteGraders: %v", err)
	}
	if !DeclinesTools(errors.New("ollama 400: model does not support tools")) {
		t.Fatal("DeclinesTools failed to detect tool-unsupported error")
	}
	if DeclinesTools(errors.New("connection refused")) {
		t.Fatal("DeclinesTools misclassified connection error")
	}
}
