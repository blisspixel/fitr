package main

import (
	"context"
	"encoding/json"
	"os"

	"github.com/blisspixel/fitr/internal/llamaserver"
	"github.com/blisspixel/fitr/internal/render"
)

func adviseRuntimeMemory(ctx context.Context, command adviseCommand) int {
	report, err := llamaserver.New().ObserveRuntimeMemory(ctx, command.raw, command.ctxSize)
	if err != nil {
		errPrint("could not read llama-server router memory", err.Error(), "check LLAMA_SERVER_URL and GET /models")
		return exitError
	}
	switch render.Resolve(command.mode) {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			errPrint(err.Error(), "", "")
			return exitError
		}
	case "none":
	default:
		render.WriteRuntimeMemory(os.Stdout, report)
	}
	if report.State != "observed" {
		return exitUnresolved
	}
	return exitOK
}
