package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/render"
)

// ---------------------------------------------------------------- device
func cmdDevice(ctx context.Context, args []string) int {
	mode, endpoint, code, ok := parseDeviceCommand(args)
	if !ok {
		return code
	}
	if endpoint != nil {
		return inspectListener(ctx, *endpoint, mode)
	}
	fp := device.Detect(ctx, probeBackend(ctx))
	prof, err := device.SelectProfile("", fp)
	if err != nil {
		errPrint("could not select device profile", err.Error(),
			"repair or remove invalid files in "+device.UserProfilesDir())
		return exitError
	}
	return writeDeviceReport(ctx, mode, fp, prof)
}

func parseDeviceCommand(args []string) (string, *string, int, bool) {
	fs := commandFlags("device")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	var endpoint *string
	fs.Func("endpoint", "read local Linux llama-server memory counters without inference", func(value string) error {
		endpoint = &value
		return nil
	})
	if code, ok := parseCommandFlags(fs, args); !ok {
		return "", nil, code, false
	}
	if !render.ValidMode(*mode) {
		errPrint("invalid display mode", *mode, "use auto, rich, plain, json, or none")
		return "", nil, exitUsage, false
	}
	if fs.NArg() != 0 {
		errPrint("unexpected argument", fs.Arg(0), "fitr device [--endpoint URL] [--display MODE]")
		return "", nil, exitUsage, false
	}
	return *mode, endpoint, exitOK, true
}

func writeDeviceReport(ctx context.Context, mode string, fp device.Fingerprint, prof device.Profile) int {
	switch render.Resolve(mode) {
	case "json":
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		payload := map[string]any{
			"fingerprint": fp, "key": fp.Key(), "profile": prof.Name,
		}
		if pool := detectAPUPoolAccount(fp); pool != nil {
			payload["unified_pool_account"] = pool
			if a := apuAvailability(ctx, pool); a != nil {
				payload["unified_pool_availability"] = a
			}
		}
		if err := encoder.Encode(payload); err != nil {
			errPrint("could not render device: "+err.Error(), "", "")
			return exitError
		}
		return exitOK
	case "none":
		return exitOK
	}
	writeDeviceIdentity(ctx, fp)
	writeDeviceConfiguration(fp)
	writeDeviceProfile(fp, prof)
	return exitOK
}

func writeDeviceIdentity(ctx context.Context, fp device.Fingerprint) {
	fmt.Printf("  host               %s\n", terminalText(fp.Host))
	fmt.Printf("  os                 %s\n", terminalText(fp.OS))
	fmt.Printf("  cpu                %s\n", terminalText(device.FormatCPU(fp.CPU)))
	fmt.Printf("  ram_gb             %.1f\n", fp.RAMGb)
	fmt.Printf("  vram_gb            %s\n", terminalText(device.FormatVRAM(fp.VRAMGb, fp.VRAMSource)))
	fmt.Printf("  gpu                %s\n", terminalText(fp.GPU))
	fmt.Printf("  gpu_backend        %s\n", terminalText(emptyDash(fp.GPUBackend)))
	fmt.Printf("  gpu_driver         %s\n", terminalText(formatGPUDriver(fp.GPUDriver, fp.GPUDriverDate)))
	fmt.Printf("  runtime            %s\n", terminalText(fp.Runtime))
	fmt.Printf("  inference_device   %s\n", terminalText(fp.InferenceDevice))
	// Not part of the sealed fingerprint, but an acceptance row needs it: a
	// matrix whose finest grain is the operating system cannot see a defect
	// that only appears on one interpreter version.
	if tooling := device.ProbeTooling(ctx); tooling != "" {
		fmt.Printf("  probe_tooling      %s\n", terminalText(tooling))
	}
	for _, conflict := range fp.IdentityConflicts() {
		fmt.Printf("  ! identity         %s\n", terminalText(conflict))
	}
	pool := detectAPUPoolAccount(fp)
	a := apuAvailability(ctx, pool)
	writeDeviceUnifiedPool(pool)
	if a != nil {
		fmt.Printf("  transient_bytes    %d (%s)\n", a.AvailableBytes, a.BindingSide)
		fmt.Printf("  gtt_headroom       %d bytes at %s\n", a.GTTHeadroomBytes, a.GTTObservedAt.Format(time.RFC3339Nano))
		fmt.Printf("  mem_available      %d bytes at %s\n", a.MemAvailableBytes, a.MemAvailableAt.Format(time.RFC3339Nano))
	}
}

func writeDeviceUnifiedPool(pool *device.UnifiedPoolAccount) {
	if pool == nil {
		return
	}
	fmt.Printf("  gtt_limit_source   %s\n", terminalText(pool.GTTLimitSource))
	for _, field := range []struct {
		name  string
		value *uint64
	}{
		{"installed_bytes", pool.InstalledBytes}, {"mem_total_bytes", pool.MemTotalBytes},
		{"gtt_total_bytes", pool.GTTTotalBytes}, {"gtt_used_bytes", pool.GTTUsedBytes},
		{"uma_carveout_bytes", pool.UMACarveoutBytes}, {"crashkernel_reserved_bytes", pool.CrashkernelReservedBytes},
		{"ttm_pages_limit", pool.TTMPagesLimit}, {"amdgpu_gttsize_mib", pool.AMDGPUGTTSizeMiB}, {"swap_total_bytes", pool.SwapTotalBytes},
	} {
		if field.value != nil {
			fmt.Printf("  %-18s %d\n", field.name, *field.value)
		} else {
			fmt.Printf("  %-18s %s\n", field.name, terminalText(pool.FieldStates[field.name]))
		}
	}
	if pool.GTTExceedsRAMReason != "" {
		fmt.Printf("  ! unified_pool     %s\n", terminalText(pool.GTTExceedsRAMReason))
	}
}

func formatGPUDriver(version, date string) string {
	version, date = strings.TrimSpace(version), strings.TrimSpace(date)
	if version == "" {
		return "unknown"
	}
	if date == "" {
		return version
	}
	return fmt.Sprintf("%s (%s)", version, date)
}

func writeDeviceConfiguration(fp device.Fingerprint) {
	fmt.Println("  config")
	// ConfigSource is how this map was read. server-log, owned-launch, and
	// listener-environ are different readings, and an absent key does not
	// inherit one. The startup log is not a fallback, and this process's
	// environment is not the listening process. An empty source was not read.
	if fp.ConfigSource != "" {
		fmt.Printf("    %-26s %s\n", "source", terminalText(fp.ConfigSource))
	}
	observed := fp.RuntimeConfigObserved()
	keys := make([]string, 0, len(fp.Config))
	for k := range fp.Config {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := fp.Config[k]
		if v == "" {
			v = "(unset)"
			if !observed {
				v = "(unobserved)"
			}
		}
		fmt.Printf("    %-26s %s\n", terminalText(k), terminalText(v))
	}
	if !observed {
		render.Field(os.Stdout, "  ! config", deviceLabelWidth,
			"the serving process was not read, so these values are unobserved "+
				"rather than the daemon's settings", render.Width())
	}
}

func writeDeviceProfile(fp device.Fingerprint, prof device.Profile) {
	// Both of these run long: a profile description is a sentence, and the
	// comparability key is a pipe-joined record of every field that decides
	// whether two runs may be compared. Wrapping keeps them inside the rule the
	// rest of the block observes.
	render.Field(os.Stdout, "  profile", deviceLabelWidth,
		terminalText(prof.Name)+" - "+terminalText(prof.Description), render.Width())
	// The key is deliberately NOT wrapped. It is one identifier, and the GPU
	// name inside it contains spaces, so a wrap would put a line break where a
	// space is and anyone copying it out would copy something else. Let the
	// terminal own that decision.
	fmt.Println("  key")
	fmt.Printf("    %s\n", terminalText(fp.Key()))
}

// deviceLabelWidth matches the "  inference_device   " column above.
const deviceLabelWidth = 21

func cmdProfiles(ctx context.Context, args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "new":
			if len(args) > 2 {
				errPrint("too many arguments", "profiles new accepts at most one name", "fitr profiles new [name]")
				return exitUsage
			}
			name := ""
			if len(args) > 1 {
				name = args[1]
			}
			return cmdProfilesNew(ctx, name)
		case "-h", "--help", "help":
			if len(args) > 1 {
				errPrint("unexpected argument", args[1], "fitr profiles --help")
				return exitUsage
			}
			writeAskedHelp(os.Stdout, "usage: fitr profiles [new [name]]")
			return exitOK
		default:
			errPrint(fmt.Sprintf("unknown profiles subcommand %q", args[0]), "",
				"fitr profiles    or    fitr profiles new [name]")
			return exitUsage
		}
	}
	fp := device.Detect(ctx, probeBackend(ctx))
	active, _ := device.SelectProfile("", fp)
	profs, err := device.LoadProfiles()
	if err != nil {
		errPrint(err.Error(), "", "")
		return exitError
	}
	for _, p := range profs {
		mark := " "
		if p.Name == active.Name {
			mark = "*"
		}
		fmt.Printf(" %s %-12s %s\n", terminalText(mark), terminalText(p.Name), terminalText(p.Description))
	}
	fmt.Println("\n  * = auto-selected for this machine")
	fmt.Println("  next   fitr profiles new [name]   # UNCALIBRATED local copy; edit the gates")
	return exitOK
}

func cmdProfilesNew(ctx context.Context, name string) int {
	fp := device.Detect(ctx, probeBackend(ctx))
	p, err := device.ScaffoldProfile(name, fp)
	if err != nil {
		errPrint(err.Error(), "", "")
		return exitError
	}
	path, err := device.WriteProfile(device.UserProfilesDir(), p)
	if err != nil {
		errPrint(err.Error(), "", "pick a new name, or edit the existing file")
		return exitError
	}
	fmt.Printf("  wrote  %s\n", terminalText(path))
	fmt.Println("  UNCALIBRATED copy of default. Run models you already have opinions")
	fmt.Println("  about, then edit the gates so the verdicts match lived experience.")
	fmt.Println("  Do not publish these numbers as a calibrated community profile.")
	return exitOK
}

// cmdStatus is what a bare `fitr` prints after install: this box, what is
// already serving, current evidence, and one next command per row.
func cmdStatus(ctx context.Context, args []string) int {
	fs := commandFlags("fitr")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	backend := fs.String("backend", "auto", "auto|ollama|llama-server|openai")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if !render.ValidMode(*mode) {
		errPrint("invalid display mode", *mode, "use auto, rich, plain, json, or none")
		return exitUsage
	}
	if fs.NArg() > 0 {
		rest := []string{fs.Arg(0), "--display", *mode, "--backend", *backend}
		rest = append(rest, fs.Args()[1:]...)
		return cmdAdvise(ctx, rest)
	}
	return printInventory(ctx, *backend, *mode)
}
