package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/blisspixel/fitr/internal/render"
	"github.com/blisspixel/fitr/internal/workload"
)

func cmdWorkloadCoverage(args []string) int {
	fs := commandFlags("experiment coverage")
	declared := fs.String("workflows", "", "comma-separated task groups")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if !render.ValidMode(*mode) || fs.NArg() < 1 || fs.NArg() > 2 || *declared == "" {
		errPrint("declare workflow groups and supply their signed bundles", "", "fitr experiment coverage --workflows policy-repair,pi-workspace first.json [second.json]")
		return exitUsage
	}
	groups := strings.Split(*declared, ",")
	for i, g := range groups {
		groups[i] = strings.TrimSpace(g)
	}
	bundles := make([]workload.Bundle, 0, fs.NArg())
	for _, path := range fs.Args() {
		b, err := workload.LoadBundle(path)
		if err != nil {
			errPrint("invalid workload bundle", "", "use the original signed workload file")
			return exitError
		}
		bundles = append(bundles, b)
	}
	report, err := workload.Coverage(groups, bundles)
	if err != nil {
		errPrint("incompatible workload evidence", err.Error(), "use one bundle per declared task on one configuration")
		return exitError
	}
	switch render.Resolve(*mode) {
	case "json":
		if writeExperimentJSON(report) != exitOK {
			return exitError
		}
	case "none":
	default:
		writeWorkloadCoverage(report)
	}
	if len(report.Fallback) > 0 {
		return exitUnresolved
	}
	return exitOK
}

func writeWorkloadCoverage(report workload.CoverageReport) {
	fmt.Fprintf(os.Stdout, "WORKLOAD COVERAGE   requested context %d\n", report.RequestedContext)
	for _, row := range report.Groups {
		fmt.Fprintf(os.Stdout, "  %-16s %s\n", row.Workflow, row.State)
		writeWorkloadField(os.Stdout, "reason", row.Reason)
		if row.Counts != nil {
			writeWorkloadField(os.Stdout, "outcomes", workloadCountsText(*row.Counts))
		}
		writeWorkloadFindings(row.RejectionReasons)
		if row.NextAction != "" {
			writeWorkloadField(os.Stdout, "next", row.NextAction)
		}
	}
	if len(report.Fallback) > 0 {
		fmt.Fprintf(os.Stdout, "  fallback required   %s\n", strings.Join(report.Fallback, ", "))
	}
}

func workloadCountsText(c workload.OutcomeCounts) string {
	return fmt.Sprintf("%d planned, %d accepted, %d rejected, %d timed out, %d infrastructure",
		c.Planned, c.Accepted, c.Rejected, c.TimedOut, c.InfrastructureFault)
}

func writeWorkloadFindings(reasons workload.RejectionReasons) {
	if len(reasons.FailedChecks) > 0 {
		writeWorkloadField(os.Stdout, "failed checks", terminalText(strings.Join(reasons.FailedChecks, ", ")))
	}
	if len(reasons.WorkerStops) > 0 {
		writeWorkloadField(os.Stdout, "worker stop", terminalText(strings.Join(reasons.WorkerStops, ", ")))
	}
}
