package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/blisspixel/fitr/internal/listen"
	"github.com/blisspixel/fitr/internal/llm"
	"github.com/blisspixel/fitr/internal/render"
)

func runTuneOwnership(ctx context.Context, rawEndpoint, mode string) int {
	endpoint := strings.TrimSpace(rawEndpoint)
	if endpoint == "" {
		found, err := llm.Discover(ctx)
		if err != nil {
			errPrint("invalid runtime discovery configuration", err.Error(),
				"fix FITR_DISCOVER_URLS or pass --endpoint http://127.0.0.1:<port>")
			return exitUsage
		}
		if len(found) > 0 && found[0].URL != "" {
			endpoint = found[0].URL
		} else {
			endpoint = "http://127.0.0.1:11434"
		}
	}
	report := listen.InspectOwnership(endpoint)
	return writeTuneOwnership(mode, report)
}

func writeTuneOwnership(mode string, report listen.OwnershipReport) int {
	switch render.Resolve(mode) {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			errPrint(err.Error(), "", "")
			return exitError
		}
	case "none":
	default:
		fmt.Fprintln(os.Stdout, "  serving process ownership (read-only, no mutation):")
		fmt.Fprintf(os.Stdout, "    endpoint         %s\n", terminalText(report.Endpoint))
		fmt.Fprintf(os.Stdout, "    listener_status  %s\n", report.ListenerStatus)
		if report.PID > 0 {
			fmt.Fprintf(os.Stdout, "    pid              %d\n", report.PID)
		}
		fmt.Fprintf(os.Stdout, "    bind_scope       %s\n", report.BindScope)
		fmt.Fprintf(os.Stdout, "    loopback_only    %s\n", formatOptionalBool(report.LoopbackOnly))
		fmt.Fprintf(os.Stdout, "    process_kind     %s\n", report.ProcessKind)
		fmt.Fprintf(os.Stdout, "    supervisor       %s\n", report.Supervisor)
		fmt.Fprintf(os.Stdout, "    mutates          %v\n", report.Mutates)
		for _, note := range report.Notes {
			fmt.Fprintf(os.Stdout, "    note             %s\n", terminalText(note))
		}
	}
	return exitOK
}

func formatOptionalBool(v *bool) string {
	if v == nil {
		return "unobserved"
	}
	if *v {
		return "true"
	}
	return "false"
}
