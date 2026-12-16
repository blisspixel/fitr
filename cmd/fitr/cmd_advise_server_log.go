package main

import (
	"encoding/json"
	"os"

	"github.com/blisspixel/fitr/internal/advise"
	"github.com/blisspixel/fitr/internal/render"
)

func adviseServerLog(path, mode string) int {
	receipt, err := advise.ReadLlamaLoadLogFile(path)
	if err != nil {
		errPrint("could not read server log", err.Error(), "pass a bounded regular llama.cpp load log file")
		return exitError
	}
	switch render.Resolve(mode) {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(receipt); err != nil {
			errPrint(err.Error(), "", "")
			return exitError
		}
	case "none":
	default:
		advise.WriteRuntimeBuffers(os.Stdout, &receipt, nil, render.Width())
	}
	return exitOK
}
