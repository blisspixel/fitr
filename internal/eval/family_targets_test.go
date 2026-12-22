package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileStatedFamilyCountsMatchShippedCheckSpecs(t *testing.T) {
	counts := NeedFamilyCounts()
	wantCounts := map[string]int{
		"structured_output":     6,
		"reasoning":             6,
		"instruction_precision": 6,
		"tool_calling":          6,
		"tool_restraint":        6,
	}
	for need, want := range wantCounts {
		if got := counts[need]; got != want {
			t.Errorf("shipped family count for %s = %d, want %d", need, got, want)
		}
	}

	root := filepath.Join("..", "..")
	for _, rel := range []string{
		filepath.Join("spec", "profiles", "default.json"),
		filepath.Join("spec", "profiles", "lappy.json"),
		filepath.Join("internal", "device", "profiles", "default.json"),
		filepath.Join("internal", "device", "profiles", "lappy.json"),
	} {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		var doc struct {
			Gates map[string]struct {
				Why string `json:"why"`
			} `json:"gates"`
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		restraintWhy := strings.ToLower(doc.Gates["tool_restraint"].Why)
		if counts["tool_restraint"] == 6 {
			if strings.Contains(restraintWhy, "one irrelevance family") || strings.Contains(restraintWhy, "three clustered irrelevance") {
				t.Errorf("%s tool_restraint why still states old family count: %q", rel, restraintWhy)
			}
			if !strings.Contains(restraintWhy, "six independent restraint families") {
				t.Errorf("%s tool_restraint why = %q, want six independent restraint families disclosure", rel, restraintWhy)
			}
		}
		callingWhy := strings.ToLower(doc.Gates["tool_calling"].Why)
		if counts["tool_calling"] == 6 && !strings.Contains(callingWhy, "six independent tool-calling families") {
			t.Errorf("%s tool_calling why = %q, expected six independent tool-calling families", rel, callingWhy)
		}
	}
}

func TestNeedFamilyCeilingNoticeCoversRestraintAndPairedLimits(t *testing.T) {
	restraint := NeedFamilyCeilingNotice("tool_restraint", 1)
	if !strings.Contains(restraint, "1 declared family") || !strings.Contains(restraint, "unresolved/inconclusive") {
		t.Fatalf("tool_restraint ceiling notice = %q", restraint)
	}
	structured := NeedFamilyCeilingNotice("structured_output", 5)
	if !strings.Contains(structured, "5 declared families") || !strings.Contains(structured, ">=6") {
		t.Fatalf("structured_output ceiling notice = %q", structured)
	}
	if got := NeedFamilyCeilingNotice("custom_need", 6); got != "" {
		t.Fatalf("6 families should not trigger ceiling notice, got %q", got)
	}
}
