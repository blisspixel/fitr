package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/render"
)

// Ollama's public catalog reported 1.4 GB, Q4_K_M on 2026-12-04.
// This is a mutable registry tag and a setup smoke candidate.
const autoStarter = "qwen3:1.7b"

type autoSetupView struct {
	Schema        string   `json:"schema"`
	State         string   `json:"state"`
	GPU           string   `json:"gpu,omitempty"`
	RAMGiB        float64  `json:"ram_gib,omitempty"`
	OllamaVersion string   `json:"ollama_version,omitempty"`
	OllamaOnPath  bool     `json:"ollama_on_path"`
	Models        []string `json:"models"`
	RemoteModels  int      `json:"remote_models,omitempty"`
	Starter       string   `json:"starter,omitempty"`
	DownloadLabel string   `json:"download_label,omitempty"`
	Next          string   `json:"next"`
}

func cmdAutoSetup(ctx context.Context, args []string) int {
	fs := commandFlags("auto")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	yes := fs.Bool("yes", false, "approve only the starter pull on default local Ollama")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 0 || !render.ValidMode(*mode) {
		errPrint("invalid auto setup arguments", "", "fitr auto --help")
		return exitUsage
	}

	client := ollama.New()
	// Setup treats a configured route as a handoff to inventory. The one
	// write-capable action uses the default numeric loopback with no redirects.
	client.HTTP = &http.Client{
		Timeout:       60 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	_, pathErr := exec.LookPath("ollama")
	fp := device.Detect(ctx, nil)
	selected := strings.TrimSpace(os.Getenv("FITR_BACKEND"))
	manualRoute := client.BaseURL != ollama.DefaultURL || (selected != "" && selected != "auto" && selected != "ollama")
	view := inspectAutoSetup(ctx, client, fp, pathErr == nil, manualRoute)
	interactive := *mode != "json" && *mode != "none" && stdinTerminal()
	return completeAutoSetup(ctx, client, view, *mode, *yes, interactive, os.Stdin)
}

func inspectAutoSetup(ctx context.Context, client *ollama.Client, fp device.Fingerprint, onPath, manualRoute bool) autoSetupView {
	view := autoSetupView{
		Schema: "fitr.auto.setup.v1", GPU: fp.GPU, RAMGiB: fp.RAMGb,
		OllamaOnPath: onPath, Models: []string{},
	}
	if manualRoute {
		view.State, view.Next = "configured_runtime", "fitr"
		return view
	}
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tags, err := client.Tags(probe)
	if err != nil {
		view.OllamaVersion = client.Version(probe)
		switch {
		case view.OllamaVersion != "":
			view.State, view.Next = "inventory_unavailable", "fitr --backend ollama"
		case onPath:
			view.State, view.Next = "runtime_unreachable", "Open Ollama or start its service, then run fitr auto again."
		default:
			view.State, view.Next = "runtime_unreachable", "Install or open Ollama using https://docs.ollama.com/quickstart, then run fitr auto again. Already using another runtime? Run fitr."
		}
		return view
	}
	view.OllamaVersion = client.Version(probe)
	for _, tag := range tags {
		if tag.IsRemote() {
			view.RemoteModels++
		} else {
			view.Models = append(view.Models, tag.Name)
		}
	}
	slices.Sort(view.Models)
	switch {
	case len(view.Models) != 0:
		view.State, view.Next = "models_available", "fitr tailor"
	case view.RAMGiB >= 8:
		view.State, view.Next = "starter_available", "fitr auto --yes"
		view.Starter, view.DownloadLabel = autoStarter, "about 1.4 GB (published tag size)"
	default:
		view.State, view.Next = "starter_memory_unresolved", "Run fitr suggest to review options. The setup starter requires at least 8 GiB of detected system RAM."
	}
	return view
}

func completeAutoSetup(ctx context.Context, client *ollama.Client, view autoSetupView, mode string, yes, interactive bool, input io.Reader) int {
	if ctx.Err() != nil {
		return exitInterrupt
	}
	pull := yes && view.State == "starter_available"
	if !yes && interactive && view.State == "starter_available" {
		writeAutoSetup(view, mode)
		fmt.Fprintf(os.Stderr, "Download %s via local Ollama (%s)? [y/N] ", view.Starter, view.DownloadLabel)
		pull = approveAutoStarter(ctx, input)
		if ctx.Err() != nil {
			return exitInterrupt
		}
		if !pull {
			return exitOK
		}
	}
	if pull {
		if ctx.Err() != nil {
			return exitInterrupt
		}
		if code := pullAutoStarter(ctx, client, &view); code != exitOK {
			writeAutoSetup(view, mode)
			return code
		}
	}
	writeAutoSetup(view, mode)
	return exitOK
}

func approveAutoStarter(ctx context.Context, input io.Reader) bool {
	// A terminal read can stay blocked after an interrupt. The command can
	// return independently and process exit closes stdin.
	approved := make(chan bool, 1)
	go func() {
		answer, err := bufio.NewReaderSize(input, 64).ReadSlice('\n')
		normalized := strings.ToLower(strings.TrimSpace(string(answer)))
		approved <- err == nil && (normalized == "y" || normalized == "yes")
	}()
	select {
	case <-ctx.Done():
		return false
	case yes := <-approved:
		return yes
	}
}

func pullAutoStarter(ctx context.Context, client *ollama.Client, view *autoSetupView) int {
	_, code := pullOllamaModel(ctx, client, client, autoStarter, nil)
	if code == exitOK && !autoStarterListed(ctx, client) {
		errPrint("starter pull could not be verified in Ollama's inventory", "", "fitr auto")
		code = exitError
	}
	if code != exitOK {
		view.State, view.Next = "starter_pull_unverified", "Run fitr auto to recheck the installation."
		if ctx.Err() != nil {
			return exitInterrupt
		}
		return code
	}
	view.State, view.Next = "starter_pulled", "fitr advise "+autoStarter+" --ctx 4096"
	view.Models = []string{autoStarter}
	return exitOK
}

func autoStarterListed(ctx context.Context, client *ollama.Client) bool {
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tags, err := client.Tags(probe)
	return err == nil && slices.ContainsFunc(tags, func(tag ollama.ModelInfo) bool {
		return tag.Name == autoStarter && !tag.IsRemote()
	})
}

func writeAutoSetup(view autoSetupView, mode string) {
	switch mode {
	case "none":
		return
	case "json":
		_ = json.NewEncoder(os.Stdout).Encode(view)
		return
	}
	fmt.Fprintln(os.Stdout, "Local model setup")
	if view.RAMGiB > 0 {
		fmt.Fprintf(os.Stdout, "  System RAM: %.1f GiB\n", view.RAMGiB)
	}
	if view.GPU != "" {
		fmt.Fprintln(os.Stdout, "  Accelerator:", terminalText(view.GPU))
	}
	if view.OllamaVersion != "" {
		fmt.Fprintln(os.Stdout, "  Ollama server version:", terminalText(view.OllamaVersion))
	}
	switch view.State {
	case "configured_runtime":
		fmt.Fprintln(os.Stdout, "  Using a configured runtime. Check it with inventory.")
	case "models_available":
		fmt.Fprintln(os.Stdout, "  Reuse an installed model:", terminalText(strings.Join(view.Models, ", ")))
	case "starter_available":
		fmt.Fprintf(os.Stdout, "  Starter: %s (%s). Local fit is unmeasured.\n", view.Starter, view.DownloadLabel)
	case "starter_pulled":
		fmt.Fprintf(os.Stdout, "  Starter: %s downloaded. Local fit is unmeasured.\n", view.Starter)
	case "inventory_unavailable":
		fmt.Fprintln(os.Stdout, "  The server answered, but its model list could not be read.")
	}
	if view.RemoteModels > 0 {
		fmt.Fprintf(os.Stdout, "  Excluded from local setup: %d remote entries.\n", view.RemoteModels)
	}
	fmt.Fprintln(os.Stdout, "  Next:", view.Next)
}
