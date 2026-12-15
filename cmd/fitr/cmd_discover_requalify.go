package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/blisspixel/fitr/internal/atomicfile"
	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/decision"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/render"
)

const discoverRequalifyHelp = `usage: fitr discover requalify <input.json> [--out report.json] [--display MODE] [--json]
       fitr discover requalify --prior <baseline.json> --current <candidate.json> [--claims claims.json] [--claim id:dep1,dep2] [--out report.json] [--display MODE] [--json]

Compares installation identity from one operator requalification document
(fitr.requalification-input.v1) or directly from two sealed fitr run records.
Reads only the supplied files, makes no network calls, and mutates no runtime.
Exits 0 when every claim remains valid, or 4 when any claim is stale or unresolved.`

type claimFlagList []string

func (c *claimFlagList) String() string { return strings.Join(*c, ";") }

func (c *claimFlagList) Set(value string) error {
	*c = append(*c, value)
	return nil
}

// cmdDiscoverRequalify handles `fitr discover requalify` for either one
// operator requalification document or a pair of sealed run records.
func cmdDiscoverRequalify(ctx context.Context, args []string) int {
	if ctx.Err() != nil {
		return exitInterrupt
	}
	fs := commandFlags("discover requalify")
	fs.Usage = func() { writeAskedHelp(os.Stdout, discoverRequalifyHelp) }
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	jsonFlag := fs.Bool("json", false, "output JSON (equivalent to --display json)")
	priorPath := fs.String("prior", "", "baseline sealed run record JSON")
	currentPath := fs.String("current", "", "candidate or updated sealed run record JSON")
	claimsPath := fs.String("claims", "", "optional operator claims JSON (fitr.requalification-claims.v1)")
	outPath := fs.String("out", "", "optional path to write fitr.requalification.v1 JSON (mode 0600)")
	var claimFlags claimFlagList
	fs.Var(&claimFlags, "claim", "repeatable claim dependency in the form id:dep1,dep2")

	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if ctx.Err() != nil {
		return exitInterrupt
	}
	resolvedMode, ok := resolveRequalifyDisplay(*mode, *jsonFlag)
	if !ok {
		errPrint("invalid display mode or conflicting --json flag", *mode, "fitr discover requalify --help")
		return exitUsage
	}

	positional := fs.Args()
	hasRecordFlags := strings.TrimSpace(*priorPath) != "" || strings.TrimSpace(*currentPath) != ""
	var report decision.RequalificationReport
	var code int
	if hasRecordFlags {
		if len(positional) != 0 || strings.TrimSpace(*priorPath) == "" || strings.TrimSpace(*currentPath) == "" {
			errPrint("record-pair requalification requires both --prior and --current with no positional input file", "", "fitr discover requalify --help")
			return exitUsage
		}
		report, code = requalifyFromRecords(*priorPath, *currentPath, *claimsPath, claimFlags)
	} else {
		if len(positional) != 1 || strings.TrimSpace(*claimsPath) != "" || len(claimFlags) > 0 {
			errPrint("invalid requalification arguments", "", "fitr discover requalify --help")
			return exitUsage
		}
		report, code = requalifyFromInputFile(positional[0])
	}
	if code != exitOK {
		return code
	}
	if out := strings.TrimSpace(*outPath); out != "" {
		if err := writeRequalificationFile(out, report); err != nil {
			errPrint("could not write requalification report", err.Error(), "")
			return exitError
		}
	}
	if code := writeRequalification(report, resolvedMode); code != exitOK {
		return code
	}
	return requalificationExit(report)
}

func resolveRequalifyDisplay(mode string, jsonFlag bool) (string, bool) {
	if !render.ValidMode(mode) {
		return "", false
	}
	if jsonFlag {
		if mode != "auto" && mode != "json" {
			return "", false
		}
		return "json", true
	}
	return mode, true
}

func requalifyFromInputFile(path string) (decision.RequalificationReport, int) {
	data, err := boundedio.ReadFile(path, 1<<20)
	if err != nil {
		errPrint("could not read the requalification input", err.Error(), "fitr discover requalify --help")
		return decision.RequalificationReport{}, exitError
	}
	report, err := decision.LoadRequalification(data)
	if err != nil {
		errPrint("could not read the requalification input", err.Error(), "fitr discover requalify --help")
		return decision.RequalificationReport{}, exitError
	}
	return report, exitOK
}

func requalifyFromRecords(priorPath, currentPath, claimsPath string, claimFlags []string) (decision.RequalificationReport, int) {
	priorRec, err := loadSealedRecordForRequalify(priorPath)
	if err != nil {
		errPrint("could not read --prior sealed record", err.Error(), "pass a sealed fitr run record JSON")
		return decision.RequalificationReport{}, exitError
	}
	currentRec, err := loadSealedRecordForRequalify(currentPath)
	if err != nil {
		errPrint("could not read --current sealed record", err.Error(), "pass a sealed fitr run record JSON")
		return decision.RequalificationReport{}, exitError
	}
	claims, err := resolveRecordRequalifyClaims(claimsPath, claimFlags)
	if err != nil {
		errPrint("invalid requalification claims", err.Error(), "fitr discover requalify --help")
		return decision.RequalificationReport{}, exitError
	}
	return decision.RequalifyRecords(priorRec, currentRec, claims), exitOK
}

func loadSealedRecordForRequalify(path string) (*record.Record, error) {
	rec, err := record.NewStore(filepath.Dir(path)).Read(path)
	if err != nil {
		return nil, err
	}
	if rec == nil || rec.Manifest == nil {
		return nil, errors.New("record is missing a sealed run manifest")
	}
	return rec, nil
}

func resolveRecordRequalifyClaims(claimsPath string, claimFlags []string) ([]decision.RequalificationClaimInput, error) {
	var claims []decision.RequalificationClaimInput
	seen := make(map[string]bool)
	if trimmed := strings.TrimSpace(claimsPath); trimmed != "" {
		raw, err := boundedio.ReadFile(trimmed, 256<<10)
		if err != nil {
			return nil, err
		}
		loaded, err := decision.LoadRequalificationClaims(raw)
		if err != nil {
			return nil, err
		}
		for _, c := range loaded {
			seen[c.ID] = true
			claims = append(claims, c)
		}
	}
	for _, flagVal := range claimFlags {
		parsed, err := decision.ParseRequalificationClaimFlag(flagVal)
		if err != nil {
			return nil, err
		}
		if seen[parsed.ID] {
			return nil, fmt.Errorf("requalification claim %s is repeated", parsed.ID)
		}
		seen[parsed.ID] = true
		claims = append(claims, parsed)
	}
	if len(claims) == 0 {
		return defaultRecordRequalifyClaims(), nil
	}
	return claims, nil
}

func defaultRecordRequalifyClaims() []decision.RequalificationClaimInput {
	return []decision.RequalificationClaimInput{
		{ID: "artifact", DependsOn: []string{"artifact_digest", "quant"}},
		{ID: "runtime", DependsOn: []string{"runtime", "compute_backend", "driver", "os", "hardware"}},
		{ID: "context", DependsOn: []string{"effective_context", "residency"}},
		{ID: "harness", DependsOn: []string{"harness"}},
	}
}

func writeRequalificationFile(path string, report decision.RequalificationReport) error {
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(path, append(raw, '\n'), 0o600)
}

func writeRequalification(report decision.RequalificationReport, mode string) int {
	switch render.Resolve(mode) {
	case "none":
		return exitOK
	case "json":
		return writeRoleJSON(report)
	default:
		for _, line := range render.WrapLines(report.Lines(), render.Width()) {
			fmt.Fprintln(os.Stdout, line)
		}
		return exitOK
	}
}

func requalificationExit(report decision.RequalificationReport) int {
	for _, claim := range report.Claims {
		if claim.State != decision.RequalifyValid {
			return exitUnresolved
		}
	}
	return exitOK
}
