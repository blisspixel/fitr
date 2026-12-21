package eval

import (
	"strings"

	"github.com/blisspixel/fitr/internal/score"
)

const (
	// ReasoningBudgetStarvation marks truncation inside reasoning with no visible final answer.
	ReasoningBudgetStarvation = "thinking_budget_starvation"

	// ReasoningUnclosedTrace marks an inline <think> trace that terminated before closing.
	ReasoningUnclosedTrace = "unclosed_thinking_trace"

	// ReasoningThinkingLoop marks a degenerate repetition loop inside a reasoning trace.
	ReasoningThinkingLoop = "thinking_loop_degeneracy"

	thinkOpenTag  = "<think>"
	thinkCloseTag = "</think>"
)

// ReasoningDiagnosis classifies failure modes attributable to reasoning-token
// starvation or thinking-trace degeneration without exposing raw model text.
type ReasoningDiagnosis struct {
	Disposition        string
	ThinkingChars      int
	ThinkingLoop       bool
	ThinkingRepetition *score.Repetition
}

// ClassifyReasoningFailure separates thinking-budget exhaustion, unclosed
// inline traces, and reasoning-trace repetition loops from ordinary wrong
// answers. It never strips thinking tags to manufacture a passing answer.
func ClassifyReasoningFailure(visibleContent, thinkingChannel string, truncated bool) ReasoningDiagnosis {
	inlineThink, outsideVisible, unclosed := extractThinkingParts(visibleContent)
	thinkingText := thinkingChannel
	if thinkingText == "" {
		thinkingText = inlineThink
	}
	outsideTrim := strings.TrimSpace(outsideVisible)
	diag := ReasoningDiagnosis{ThinkingChars: len(thinkingText)}
	var rep score.Repetition
	if len(thinkingText) >= 200 {
		rep = score.RepetitionMetrics(thinkingText)
		rep.Truncated = truncated
		diag.ThinkingLoop = score.IsDegenerateRepetition(rep)
	}
	switch {
	case unclosed && (truncated || outsideTrim == ""):
		diag.Disposition = ReasoningUnclosedTrace
	case truncated && outsideTrim == "" && len(thinkingText) > 0:
		diag.Disposition = ReasoningBudgetStarvation
	case diag.ThinkingLoop:
		diag.Disposition = ReasoningThinkingLoop
	}
	if diag.ThinkingLoop || (len(thinkingText) >= 200 && diag.Disposition != "") {
		repCopy := rep
		diag.ThinkingRepetition = &repCopy
	}
	return diag
}

func extractThinkingParts(visible string) (inlineThink, outside string, unclosed bool) {
	var thinkBuf, outBuf strings.Builder
	rest := visible
	for rest != "" {
		openIdx := strings.Index(rest, thinkOpenTag)
		if openIdx < 0 {
			outBuf.WriteString(rest)
			break
		}
		outBuf.WriteString(rest[:openIdx])
		afterOpen := rest[openIdx+len(thinkOpenTag):]
		closeIdx := strings.Index(afterOpen, thinkCloseTag)
		if closeIdx < 0 {
			thinkBuf.WriteString(afterOpen)
			unclosed = true
			break
		}
		thinkBuf.WriteString(afterOpen[:closeIdx])
		rest = afterOpen[closeIdx+len(thinkCloseTag):]
	}
	return thinkBuf.String(), outBuf.String(), unclosed
}
