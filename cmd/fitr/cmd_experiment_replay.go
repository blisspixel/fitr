package main

import (
	"encoding/json"
	"reflect"

	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/render"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const maxTimingReportBytes = 1 << 20

func cmdExperimentReplay(args []string) int {
	fs := commandFlags("experiment replay")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 || !render.ValidMode(*mode) {
		errPrint("expected one timing report and a valid display mode", "", "fitr experiment replay <report.json> [--display auto|rich|plain|json|none]")
		return exitUsage
	}
	raw, err := boundedio.ReadFile(fs.Arg(0), maxTimingReportBytes)
	if err != nil {
		errPrint("could not read timing report", "", "use a readable regular file up to 1 MiB")
		return exitError
	}
	// The schema only selects a decoder. Both require the exact wire shape,
	// recompute the analysis and check the entire result including its digest.
	var header struct {
		Schema string `json:"schema"`
	}
	if json.Unmarshal(raw, &header) == nil {
		switch header.Schema {
		case experiment.DepthReportSchema:
			if r, ok := replayDepth(raw); ok {
				complete := r.Steps[len(r.Steps)-1].Outcome == "measured"
				return displayTiming(*mode, r, renderDepthTiming(r), complete)
			}
		case experiment.ABReportSchema:
			if r, ok := replayPair(raw); ok {
				return displayTiming(*mode, r, renderABTiming(r), true)
			}
		case experiment.PromptRenderReportSchema:
			if r, ok := replayPromptRenderReport(raw); ok {
				return displayPromptRender(*mode, r)
			}
		case experiment.DecodingReportSchema:
			if r, ok := replayDecodingReport(raw); ok {
				return displayDecoding(*mode, r)
			}
		}
	}
	errPrint("invalid, changed or unsealed timing report", "", "use the --out report from fitr experiment depth --live, ab --live, prompt-render --live, or decoding --live")
	return exitError
}

func replayPromptRenderReport(raw []byte) (experiment.PromptRenderReport, bool) {
	rep, err := experiment.ReplayPromptRender(raw)
	return rep, err == nil
}

func replayDecodingReport(raw []byte) (experiment.DecodingReport, bool) {
	rep, err := experiment.ReplayDecodingReport(raw)
	return rep, err == nil
}

func replayDepth(raw []byte) (depthResult, bool) {
	var saved depthResult
	if strictjson.UnmarshalExact(raw, &saved) != nil || !saved.ValidLiveMeasurements() {
		return depthResult{}, false
	}
	result, err := newDepthResult(saved.Plan, saved.Steps)
	return result, err == nil && reflect.DeepEqual(result, saved)
}

func replayPair(raw []byte) (abResult, bool) {
	var saved abResult
	if strictjson.UnmarshalExact(raw, &saved) != nil {
		return abResult{}, false
	}
	result, err := newABResult(saved.Plan, saved.Observations, saved.Samples)
	return result, err == nil && reflect.DeepEqual(result, saved)
}
