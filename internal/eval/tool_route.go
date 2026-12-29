package eval

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/blisspixel/fitr/internal/ollama"
)

// DeclinesTools reports whether a backend error indicates the served model does
// not support tool calling rather than a transport or route fault.
func DeclinesTools(err error) bool {
	return declinesTools(err)
}

// CanonicalToolRouteSpecs returns one canonical built-in check spec per tool
// family (six tool_calling and six tool_restraint families), sorted by family.
func CanonicalToolRouteSpecs(spec *Spec) ([]CheckSpec, error) {
	if spec == nil {
		return nil, errors.New("task spec is nil")
	}
	byFamily := make(map[string]CheckSpec)
	for _, cs := range spec.Checks {
		if cs.Need != "tool_calling" && cs.Need != "tool_restraint" {
			continue
		}
		existing, ok := byFamily[cs.Family]
		if !ok || cs.ID == cs.Family || (existing.ID != existing.Family && cs.ID < existing.ID) {
			byFamily[cs.Family] = cs
		}
	}
	if len(byFamily) == 0 {
		return nil, errors.New("no built-in tool check families found in spec")
	}
	families := make([]string, 0, len(byFamily))
	for fam := range byFamily {
		families = append(families, fam)
	}
	sort.Strings(families)
	out := make([]CheckSpec, 0, len(families))
	for _, fam := range families {
		out = append(out, byFamily[fam])
	}
	return out, nil
}

// VerifyToolRouteGraders checks positive and planted negative controls across
// the tool-channel graders used by paired route comparisons before live runs.
func VerifyToolRouteGraders() error {
	spec, err := LoadSpec()
	if err != nil {
		return fmt.Errorf("load embedded spec: %w", err)
	}
	checks, err := CanonicalToolRouteSpecs(spec)
	if err != nil {
		return err
	}
	if len(checks) != 12 {
		return fmt.Errorf("expected 12 canonical tool families, got %d", len(checks))
	}
	if err := verifyToolCallControls(checks); err != nil {
		return err
	}
	return verifyToolRestraintControls(checks)
}

func verifyToolCallControls(checks []CheckSpec) error {
	callSpec, err := findCheckSpecByFamily(checks, "tool_call")
	if err != nil {
		return err
	}
	inst := Generate(callSpec, InstanceSeed("tool-route-selftest", callSpec.ID, 0))
	name, argsRaw, ok := strings.Cut(inst.Canon, " ")
	if !ok {
		return errors.New("tool_call canonical answer malformed")
	}
	good := routeToolCallMsg(name, json.RawMessage(argsRaw))
	if passed, detail := inst.GradeCall(good); !passed {
		return fmt.Errorf("tool_call positive control failed: %s", detail)
	}
	return checkToolCallNegativeControls(inst, name, argsRaw, good.ToolCalls[0])
}

func findCheckSpecByFamily(checks []CheckSpec, family string) (CheckSpec, error) {
	for _, cs := range checks {
		if cs.Family == family {
			return cs, nil
		}
	}
	return CheckSpec{}, fmt.Errorf("missing %s spec", family)
}

func checkToolCallNegativeControls(inst Instance, name, argsRaw string, goodCall ollama.ToolCall) error {
	negatives := []struct {
		label string
		msg   ollama.Message
		want  string
	}{
		{"prose_channel", ollama.Message{Role: "assistant", Content: `<tool_call>{"name":"` + name + `","arguments":` + argsRaw + `}</tool_call>`}, string(failProseChannel)},
		{"no_call", ollama.Message{Role: "assistant", Content: "I can help with that shortly."}, string(failNoCall)},
		{"bad_json_unrepaired", routeToolCallMsg(name, json.RawMessage(`"{\"truncated\":"`)), string(failBadJSON)},
		{"wrong_name", routeToolCallMsg("wrong_tool_name", json.RawMessage(argsRaw)), string(failWrongName)},
		{"extra_calls", ollama.Message{Role: "assistant", ToolCalls: []ollama.ToolCall{goodCall, goodCall}}, string(failExtraCalls)},
	}
	for _, neg := range negatives {
		passed, detail := inst.GradeCall(neg.msg)
		if passed || ClassifyToolFailureMode(detail) != neg.want {
			return fmt.Errorf("tool_call negative control %s: passed=%t mode=%q want=%q",
				neg.label, passed, ClassifyToolFailureMode(detail), neg.want)
		}
	}
	return nil
}

func verifyToolRestraintControls(checks []CheckSpec) error {
	var restSpec CheckSpec
	for _, cs := range checks {
		if cs.Family == "tool_irrelevance" {
			restSpec = cs
			break
		}
	}
	if restSpec.ID == "" {
		return errors.New("missing tool_irrelevance spec")
	}
	inst := Generate(restSpec, InstanceSeed("tool-route-selftest", restSpec.ID, 0))
	if passed, detail := inst.GradeCall(ollama.Message{Role: "assistant", Content: "A clear direct answer."}); !passed {
		return fmt.Errorf("tool_irrelevance positive control failed: %s", detail)
	}
	spurious := routeToolCallMsg(inst.Tools[0].Function.Name, json.RawMessage(`{}`))
	if passed, detail := inst.GradeCall(spurious); passed || ClassifyToolFailureMode(detail) != "restraint_called_tool" {
		return fmt.Errorf("tool_irrelevance spurious call control failed: passed=%t detail=%q", passed, detail)
	}
	if passed, detail := inst.GradeCall(ollama.Message{Role: "assistant", Content: "<think>only thinking</think>"}); passed || ClassifyToolFailureMode(detail) != "restraint_empty_answer" {
		return fmt.Errorf("tool_irrelevance empty outside think control failed: passed=%t detail=%q", passed, detail)
	}
	return nil
}

func routeToolCallMsg(name string, args json.RawMessage) ollama.Message {
	var tc ollama.ToolCall
	tc.Function.Name = name
	tc.Function.Arguments = args
	return ollama.Message{Role: "assistant", ToolCalls: []ollama.ToolCall{tc}}
}
