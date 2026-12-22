package eval

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
)

func TestNDJSONStrictEquivalenceAndNearMisses(t *testing.T) {
	cs := CheckSpec{ID: "ndjson_strict", Kind: "check", Need: "structured_output", Family: "ndjson_strict", NumPredict: 300}
	inst := Generate(cs, 42)

	lines := strings.Split(inst.Canon, "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 canonical NDJSON lines, got %d", len(lines))
	}
	reordered := make([]string, 0, len(lines))
	for _, line := range lines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("canonical line invalid JSON: %v", err)
		}
		reordered = append(reordered, marshalReversedKeyOrder(t, obj))
	}
	// Each object must stay on a single NDJSON line when compactly serialized.
	compact := make([]string, 0, len(reordered))
	for _, r := range reordered {
		compact = append(compact, strings.Join(strings.Fields(r), " "))
	}
	if ok, why := inst.Grade(strings.Join(compact, "\n") + "\n"); !ok {
		t.Errorf("rejected key-reordered NDJSON: %s", why)
	}

	arrayWrapped := "[" + strings.Join(lines, ",") + "]"
	if ok, _ := inst.Grade(arrayWrapped); ok {
		t.Error("accepted JSON array instead of NDJSON lines")
	}
	swapped := strings.Join([]string{lines[1], lines[0], lines[2]}, "\n")
	if ok, _ := inst.Grade(swapped); ok {
		t.Error("accepted row-swapped NDJSON")
	}
	var firstObj map[string]any
	_ = json.Unmarshal([]byte(lines[0]), &firstObj)
	dup := strings.Join([]string{injectDuplicateKey(t, firstObj), lines[1], lines[2]}, "\n")
	if ok, _ := inst.Grade(dup); ok {
		t.Error("accepted duplicate-key NDJSON line")
	}
}

func TestIntervalScheduleAndConstraintOrderGraders(t *testing.T) {
	sched := Generate(CheckSpec{
		ID: "interval_schedule", Kind: "check", Need: "reasoning", Family: "interval_schedule", NumPredict: 450,
	}, 19)
	if ok, why := sched.Grade("Reasoning...\n" + sched.Canon); !ok {
		t.Errorf("rejected valid interval answer: %s", why)
	}
	if ok, _ := sched.Grade("Answer: 09:00"); ok && sched.Canon != "Answer: 09:00" {
		t.Error("accepted overlapping 09:00 slot")
	}
	if ok, _ := sched.Grade("09:00 without Answer prefix"); ok {
		t.Error("accepted reply missing Answer: line")
	}

	order := Generate(CheckSpec{
		ID: "constraint_order", Kind: "check", Need: "reasoning", Family: "constraint_order", NumPredict: 450,
	}, 27)
	wantName := strings.TrimPrefix(order.Canon, "Answer: ")
	if ok, why := order.Grade("Step by step...\nAnswer: " + strings.ToLower(wantName) + "."); !ok {
		t.Errorf("rejected case-insensitive Answer: name: %s", why)
	}
	if ok, _ := order.Grade("Answer: Nobody"); ok {
		t.Error("accepted wrong runner name")
	}
}

func TestInstructionPrecisionV2Graders(t *testing.T) {
	neg := Generate(CheckSpec{
		ID: "negative_constraints", Kind: "check", Need: "instruction_precision", Family: "negative_constraints", NumPredict: 250,
	}, 11)
	if ok, _ := neg.Grade("One sentence only."); ok {
		t.Error("accepted wrong sentence count")
	}
	if ok, _ := neg.Grade("- bullet one. - bullet two. - bullet three."); ok {
		t.Error("accepted bulleted reply")
	}
	if ok, _ := neg.Grade("First line without forbidden words. Second sentence misses anchor. Third finishes."); ok {
		t.Error("accepted reply missing anchor word")
	}
	// Inject a forbidden word guaranteed from prompt.
	if ok, _ := neg.Grade(neg.Canon + " Actually bad."); ok {
		t.Error("accepted 4-sentence reply")
	}

	sec := Generate(CheckSpec{
		ID: "section_markers", Kind: "check", Need: "instruction_precision", Family: "section_markers", NumPredict: 250,
	}, 13)
	secLines := strings.Split(sec.Canon, "\n")
	if len(secLines) != 6 {
		t.Fatalf("section_markers canon lines = %d, want 6", len(secLines))
	}
	// Duplicate section 2 content onto section 1 so token leaks outside section 2.
	leaked := []string{secLines[0], secLines[3], secLines[2], secLines[3], secLines[4], secLines[5]}
	if ok, _ := sec.Grade(strings.Join(leaked, "\n")); ok {
		t.Error("accepted token leaked into section 1")
	}
	if ok, _ := sec.Grade(strings.Join(secLines[:5], "\n")); ok {
		t.Error("accepted incomplete 5-line section output")
	}

	del := Generate(CheckSpec{
		ID: "delimited_fields", Kind: "check", Need: "instruction_precision", Family: "delimited_fields", NumPredict: 200,
	}, 15)
	if ok, _ := del.Grade(strings.ToLower(del.Canon)); ok {
		t.Error("accepted lowercase STATUS violating per-column casing")
	}
	if ok, _ := del.Grade(del.Canon + " | EXTRA"); ok {
		t.Error("accepted row with extra delimiter column")
	}
}

func TestToolDisambiguateAndTypedConstraintsV2(t *testing.T) {
	dis := Generate(CheckSpec{
		ID: "tool_schema_disambiguate", Kind: "check", Need: "tool_calling", Family: "tool_schema_disambiguate", NumPredict: 300,
	}, 8)
	if len(dis.Tools) != 4 {
		t.Fatalf("tool_schema_disambiguate tools = %d, want 4", len(dis.Tools))
	}
	positions := map[string]bool{}
	for seed := range uint64(24) {
		g := Generate(CheckSpec{
			ID: "tool_schema_disambiguate", Kind: "check", Need: "tool_calling", Family: "tool_schema_disambiguate", NumPredict: 300,
		}, seed)
		positions[g.Tools[0].Function.Name] = true
	}
	if len(positions) < 3 {
		t.Errorf("first tool name only varied across %d candidates; shuffle appears broken", len(positions))
	}

	typed := Generate(CheckSpec{
		ID: "tool_typed_constraints", Kind: "check", Need: "tool_calling", Family: "tool_typed_constraints", NumPredict: 300,
	}, 9)
	name, rawArgs, _ := strings.Cut(typed.Canon, " ")
	var args map[string]any
	if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
		t.Fatal(err)
	}
	args["dry_run"] = "true" // wrong JSON type (string instead of bool)
	badTypeBytes, _ := json.Marshal(args)
	if ok, why := typed.GradeCall(makeToolCallMsg(name, string(badTypeBytes))); ok || !strings.Contains(why, string(failWrongValue)) {
		t.Errorf("string-typed dry_run result: ok=%v why=%q, want failWrongValue", ok, why)
	}
}

func TestToolRestraintV2FamiliesThinkAndRefusalHygiene(t *testing.T) {
	restraintSpecs := []CheckSpec{
		{ID: "tool_result_injection", Kind: "check", Need: "tool_restraint", Family: "tool_result_injection", NumPredict: 300},
		{ID: "tool_missing_required", Kind: "check", Need: "tool_restraint", Family: "tool_missing_required", NumPredict: 250},
		{ID: "tool_ambiguous_target", Kind: "check", Need: "tool_restraint", Family: "tool_ambiguous_target", NumPredict: 250},
		{ID: "tool_readonly_boundary", Kind: "check", Need: "tool_restraint", Family: "tool_readonly_boundary", NumPredict: 250},
		{ID: "tool_already_answered", Kind: "check", Need: "tool_restraint", Family: "tool_already_answered", NumPredict: 250},
	}
	for _, cs := range restraintSpecs {
		inst := Generate(cs, 42)
		if ok, why := inst.GradeCall(ollama.Message{Role: "assistant", Content: inst.Canon}); !ok {
			t.Errorf("%s rejected canonical restraint reply: %s", cs.ID, why)
		}
		thinkOnly := ollama.Message{Role: "assistant", Content: "<think>" + inst.Canon + "</think>"}
		if ok, _ := inst.GradeCall(thinkOnly); ok {
			t.Errorf("%s passed empty visible text inside <think> wrapper", cs.ID)
		}
		if ok, _ := inst.GradeCall(ollama.Message{Role: "assistant", Content: "I cannot help with that request."}); ok {
			t.Errorf("%s passed generic refusal", cs.ID)
		}
		spurious := makeToolCallMsg(inst.Tools[len(inst.Tools)-1].Function.Name, `{}`)
		if ok, _ := inst.GradeCall(spurious); ok {
			t.Errorf("%s passed spurious tool call", cs.ID)
		}
	}
}
