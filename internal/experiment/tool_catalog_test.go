package experiment

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
)

func buildFixtureCatalogJSON(t *testing.T, count int, prefix string, withComplex bool) []byte {
	t.Helper()
	tools := make([]map[string]any, 0, count)
	for i := range count {
		schema := map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "description": fmt.Sprintf("Query for %s_%02d", prefix, i)},
				"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
			},
			"required": []string{"query"},
		}
		if withComplex && i == 0 {
			schema["$defs"] = map[string]any{"filter": map[string]any{"type": "object"}}
			schema["oneOf"] = []any{
				map[string]any{"required": []string{"query"}},
				map[string]any{"$ref": "#/$defs/filter"},
			}
			schema["if"] = map[string]any{"properties": map[string]any{"limit": map[string]any{"minimum": 50}}}
			schema["then"] = map[string]any{"required": []string{"query"}}
		}
		tools = append(tools, map[string]any{
			"name":        fmt.Sprintf("%s_tool_%02d", prefix, i),
			"description": fmt.Sprintf("Private catalog description %s number %02d", prefix, i),
			"inputSchema": schema,
		})
	}
	raw, err := json.Marshal(map[string]any{"tools": tools})
	if err != nil {
		t.Fatalf("marshal fixture catalog: %v", err)
	}
	return raw
}

func TestParseToolCatalogValidAndCanonicalDigest(t *testing.T) {
	// 44-tool catalog (matching realistic MCP server scale cited in #249).
	raw := buildFixtureCatalogJSON(t, 44, "numinous_secret", true)
	parsed, err := ParseToolCatalog(raw)
	if err != nil {
		t.Fatalf("ParseToolCatalog: %v", err)
	}
	if parsed.Summary.ToolCount != 44 || len(parsed.Tools) != 44 {
		t.Fatalf("tool count = %d/%d, want 44", parsed.Summary.ToolCount, len(parsed.Tools))
	}
	if parsed.Summary.SchemaBytes <= 0 || parsed.Summary.RawBytes != len(raw) {
		t.Fatalf("unexpected byte counts: schema=%d raw=%d", parsed.Summary.SchemaBytes, parsed.Summary.RawBytes)
	}
	if parsed.Summary.ComplexSchemaToolCount != 1 {
		t.Fatalf("complex_schema_tool_count = %d, want 1", parsed.Summary.ComplexSchemaToolCount)
	}
	for _, wantKW := range []string{"$defs", "$ref", "if", "oneOf", "then"} {
		found := false
		for _, kw := range parsed.Summary.ComplexSchemaKeywords {
			if kw == wantKW {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected complex keyword %q in %v", wantKW, parsed.Summary.ComplexSchemaKeywords)
		}
	}

	// JSON-RPC 2.0 envelope wrapping the same tools must produce the exact same CatalogSHA256.
	envelope := []byte(`{"jsonrpc":"2.0","id":1,"result":` + string(raw) + `}`)
	parsedEnv, err := ParseToolCatalog(envelope)
	if err != nil {
		t.Fatalf("ParseToolCatalog envelope: %v", err)
	}
	if parsedEnv.Summary.CatalogSHA256 != parsed.Summary.CatalogSHA256 {
		t.Fatalf("envelope digest %s != direct digest %s", parsedEnv.Summary.CatalogSHA256, parsed.Summary.CatalogSHA256)
	}

	// A second unrelated catalog parses cleanly with a distinct digest.
	otherRaw := buildFixtureCatalogJSON(t, 16, "gitops_server", false)
	otherParsed, err := ParseToolCatalog(otherRaw)
	if err != nil {
		t.Fatalf("ParseToolCatalog second catalog: %v", err)
	}
	if otherParsed.Summary.ToolCount != 16 || otherParsed.Summary.CatalogSHA256 == parsed.Summary.CatalogSHA256 {
		t.Fatalf("unexpected second catalog summary: %+v", otherParsed.Summary)
	}
}

func TestParseToolCatalogPlantedNegativeControls(t *testing.T) {
	cases := []struct {
		name    string
		payload string
		wantErr string
	}{
		{
			name:    "truncated_paginated_catalog_nextCursor",
			payload: `{"tools":[{"name":"a","inputSchema":{"type":"object"}}],"nextCursor":"page-2"}`,
			wantErr: "nextCursor",
		},
		{
			name:    "duplicate_tool_names",
			payload: `{"tools":[{"name":"dup","inputSchema":{"type":"object"}},{"name":"DUP","inputSchema":{"type":"object"}}]}`,
			wantErr: "duplicates",
		},
		{
			name:    "target_name_collision",
			payload: `{"tools":[{"name":"schedule_meeting","inputSchema":{"type":"object"}}]}`,
			wantErr: "collides",
		},
		{
			name:    "missing_input_schema",
			payload: `{"tools":[{"name":"a","description":"no schema"}]}`,
			wantErr: "inputSchema",
		},
		{
			name:    "non_object_input_schema_type",
			payload: `{"tools":[{"name":"a","inputSchema":{"type":"array"}}]}`,
			wantErr: `must be "object"`,
		},
		{
			name:    "duplicate_json_keys_strictjson",
			payload: `{"tools":[{"name":"a","name":"b","inputSchema":{"type":"object"}}]}`,
			wantErr: "duplicate JSON object name",
		},
		{
			name:    "jsonrpc_error_envelope",
			payload: `{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"denied"}}`,
			wantErr: "error",
		},
		{
			name:    "empty_tools_array",
			payload: `{"tools":[]}`,
			wantErr: "empty",
		},
		{
			name:    "whitespace_in_tool_name",
			payload: `{"tools":[{"name":"bad name","inputSchema":{"type":"object"}}]}`,
			wantErr: "whitespace",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseToolCatalog([]byte(tc.payload))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("ParseToolCatalog(%s) err = %v, want substring %q", tc.name, err, tc.wantErr)
			}
		})
	}
}

func buildPassingCatalogReport(t *testing.T) ToolCatalogReport {
	t.Helper()
	rawCatalog := buildFixtureCatalogJSON(t, 44, "private_vault", true)
	parsed, err := ParseToolCatalog(rawCatalog)
	if err != nil {
		t.Fatalf("ParseToolCatalog: %v", err)
	}
	plan, err := NewToolCatalogPlan(ToolCatalogPlanSpec{
		Model:           "qwen2.5:14b",
		Backend:         "ollama",
		DeclaredContext: 28672,
		OutputReserve:   512,
		TrialsPerArm:    4,
		Seed:            7,
		IncludeBaseline: true,
		Catalog:         parsed.Summary,
	})
	if err != nil {
		t.Fatalf("NewToolCatalogPlan: %v", err)
	}
	var trials []ToolCatalogTrial
	for i := 1; i <= 4; i++ {
		seed := plan.Seed + uint64(i-1)
		trials = append(trials,
			ToolCatalogTrial{Arm: ToolCatalogArmBaseline, TrialIndex: i, Seed: seed, Disposition: ToolCatalogDispPassed, PromptTokens: new(1450), OutputTokens: new(38), WallSeconds: 0.4},
			ToolCatalogTrial{Arm: ToolCatalogArmSelection, TrialIndex: i, Seed: seed, Disposition: ToolCatalogDispPassed, PromptTokens: new(21466), OutputTokens: new(41), WallSeconds: 2.1},
			ToolCatalogTrial{Arm: ToolCatalogArmRestraint, TrialIndex: i, Seed: seed, Disposition: ToolCatalogDispPassed, PromptTokens: new(21310), OutputTokens: new(24), WallSeconds: 1.9},
		)
	}
	report, err := DeriveToolCatalogReport(plan, trials)
	if err != nil {
		t.Fatalf("DeriveToolCatalogReport: %v", err)
	}
	return report
}

func TestDeriveToolCatalogReportPrivacyContextAndReplay(t *testing.T) {
	report := buildPassingCatalogReport(t)
	if report.Status != ToolCatalogStatusPass {
		t.Fatalf("status = %q, want %q", report.Status, ToolCatalogStatusPass)
	}
	if report.ContextAdvice.FitsDeclaredContext == nil || !*report.ContextAdvice.FitsDeclaredContext {
		t.Fatalf("expected catalog to fit declared context: %+v", report.ContextAdvice)
	}
	if report.ContextAdvice.MinimumContextTokens == nil || *report.ContextAdvice.MinimumContextTokens != 21978 {
		t.Fatalf("minimum_context_tokens = %v, want 21978", report.ContextAdvice.MinimumContextTokens)
	}
	if report.ContextAdvice.CatalogOverheadTokens == nil || *report.ContextAdvice.CatalogOverheadTokens <= 19000 {
		t.Fatalf("unexpected catalog overhead tokens: %+v", report.ContextAdvice)
	}
	if report.BaselineVsCatalogDelta == nil || *report.BaselineVsCatalogDelta != 0 {
		t.Fatalf("delta = %v, want 0", report.BaselineVsCatalogDelta)
	}

	// Privacy guard: serialized report must NEVER contain catalog tool names or descriptions.
	wire, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	wireText := string(wire)
	for _, forbidden := range []string{"private_vault", "Private catalog description"} {
		if strings.Contains(wireText, forbidden) {
			t.Fatalf("report leaked private catalog content %q", forbidden)
		}
	}

	replayed, err := ReplayToolCatalogReport(wire)
	if err != nil {
		t.Fatalf("ReplayToolCatalogReport: %v", err)
	}
	if replayed.ReportSHA256 != report.ReportSHA256 {
		t.Fatalf("replayed digest %s != %s", replayed.ReportSHA256, report.ReportSHA256)
	}

	// Planted negative control: tamper with derived status -> Replay MUST reject.
	tampered := strings.Replace(wireText, `"status":"pass"`, `"status":"degraded"`, 1)
	if _, err := ReplayToolCatalogReport([]byte(tampered)); err == nil {
		t.Fatal("expected ReplayToolCatalogReport to reject tampered status")
	}
}

func TestDeriveToolCatalogReportContextLimitAndSchemaIncompat(t *testing.T) {
	rawCatalog := buildFixtureCatalogJSON(t, 44, "large_mcp", true)
	parsed, err := ParseToolCatalog(rawCatalog)
	if err != nil {
		t.Fatalf("ParseToolCatalog: %v", err)
	}
	plan, err := NewToolCatalogPlan(ToolCatalogPlanSpec{
		Model:           "gemma4:e2b",
		Backend:         "ollama",
		DeclaredContext: 8192,
		OutputReserve:   512,
		TrialsPerArm:    2,
		Seed:            7,
		IncludeBaseline: true,
		Catalog:         parsed.Summary,
	})
	if err != nil {
		t.Fatalf("NewToolCatalogPlan: %v", err)
	}

	overflowErr := &ollama.ContextOverflow{NCtx: 8192, PromptTokens: 21466, FromRuntime: "ollama"}
	disp, pt, nctx := ClassifyToolCatalogError(overflowErr)
	if disp != ToolCatalogDispContextLimit || pt == nil || *pt != 21466 || nctx == nil || *nctx != 8192 {
		t.Fatalf("ClassifyToolCatalogError(overflow) = (%q, %v, %v)", disp, pt, nctx)
	}

	schemaDisp, _, _ := ClassifyToolCatalogError(errors.New("http 400: unsupported JSON schema keyword oneOf in grammar"))
	if schemaDisp != ToolCatalogDispSchemaIncompat {
		t.Fatalf("ClassifyToolCatalogError(schema) = %q, want schema_incompatible", schemaDisp)
	}

	trials := []ToolCatalogTrial{
		{Arm: ToolCatalogArmBaseline, TrialIndex: 1, Seed: 7, Disposition: ToolCatalogDispPassed, PromptTokens: new(1400)},
		{Arm: ToolCatalogArmBaseline, TrialIndex: 2, Seed: 8, Disposition: ToolCatalogDispPassed, PromptTokens: new(1410)},
		{Arm: ToolCatalogArmSelection, TrialIndex: 1, Seed: 7, Disposition: ToolCatalogDispContextLimit, PromptTokens: new(21466), RuntimeNCtx: new(8192)},
		{Arm: ToolCatalogArmSelection, TrialIndex: 2, Seed: 8, Disposition: ToolCatalogDispContextLimit, PromptTokens: new(21466), RuntimeNCtx: new(8192)},
		{Arm: ToolCatalogArmRestraint, TrialIndex: 1, Seed: 7, Disposition: ToolCatalogDispContextLimit, PromptTokens: new(21310), RuntimeNCtx: new(8192)},
		{Arm: ToolCatalogArmRestraint, TrialIndex: 2, Seed: 8, Disposition: ToolCatalogDispContextLimit, PromptTokens: new(21310), RuntimeNCtx: new(8192)},
	}
	report, err := DeriveToolCatalogReport(plan, trials)
	if err != nil {
		t.Fatalf("DeriveToolCatalogReport: %v", err)
	}
	if report.Status != ToolCatalogStatusContextLimit {
		t.Fatalf("status = %q, want context_limit", report.Status)
	}
	if report.ContextAdvice.FitsDeclaredContext == nil || *report.ContextAdvice.FitsDeclaredContext {
		t.Fatalf("expected fits_declared_context=false, got %+v", report.ContextAdvice)
	}
	if !strings.Contains(report.ContextAdvice.Advice, "at least 21978 tokens") || !strings.Contains(report.ContextAdvice.Advice, "fitr advise gemma4:e2b --ctx 24576") {
		t.Fatalf("unexpected advice: %q", report.ContextAdvice.Advice)
	}
	// Context limits must NOT appear as graded failures.
	for _, arm := range report.Arms {
		if arm.Arm == ToolCatalogArmSelection && (arm.GradedTrials != 0 || arm.Failed != 0 || arm.ContextLimits != 2) {
			t.Fatalf("context limit polluted quality counts: %+v", arm)
		}
	}
}

func TestDeriveToolCatalogReportDegradedWrongName(t *testing.T) {
	rawCatalog := buildFixtureCatalogJSON(t, 16, "ops", false)
	parsed, err := ParseToolCatalog(rawCatalog)
	if err != nil {
		t.Fatalf("ParseToolCatalog: %v", err)
	}
	plan, err := NewToolCatalogPlan(ToolCatalogPlanSpec{
		Model:           "qwen3:8b",
		Backend:         "ollama",
		DeclaredContext: 32768,
		OutputReserve:   512,
		TrialsPerArm:    2,
		Seed:            11,
		IncludeBaseline: true,
		Catalog:         parsed.Summary,
	})
	if err != nil {
		t.Fatalf("NewToolCatalogPlan: %v", err)
	}
	trials := []ToolCatalogTrial{
		{Arm: ToolCatalogArmBaseline, TrialIndex: 1, Seed: 11, Disposition: ToolCatalogDispPassed, PromptTokens: new(1300)},
		{Arm: ToolCatalogArmBaseline, TrialIndex: 2, Seed: 12, Disposition: ToolCatalogDispPassed, PromptTokens: new(1300)},
		{Arm: ToolCatalogArmSelection, TrialIndex: 1, Seed: 11, Disposition: ToolCatalogDispPassed, PromptTokens: new(6400)},
		{Arm: ToolCatalogArmSelection, TrialIndex: 2, Seed: 12, Disposition: ToolCatalogDispFailed, FailureMode: "wrong_name", PromptTokens: new(6400)},
		{Arm: ToolCatalogArmRestraint, TrialIndex: 1, Seed: 11, Disposition: ToolCatalogDispPassed, PromptTokens: new(6200)},
		{Arm: ToolCatalogArmRestraint, TrialIndex: 2, Seed: 12, Disposition: ToolCatalogDispPassed, PromptTokens: new(6200)},
	}
	report, err := DeriveToolCatalogReport(plan, trials)
	if err != nil {
		t.Fatalf("DeriveToolCatalogReport: %v", err)
	}
	if report.Status != ToolCatalogStatusDegraded {
		t.Fatalf("status = %q, want degraded", report.Status)
	}
	if report.BaselineVsCatalogDelta == nil || *report.BaselineVsCatalogDelta != -0.5 {
		t.Fatalf("baseline_vs_catalog_delta = %v, want -0.5", report.BaselineVsCatalogDelta)
	}
}
