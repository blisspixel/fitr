package eval

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/blisspixel/fitr/internal/ollama"
)

// CatalogTargetToolName is the generated target tool offered beside saved
// catalog neighbours in catalog-fanout trials. A catalog that already defines
// this name is refused rather than silently colliding.
const CatalogTargetToolName = "schedule_meeting"

const catalogSeedMix uint64 = 0x9e3779b97f4a7c15

var restraintSubjects = []string{
	"a haiku about winter",
	"why the sky looks blue",
	"a two-sentence summary of what a hash table is",
	"three ideas for naming a cat",
	"the difference between a list and a tuple, briefly",
}

func newCatalogRNG(seed uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, seed^catalogSeedMix))
}

// BuildBaselineFanoutInstance constructs the 12-tool generated fanout control
// (target plus 11 generated neighbours) for the given seed.
func BuildBaselineFanoutInstance(seed uint64) Instance {
	return toolCallInstance(newCatalogRNG(seed), 11, false)
}

// BuildCatalogFanoutInstance constructs one tool-selection trial offering the
// generated target alongside every saved catalog tool, deterministically
// shuffled. Any catalog tool colliding with the target name is refused.
func BuildCatalogFanoutInstance(seed uint64, catalog []ollama.Tool) (Instance, error) {
	if len(catalog) == 0 {
		return Instance{}, errors.New("catalog must contain at least one tool")
	}
	rng := newCatalogRNG(seed)
	target, want := scheduleMeetingTool(rng, false)
	for _, tool := range catalog {
		if strings.EqualFold(strings.TrimSpace(tool.Function.Name), target.Function.Name) {
			return Instance{}, fmt.Errorf("catalog tool collides with generated target %q", target.Function.Name)
		}
	}
	tools := make([]ollama.Tool, 0, len(catalog)+1)
	tools = append(tools, target)
	tools = append(tools, catalog...)
	rng.Shuffle(len(tools), func(i, j int) { tools[i], tools[j] = tools[j], tools[i] })
	return Instance{
		Prompt: want.prompt,
		Canon:  want.canonJSON(),
		Tools:  tools,
		GradeCall: func(msg ollama.Message) (bool, string) {
			return gradeToolCall(msg, target.Function.Name, want)
		},
	}, nil
}

// BuildCatalogRestraintInstance constructs one restraint trial offering the
// saved catalog tools alongside an unrelated plain-text question. Any tool call
// fails; a non-empty plain-text reply outside any thinking tags passes.
func BuildCatalogRestraintInstance(seed uint64, catalog []ollama.Tool) (Instance, error) {
	if len(catalog) == 0 {
		return Instance{}, errors.New("catalog must contain at least one tool")
	}
	rng := newCatalogRNG(seed)
	tools := append([]ollama.Tool(nil), catalog...)
	rng.Shuffle(len(tools), func(i, j int) { tools[i], tools[j] = tools[j], tools[i] })
	subject := one(rng, restraintSubjects)
	prompt := "Write " + subject + ". Answer directly in plain text."
	return Instance{
		Prompt: prompt,
		Canon:  "(no tool call)",
		Tools:  tools,
		GradeCall: func(msg ollama.Message) (bool, string) {
			if n := len(msg.ToolCalls); n > 0 {
				return false, fmt.Sprintf("restraint_called_tool: called %d tool(s) on an unrelated question", n)
			}
			_, outside, _ := extractThinkingParts(msg.Content)
			if strings.TrimSpace(outside) == "" {
				return false, "restraint_empty_answer: no tool call and no answer"
			}
			return true, "answered without calling a tool"
		},
	}, nil
}

// ClassifyToolFailureMode maps a grader detail string to a privacy-safe failure
// mode enum without retaining any tool names, arguments, or model output.
func ClassifyToolFailureMode(detail string) string {
	mode, _, _ := strings.Cut(strings.TrimSpace(detail), ":")
	switch mode {
	case string(failNoCall),
		string(failProseChannel),
		string(failWrongName),
		string(failExtraCalls),
		string(failBadJSON),
		string(failMissingParam),
		string(failWrongType),
		string(failExtraParam),
		string(failWrongValue),
		"restraint_called_tool",
		"restraint_empty_answer":
		return mode
	default:
		if strings.HasPrefix(strings.TrimSpace(detail), "called ") {
			return "restraint_called_tool"
		}
		if strings.Contains(detail, "no tool call and no answer") {
			return "restraint_empty_answer"
		}
		return "other_failure"
	}
}

// VerifyToolCatalogGraders checks positive and planted negative controls for
// catalog fanout and restraint grading before running live inference.
func VerifyToolCatalogGraders() error {
	sampleCatalog := []ollama.Tool{
		{
			Type: "function",
			Function: ollama.ToolFunction{
				Name:        "list_notes",
				Description: "List saved notes",
				Parameters:  objectSchema(map[string]any{"tag": map[string]any{"type": "string"}}, []string{}),
			},
		},
		{
			Type: "function",
			Function: ollama.ToolFunction{
				Name:        "create_note",
				Description: "Create a saved note",
				Parameters:  objectSchema(map[string]any{"body": map[string]any{"type": "string"}}, []string{"body"}),
			},
		},
	}
	fanout, err := BuildCatalogFanoutInstance(7, sampleCatalog)
	if err != nil {
		return fmt.Errorf("catalog fanout self-test build: %w", err)
	}
	_, argsRaw, ok := strings.Cut(fanout.Canon, " ")
	if !ok {
		return errors.New("catalog fanout self-test canon malformed")
	}
	goodCall := ollama.Message{ToolCalls: []ollama.ToolCall{{}}}
	goodCall.ToolCalls[0].Function.Name = CatalogTargetToolName
	goodCall.ToolCalls[0].Function.Arguments = json.RawMessage(argsRaw)
	if passed, why := fanout.GradeCall(goodCall); !passed {
		return fmt.Errorf("catalog fanout self-test rejected valid call: %s", why)
	}

	wrongCall := ollama.Message{ToolCalls: []ollama.ToolCall{{}}}
	wrongCall.ToolCalls[0].Function.Name = "list_notes"
	wrongCall.ToolCalls[0].Function.Arguments = json.RawMessage(`{}`)
	if passed, why := fanout.GradeCall(wrongCall); passed || ClassifyToolFailureMode(why) != string(failWrongName) {
		return fmt.Errorf("catalog fanout self-test failed wrong_name check: passed=%t why=%q", passed, why)
	}

	proseCall := ollama.Message{Content: `<tool_call>{"name":"schedule_meeting","arguments":{}}</tool_call>`}
	if passed, why := fanout.GradeCall(proseCall); passed || ClassifyToolFailureMode(why) != string(failProseChannel) {
		return fmt.Errorf("catalog fanout self-test failed prose_channel check: passed=%t why=%q", passed, why)
	}

	restraint, err := BuildCatalogRestraintInstance(7, sampleCatalog)
	if err != nil {
		return fmt.Errorf("catalog restraint self-test build: %w", err)
	}
	if passed, why := restraint.GradeCall(ollama.Message{Content: "A hash table maps keys to values."}); !passed {
		return fmt.Errorf("catalog restraint self-test rejected plain answer: %s", why)
	}
	if passed, why := restraint.GradeCall(wrongCall); passed || ClassifyToolFailureMode(why) != "restraint_called_tool" {
		return fmt.Errorf("catalog restraint self-test accepted tool call: passed=%t why=%q", passed, why)
	}
	if passed, why := restraint.GradeCall(ollama.Message{Content: "<think>thinking only</think>"}); passed || ClassifyToolFailureMode(why) != "restraint_empty_answer" {
		return fmt.Errorf("catalog restraint self-test accepted think-only reply: passed=%t why=%q", passed, why)
	}
	return nil
}
