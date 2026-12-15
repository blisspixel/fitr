package main

import (
	"encoding/json"
	"fmt"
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
		fmt.Fprintln(os.Stdout, "  runtime buffer receipt (read-only load log):")
		if receipt.RuntimeBuild != "" {
			fmt.Fprintf(os.Stdout, "    build            %s\n", terminalText(receipt.RuntimeBuild))
		}
		if receipt.Context > 0 {
			fmt.Fprintf(os.Stdout, "    context          %d\n", receipt.Context)
		}
		for _, b := range receipt.Buffers {
			fmt.Fprintf(os.Stdout, "    %-16s %s  %d bytes\n", b.Kind, terminalText(b.Device), b.Bytes)
		}
		if receipt.FailedAllocation != nil {
			fmt.Fprintf(os.Stdout, "    failed_alloc     %s %s (%d bytes)\n",
				terminalText(receipt.FailedAllocation.Device), receipt.FailedAllocation.Kind, receipt.FailedAllocation.Bytes)
			fmt.Fprintf(os.Stdout, "    lever_hint       %s\n", terminalText(receipt.FailedAllocation.LeverHint))
		}
		if receipt.UnparsedLines > 0 {
			fmt.Fprintf(os.Stdout, "    unparsed_lines   %d\n", receipt.UnparsedLines)
		}
	}
	return exitOK
}
