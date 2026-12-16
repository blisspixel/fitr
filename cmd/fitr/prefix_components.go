package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/llm"
	"github.com/blisspixel/fitr/internal/ollama"
)

// This policy adds three read-only cases per depth and repeat. The lookup
// result comes from the fixture. A model can never select an executable.
const prefixComponentsV1 = "fitr.prefix.components.v1"

type componentGap struct {
	Depth       int    `json:"depth_tokens"`
	Case        string `json:"case"`
	Repeat      int    `json:"repeat"`
	Turn        string `json:"turn"`
	Disposition string `json:"disposition"`
}

func runPrefixComponents(ctx context.Context, b llm.Backend, report *prefixExperimentReport, prefix string) {
	var evaluations []experiment.ToolComponentEvaluation
	for i := range report.Repeats {
		for _, depth := range []int{0, report.Prefix.PrefixTokens} {
			for _, c := range experiment.DefaultToolComponentCases(depth) {
				ev, turn, disposition := measurePrefixComponent(ctx, b, report, c, prefix)
				if disposition != "" {
					report.ComponentGaps = append(report.ComponentGaps, componentGap{Depth: depth, Case: c.ID, Repeat: i + 1, Turn: turn, Disposition: disposition})
				}
				// Only counters cross into the receipt. Reasons can quote model data.
				evaluations = append(evaluations, ev)
			}
		}
	}
	report.ComponentSummary = experiment.SummarizeToolComponentsByDepth(evaluations)
}

func componentRequest(c experiment.ToolComponentCase, prefix string) ([]ollama.Message, []ollama.Tool) {
	tools := []ollama.Tool{{Type: "function", Function: ollama.ToolFunction{
		Name: "lookup_record", Description: "Look up a record by numeric ID without changing it.",
		Parameters: map[string]any{
			"type": "object", "properties": map[string]any{"record_id": map[string]string{"type": "integer"}, "include_owner": map[string]string{"type": "boolean"}},
			"required": []string{"record_id", "include_owner"},
		},
	}}}
	prompt := fmt.Sprintf("Look up record %v with include_owner true. Report the status and owner or state that the record was not found.", c.ExpectedArgs["record_id"])
	if c.Kind == experiment.ToolCaseNoToolAbstain {
		prompt = "The service uses " + c.DirectFact + ". Repeat the port fact from this message without using a tool."
	}
	if c.DepthTokens > 0 {
		prompt = prefix + "\n\n" + prompt
	}
	return []ollama.Message{{Role: "user", Content: prompt}}, tools
}

func measurePrefixComponent(ctx context.Context, b llm.Backend, report *prefixExperimentReport, c experiment.ToolComponentCase, prefix string) (experiment.ToolComponentEvaluation, string, string) {
	msgs, tools := componentRequest(c, prefix)
	call, metrics, err := b.Chat(ctx, report.Model, msgs, tools, report.Sampling)
	if gap := prefixGap(metrics, report.Sampling, err); gap != "" {
		return experiment.ToolComponentEvaluation{DepthTokens: c.DepthTokens}, "selection", gap
	}
	trace := experiment.ToolComponentTrace{CallTurn: call, FinalAnswer: call.Content}
	first := experiment.GradeToolComponents(c, trace)
	if !first.Selection.Pass || !first.ExactTypedArgs.Pass || c.Kind == experiment.ToolCaseNoToolAbstain {
		return first, "", ""
	}
	trace.LookupExecuted = true
	trace.LookupFound, trace.LookupStatus, trace.LookupOwner = c.LookupFound, c.ReturnedStatus, c.ReturnedOwner
	payload, err := json.Marshal(map[string]any{"found": c.LookupFound, "owner": c.ReturnedOwner, "status": c.ReturnedStatus})
	if err != nil {
		return experiment.ToolComponentEvaluation{DepthTokens: c.DepthTokens}, "lookup", "unavailable"
	}
	result := ollama.Message{Role: "tool", ToolCallID: call.ToolCalls[0].ID, ToolName: c.ExpectedTool, Content: string(payload)}
	final, m, err := b.Chat(ctx, report.Model, append(msgs, call, result), tools, report.Sampling)
	trace.FinalAnswer = final.Content
	if len(final.ToolCalls) > 0 {
		trace.FinalAnswer = ""
	}
	grade := experiment.GradeToolComponents(c, trace)
	if gap := prefixGap(m, report.Sampling, err); gap != "" {
		grade.EvidenceReflection = experiment.ComponentOutcome{}
		return grade, "reflection", gap
	}
	return grade, "", ""
}

// Faults, incomplete generations and refusals are not failed quality trials.
func prefixGap(metrics ollama.Metrics, sampling ollama.Sampling, err error) string {
	switch {
	case err != nil:
		return "unavailable"
	case metrics.ExplicitRefusal:
		return "refused"
	case metrics.Truncated:
		return "truncated"
	case metrics.PromptTokens > sampling.NumCtx-sampling.NumPredict:
		return "over_budget"
	default:
		return ""
	}
}
