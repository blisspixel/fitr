package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/render"
)

const maxStabilityBundleBytes = 8 << 20

const stabilityUsage = `usage:
  fitr experiment stability <stability-bundle.json> [--display auto|rich|plain|json|none]
  fitr experiment stability <run1.json> <run2.json>... [--display auto|rich|plain|json|none]

Offline item-level stability view across repeated runs on the same predeclared
tool checks. Makes zero network or model calls, reports observed results only,
and leaves decisions and rankings untouched.
`

func cmdExperimentStability(args []string) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		writeAskedHelp(os.Stdout, stabilityUsage)
		return exitOK
	}
	fs := commandFlags("experiment stability")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() == 0 || !render.ValidMode(*mode) {
		errPrint("expected a stability bundle or two or more saved run files", "",
			"fitr experiment stability <bundle.json> [--display auto|rich|plain|json|none]")
		return exitUsage
	}
	report, code := evaluateStabilityInputs(fs.Args())
	if code != exitOK {
		return code
	}
	return emitStabilityReport(report, *mode)
}

func evaluateStabilityInputs(paths []string) (experiment.ToolStabilityReport, int) {
	if len(paths) == 1 {
		raw, err := boundedio.ReadFile(paths[0], maxStabilityBundleBytes)
		if err != nil {
			errPrint("could not read stability bundle", err.Error(), "pass a readable regular JSON file")
			return experiment.ToolStabilityReport{}, exitError
		}
		bundle, err := experiment.LoadToolStabilityBundle(raw)
		if err != nil {
			errPrint("invalid stability bundle", err.Error(), "use schema "+experiment.ToolStabilityBundleSchema)
			return experiment.ToolStabilityReport{}, exitError
		}
		report, err := experiment.EvaluateToolStability(bundle)
		if err != nil {
			errPrint("stability evaluation stopped", err.Error(), "resolve incompatible provenance or duplicate receipts before retrying")
			return experiment.ToolStabilityReport{}, exitError
		}
		return report, exitOK
	}
	records, code := loadExperimentResults(paths, "saved run")
	if code != exitOK {
		return experiment.ToolStabilityReport{}, code
	}
	report, err := experiment.EvaluateRecordStability(records)
	if err != nil {
		errPrint("saved-run stability stopped", err.Error(), "pass distinct comparable sealed runs")
		return experiment.ToolStabilityReport{}, exitError
	}
	return report, exitOK
}

func emitStabilityReport(report experiment.ToolStabilityReport, mode string) int {
	switch mode {
	case "none":
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			errPrint("could not encode stability report", err.Error(), "")
			return exitError
		}
	default:
		fmt.Print(renderStabilityText(report))
	}
	if report.Status != "observed" {
		return exitUnresolved
	}
	return exitOK
}

func renderStabilityText(report experiment.ToolStabilityReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "tool check stability (%s)\n", terminalText(report.Status))
	fmt.Fprintf(&b, "  runs           %d\n", report.RunCount)
	if report.InstanceCount > 0 {
		fmt.Fprintf(&b, "  instances      %d (all-run pass: %d, always_failed: %d, mixed: %d, unresolved: %d)\n",
			report.InstanceCount, report.AllRunPassCount, report.AlwaysFailed, report.Mixed, report.Unresolved)
	}
	for _, run := range report.Runs {
		line := fmt.Sprintf("  run %-18s pass=%d fail=%d unresolved=%d total=%d",
			terminalText(run.RunID), run.Passed, run.Failed, run.Unresolved, run.Total)
		if run.Contaminated {
			line += " [contaminated]"
		}
		b.WriteString(line + "\n")
	}
	writeStabilityFamilies(&b, report.Families)
	writeStabilityMixed(&b, report.Instances)
	writeStabilityUnresolved(&b, report.UnresolvedReasons)
	b.WriteString("  scope          observed results only; no inference about future reliability; decisions and rankings untouched\n")
	return b.String()
}

func writeStabilityFamilies(b *strings.Builder, families []experiment.ToolFamilyStability) {
	if len(families) == 0 {
		return
	}
	b.WriteString("  families:\n")
	for _, fam := range families {
		fmt.Fprintf(b, "    %s/%s  total=%d always_passed=%d always_failed=%d mixed=%d unresolved=%d\n",
			terminalText(fam.Need), terminalText(fam.Family), fam.Total,
			fam.AlwaysPassed, fam.AlwaysFailed, fam.Mixed, fam.Unresolved)
	}
}

func writeStabilityMixed(b *strings.Builder, instances []experiment.ToolInstanceStability) {
	var mixed []experiment.ToolInstanceStability
	for _, inst := range instances {
		if inst.Group == experiment.StabilityMixed {
			mixed = append(mixed, inst)
		}
	}
	if len(mixed) == 0 {
		return
	}
	b.WriteString("  mixed instances:\n")
	for _, inst := range mixed {
		fmt.Fprintf(b, "    %s (%s)  passed=[%s] failed=[%s] changed=[%s]\n",
			terminalText(inst.InstanceID), terminalText(inst.Family),
			terminalText(strings.Join(inst.PassedRunIDs, ",")),
			terminalText(strings.Join(inst.FailedRunIDs, ",")),
			terminalText(strings.Join(inst.ChangedRunIDs, ",")))
	}
}

func writeStabilityUnresolved(b *strings.Builder, reasons []string) {
	if len(reasons) == 0 {
		return
	}
	sorted := append([]string(nil), reasons...)
	sort.Strings(sorted)
	b.WriteString("  unresolved reasons:\n")
	for _, reason := range sorted {
		fmt.Fprintf(b, "    - %s\n", terminalText(reason))
	}
}
