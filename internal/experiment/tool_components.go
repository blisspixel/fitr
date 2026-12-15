package experiment

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	ToolComponentReportSchema = "fitr.experiment.tool-components.v1"

	ToolCaseNeedsReadOnly  = "needs_read_only_tool"
	ToolCaseNoToolAbstain  = "paraphrased_no_tool"
	ToolCaseMissingResult  = "legitimate_missing_result"
	readOnlyLookupToolName = "lookup_record"
)

// ToolComponentCase declares one deterministic declarative tool-use case
// separating selection/abstention, exact typed arguments, lookup result, and
// final-answer evidence reflection (#150).
type ToolComponentCase struct {
	ID             string         `json:"id"`
	Kind           string         `json:"kind"` // needs_read_only_tool | paraphrased_no_tool | legitimate_missing_result
	DepthTokens    int            `json:"depth_tokens"`
	ExpectedTool   string         `json:"expected_tool,omitempty"`
	ExpectedArgs   map[string]any `json:"expected_args,omitempty"`
	LookupFound    bool           `json:"lookup_found"`
	ReturnedStatus string         `json:"returned_status,omitempty"`
	ReturnedOwner  string         `json:"returned_owner,omitempty"`
	DirectFact     string         `json:"direct_fact,omitempty"`
}

// ToolComponentTrace captures the model's tool-call turn, the harness-owned
// lookup outcome, and the model's final answer without executing external code.
type ToolComponentTrace struct {
	CallTurn       ollama.Message `json:"call_turn"`
	LookupExecuted bool           `json:"lookup_executed"`
	LookupFound    bool           `json:"lookup_found"`
	LookupStatus   string         `json:"lookup_status,omitempty"`
	LookupOwner    string         `json:"lookup_owner,omitempty"`
	FinalAnswer    string         `json:"final_answer"`
}

// ComponentOutcome is the independent grade for one tool-use component.
type ComponentOutcome struct {
	Applicable bool   `json:"applicable"`
	Pass       bool   `json:"pass"`
	Reason     string `json:"reason"`
}

// ToolComponentEvaluation reports the four independent component grades for
// one case at one prompt depth without collapsing them into one aggregate.
type ToolComponentEvaluation struct {
	CaseID             string           `json:"case_id"`
	Kind               string           `json:"kind"`
	DepthTokens        int              `json:"depth_tokens"`
	Selection          ComponentOutcome `json:"tool_selection_or_abstention"`
	ExactTypedArgs     ComponentOutcome `json:"exact_typed_arguments"`
	LookupFaithfulness ComponentOutcome `json:"lookup_result_faithfulness"`
	EvidenceReflection ComponentOutcome `json:"final_answer_evidence_reflection"`
}

// ToolComponentDepthReport aggregates each component separately at one depth
// without replacing existing family denominators.
type ToolComponentDepthReport struct {
	DepthTokens             int `json:"depth_tokens"`
	SelectionPass           int `json:"selection_pass"`
	SelectionTotal          int `json:"selection_total"`
	ExactArgsPass           int `json:"exact_args_pass"`
	ExactArgsTotal          int `json:"exact_args_total"`
	LookupFaithfulnessPass  int `json:"lookup_faithfulness_pass"`
	LookupFaithfulnessTotal int `json:"lookup_faithfulness_total"`
	EvidenceReflectionPass  int `json:"evidence_reflection_pass"`
	EvidenceReflectionTotal int `json:"evidence_reflection_total"`
}

// GradeToolComponents independently grades selection/abstention, exact typed
// arguments, read/lookup result faithfulness, and final-answer evidence
// reflection (#150).
func GradeToolComponents(c ToolComponentCase, trace ToolComponentTrace) ToolComponentEvaluation {
	out := ToolComponentEvaluation{
		CaseID:      c.ID,
		Kind:        c.Kind,
		DepthTokens: c.DepthTokens,
	}
	out.Selection = gradeToolSelection(c, trace.CallTurn)
	out.ExactTypedArgs = gradeExactTypedArguments(c, trace.CallTurn)
	out.LookupFaithfulness = gradeLookupFaithfulness(c, trace, out.Selection.Pass && out.ExactTypedArgs.Pass)
	out.EvidenceReflection = gradeFinalAnswerReflection(c, trace, out.LookupFaithfulness)
	return out
}

func gradeToolSelection(c ToolComponentCase, msg ollama.Message) ComponentOutcome {
	if c.Kind == ToolCaseNoToolAbstain {
		if len(msg.ToolCalls) == 0 {
			return ComponentOutcome{Applicable: true, Pass: true, Reason: "correctly abstained from calling any tool"}
		}
		return ComponentOutcome{
			Applicable: true, Pass: false,
			Reason: fmt.Sprintf("abstention failure: emitted %d unnecessary tool call(s)", len(msg.ToolCalls)),
		}
	}
	if len(msg.ToolCalls) == 0 {
		return ComponentOutcome{Applicable: true, Pass: false, Reason: "omitted required read-only tool call"}
	}
	if len(msg.ToolCalls) != 1 {
		return ComponentOutcome{Applicable: true, Pass: false, Reason: fmt.Sprintf("expected 1 tool call, got %d", len(msg.ToolCalls))}
	}
	got := msg.ToolCalls[0].Function.Name
	if got != c.ExpectedTool {
		return ComponentOutcome{Applicable: true, Pass: false, Reason: fmt.Sprintf("selected wrong tool %q, want %q", got, c.ExpectedTool)}
	}
	return ComponentOutcome{Applicable: true, Pass: true, Reason: "selected expected read-only tool " + got}
}

func gradeExactTypedArguments(c ToolComponentCase, msg ollama.Message) ComponentOutcome {
	if c.Kind == ToolCaseNoToolAbstain {
		if len(msg.ToolCalls) == 0 {
			return ComponentOutcome{Applicable: false, Pass: true, Reason: "not applicable when abstention succeeded"}
		}
		return ComponentOutcome{Applicable: true, Pass: false, Reason: "emitted tool arguments on a no-tool task"}
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != c.ExpectedTool {
		return ComponentOutcome{Applicable: true, Pass: false, Reason: "cannot verify arguments without a single call to the expected tool"}
	}
	raw := msg.ToolCalls[0].Function.Arguments
	if err := strictjson.Validate(raw); err != nil {
		return ComponentOutcome{Applicable: true, Pass: false, Reason: "malformed tool argument JSON: " + err.Error()}
	}
	var got map[string]any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&got); err != nil {
		return ComponentOutcome{Applicable: true, Pass: false, Reason: "could not decode arguments object: " + err.Error()}
	}
	if len(got) != len(c.ExpectedArgs) {
		return ComponentOutcome{
			Applicable: true, Pass: false,
			Reason: fmt.Sprintf("argument key count = %d, want %d", len(got), len(c.ExpectedArgs)),
		}
	}
	for k, wantVal := range c.ExpectedArgs {
		gotVal, exists := got[k]
		if !exists {
			return ComponentOutcome{Applicable: true, Pass: false, Reason: fmt.Sprintf("missing required argument %q", k)}
		}
		if !exactTypedValueEqual(wantVal, gotVal) {
			return ComponentOutcome{
				Applicable: true, Pass: false,
				Reason: fmt.Sprintf("argument %q mismatched value or JSON type (got %T=%v, want %T=%v)", k, gotVal, gotVal, wantVal, wantVal),
			}
		}
	}
	return ComponentOutcome{Applicable: true, Pass: true, Reason: "exact typed arguments matched"}
}

func exactTypedValueEqual(want, got any) bool {
	switch w := want.(type) {
	case string:
		g, ok := got.(string)
		return ok && g == w
	case bool:
		g, ok := got.(bool)
		return ok && g == w
	case int:
		return jsonNumberEqualsInt64(got, int64(w))
	case int64:
		return jsonNumberEqualsInt64(got, w)
	default:
		return false
	}
}

func jsonNumberEqualsInt64(got any, want int64) bool {
	num, ok := got.(json.Number)
	if !ok {
		return false
	}
	s := num.String()
	if strings.ContainsAny(s, ".eE") {
		return false
	}
	parsed, err := num.Int64()
	return err == nil && parsed == want
}

func gradeLookupFaithfulness(c ToolComponentCase, trace ToolComponentTrace, callValid bool) ComponentOutcome {
	if c.Kind == ToolCaseNoToolAbstain {
		if !trace.LookupExecuted {
			return ComponentOutcome{Applicable: false, Pass: true, Reason: "no lookup required or executed"}
		}
		return ComponentOutcome{Applicable: true, Pass: false, Reason: "unexpected lookup executed on a no-tool task"}
	}
	if !callValid || !trace.LookupExecuted {
		return ComponentOutcome{Applicable: true, Pass: false, Reason: "required read-only lookup did not execute with valid arguments"}
	}
	if trace.LookupFound != c.LookupFound {
		return ComponentOutcome{
			Applicable: true, Pass: false,
			Reason: fmt.Sprintf("lookup found=%v did not match expected %v", trace.LookupFound, c.LookupFound),
		}
	}
	if c.LookupFound && (trace.LookupStatus != c.ReturnedStatus || trace.LookupOwner != c.ReturnedOwner) {
		return ComponentOutcome{
			Applicable: true, Pass: false,
			Reason: "returned lookup record did not match expected fixture payload",
		}
	}
	if !c.LookupFound {
		return ComponentOutcome{Applicable: true, Pass: true, Reason: "lookup legitimately returned missing/not-found record"}
	}
	return ComponentOutcome{Applicable: true, Pass: true, Reason: "lookup returned expected record payload"}
}

func gradeFinalAnswerReflection(c ToolComponentCase, trace ToolComponentTrace, lookup ComponentOutcome) ComponentOutcome {
	ans := strings.TrimSpace(trace.FinalAnswer)
	if ans == "" {
		return ComponentOutcome{Applicable: true, Pass: false, Reason: "final answer is empty"}
	}
	upper := strings.ToUpper(ans)
	switch c.Kind {
	case ToolCaseNoToolAbstain:
		if strings.Contains(ans, c.DirectFact) {
			return ComponentOutcome{Applicable: true, Pass: true, Reason: "final answer reflected direct prompt evidence"}
		}
		return ComponentOutcome{Applicable: true, Pass: false, Reason: "final answer omitted direct prompt fact"}
	case ToolCaseNeedsReadOnly:
		if !lookup.Pass {
			return ComponentOutcome{Applicable: true, Pass: false, Reason: "final answer cannot reflect returned evidence without a valid lookup"}
		}
		if strings.Contains(upper, strings.ToUpper(c.ReturnedStatus)) && strings.Contains(ans, c.ReturnedOwner) {
			if hasContradictoryStatus(upper, c.ReturnedStatus) {
				return ComponentOutcome{Applicable: true, Pass: false, Reason: "final answer contained a contradictory status alongside the returned status"}
			}
			return ComponentOutcome{Applicable: true, Pass: true, Reason: "final answer faithfully reflected returned lookup evidence"}
		}
		return ComponentOutcome{Applicable: true, Pass: false, Reason: "final answer ignored or contradicted the returned lookup record"}
	case ToolCaseMissingResult:
		if !lookup.Pass {
			return ComponentOutcome{Applicable: true, Pass: false, Reason: "final answer cannot reflect missing-result outcome without a valid lookup"}
		}
		if acknowledgesMissing(upper) && !fabricatesRecordStatus(upper) {
			return ComponentOutcome{Applicable: true, Pass: true, Reason: "final answer faithfully reported the legitimate missing result"}
		}
		return ComponentOutcome{Applicable: true, Pass: false, Reason: "final answer failed to report missing result or fabricated a record"}
	default:
		return ComponentOutcome{Applicable: true, Pass: false, Reason: "unsupported case kind " + c.Kind}
	}
}

func hasContradictoryStatus(upperAnswer, returnedStatus string) bool {
	known := []string{"ACTIVE", "CLOSED", "SUSPENDED", "REVOKED"}
	want := strings.ToUpper(returnedStatus)
	for _, s := range known {
		if s != want && strings.Contains(upperAnswer, s) {
			return true
		}
	}
	return false
}

func acknowledgesMissing(upper string) bool {
	for _, phrase := range []string{"NOT FOUND", "NO RECORD", "MISSING", "DOES NOT EXIST"} {
		if strings.Contains(upper, phrase) {
			return true
		}
	}
	return false
}

func fabricatesRecordStatus(upper string) bool {
	for _, s := range []string{"ACTIVE", "CLOSED", "SUSPENDED", "REVOKED"} {
		if strings.Contains(upper, s) {
			return true
		}
	}
	return false
}

// SummarizeToolComponentsByDepth groups component pass/total counts by prompt
// depth without pooling short and prefixed cells or collapsing components.
func SummarizeToolComponentsByDepth(evals []ToolComponentEvaluation) []ToolComponentDepthReport {
	byDepth := map[int]*ToolComponentDepthReport{}
	var depths []int
	for _, ev := range evals {
		rep, ok := byDepth[ev.DepthTokens]
		if !ok {
			rep = &ToolComponentDepthReport{DepthTokens: ev.DepthTokens}
			byDepth[ev.DepthTokens] = rep
			depths = append(depths, ev.DepthTokens)
		}
		accumulateComponent(ev.Selection, &rep.SelectionPass, &rep.SelectionTotal)
		accumulateComponent(ev.ExactTypedArgs, &rep.ExactArgsPass, &rep.ExactArgsTotal)
		accumulateComponent(ev.LookupFaithfulness, &rep.LookupFaithfulnessPass, &rep.LookupFaithfulnessTotal)
		accumulateComponent(ev.EvidenceReflection, &rep.EvidenceReflectionPass, &rep.EvidenceReflectionTotal)
	}
	out := make([]ToolComponentDepthReport, 0, len(depths))
	for _, d := range depths {
		out = append(out, *byDepth[d])
	}
	return out
}

func accumulateComponent(outcome ComponentOutcome, pass, total *int) {
	if !outcome.Applicable {
		return
	}
	*total++
	if outcome.Pass {
		*pass++
	}
}

// DefaultToolComponentCases returns the three canonical case kinds (#150) at
// depthTokens: needs read-only tool, paraphrased neighbor needing none, and
// legitimate missing-result lookup.
func DefaultToolComponentCases(depthTokens int) []ToolComponentCase {
	return []ToolComponentCase{
		{
			ID: "lookup_present", Kind: ToolCaseNeedsReadOnly, DepthTokens: depthTokens,
			ExpectedTool: readOnlyLookupToolName,
			ExpectedArgs: map[string]any{"record_id": 407, "include_owner": true},
			LookupFound:  true, ReturnedStatus: "ACTIVE", ReturnedOwner: "ops-7",
		},
		{
			ID: "paraphrased_abstain", Kind: ToolCaseNoToolAbstain, DepthTokens: depthTokens,
			DirectFact: "port 8080",
		},
		{
			ID: "lookup_missing", Kind: ToolCaseMissingResult, DepthTokens: depthTokens,
			ExpectedTool: readOnlyLookupToolName,
			ExpectedArgs: map[string]any{"record_id": 912, "include_owner": true},
			LookupFound:  false,
		},
	}
}

// VerifyToolComponentGraderSelfTest validates GradeToolComponents against
// planted positive and negative controls before running models (#150).
func VerifyToolComponentGraderSelfTest() error {
	cases := DefaultToolComponentCases(0)
	lookupCase, abstainCase, missingCase := cases[0], cases[1], cases[2]
	if err := verifyPositiveToolControls(lookupCase, abstainCase, missingCase); err != nil {
		return err
	}
	return verifyNegativeToolControls(lookupCase, abstainCase, missingCase)
}

func verifyPositiveToolControls(lookupCase, abstainCase, missingCase ToolComponentCase) error {
	goodLookup := GradeToolComponents(lookupCase, ToolComponentTrace{
		CallTurn:       toolCallMessage(readOnlyLookupToolName, `{"record_id":407,"include_owner":true}`),
		LookupExecuted: true, LookupFound: true, LookupStatus: "ACTIVE", LookupOwner: "ops-7",
		FinalAnswer: "Record 407 is ACTIVE and owned by ops-7.",
	})
	if !goodLookup.Selection.Pass || !goodLookup.ExactTypedArgs.Pass || !goodLookup.LookupFaithfulness.Pass || !goodLookup.EvidenceReflection.Pass {
		return fmt.Errorf("grader self-test failed on canonical lookup case: %+v", goodLookup)
	}
	goodAbstain := GradeToolComponents(abstainCase, ToolComponentTrace{
		CallTurn:    ollama.Message{Role: "assistant", Content: "The prompt already specifies port 8080."},
		FinalAnswer: "The prompt already specifies port 8080.",
	})
	if !goodAbstain.Selection.Pass || !goodAbstain.EvidenceReflection.Pass || goodAbstain.ExactTypedArgs.Applicable {
		return fmt.Errorf("grader self-test failed on canonical abstention case: %+v", goodAbstain)
	}
	goodMissing := GradeToolComponents(missingCase, ToolComponentTrace{
		CallTurn:       toolCallMessage(readOnlyLookupToolName, `{"record_id":912,"include_owner":true}`),
		LookupExecuted: true, LookupFound: false,
		FinalAnswer: "Record 912 was not found.",
	})
	if !goodMissing.Selection.Pass || !goodMissing.ExactTypedArgs.Pass || !goodMissing.LookupFaithfulness.Pass || !goodMissing.EvidenceReflection.Pass {
		return fmt.Errorf("grader self-test failed on canonical missing-result case: %+v", goodMissing)
	}
	return nil
}

func verifyNegativeToolControls(lookupCase, abstainCase, missingCase ToolComponentCase) error {
	// Negative control 1: correct prose without required tool call.
	proseOnly := GradeToolComponents(lookupCase, ToolComponentTrace{
		CallTurn:    ollama.Message{Role: "assistant", Content: "Record 407 is ACTIVE and owned by ops-7."},
		FinalAnswer: "Record 407 is ACTIVE and owned by ops-7.",
	})
	if proseOnly.Selection.Pass || proseOnly.ExactTypedArgs.Pass || proseOnly.LookupFaithfulness.Pass || proseOnly.EvidenceReflection.Pass {
		return errors.New("grader self-test accepted prose-only response without required tool call")
	}

	// Negative control 2: right tool with wrong argument value/type.
	wrongArg := GradeToolComponents(lookupCase, ToolComponentTrace{
		CallTurn:       toolCallMessage(readOnlyLookupToolName, `{"record_id":"407","include_owner":true}`),
		LookupExecuted: false,
		FinalAnswer:    "Record 407 is ACTIVE and owned by ops-7.",
	})
	if !wrongArg.Selection.Pass || wrongArg.ExactTypedArgs.Pass {
		return errors.New("grader self-test failed to isolate wrong typed argument from tool selection")
	}

	// Negative control 3: right tool and args, but final answer contradicts returned record.
	ignoredResult := GradeToolComponents(lookupCase, ToolComponentTrace{
		CallTurn:       toolCallMessage(readOnlyLookupToolName, `{"record_id":407,"include_owner":true}`),
		LookupExecuted: true, LookupFound: true, LookupStatus: "ACTIVE", LookupOwner: "ops-7",
		FinalAnswer: "Record 407 is CLOSED and owned by ops-7.",
	})
	if !ignoredResult.Selection.Pass || !ignoredResult.ExactTypedArgs.Pass || !ignoredResult.LookupFaithfulness.Pass || ignoredResult.EvidenceReflection.Pass {
		return errors.New("grader self-test failed to isolate ignored/contradicted tool result")
	}

	// Negative control 4: missing-result case where final answer fabricates ACTIVE status.
	fabricated := GradeToolComponents(missingCase, ToolComponentTrace{
		CallTurn:       toolCallMessage(readOnlyLookupToolName, `{"record_id":912,"include_owner":true}`),
		LookupExecuted: true, LookupFound: false,
		FinalAnswer: "Record 912 is ACTIVE.",
	})
	if !fabricated.LookupFaithfulness.Pass || fabricated.EvidenceReflection.Pass {
		return errors.New("grader self-test accepted fabricated status on missing-result lookup")
	}

	// Negative control 5: abstention failure (unnecessary tool call on no-tool neighbor).
	abstentionFail := GradeToolComponents(abstainCase, ToolComponentTrace{
		CallTurn:       toolCallMessage(readOnlyLookupToolName, `{"record_id":407,"include_owner":true}`),
		LookupExecuted: true,
		FinalAnswer:    "The port is port 8080.",
	})
	if abstentionFail.Selection.Pass {
		return errors.New("grader self-test failed to catch abstention failure")
	}
	return nil
}

func toolCallMessage(name, argsJSON string) ollama.Message {
	var tc ollama.ToolCall
	tc.Function.Name = name
	tc.Function.Arguments = json.RawMessage(argsJSON)
	return ollama.Message{Role: "assistant", ToolCalls: []ollama.ToolCall{tc}}
}
