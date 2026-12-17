package main

import (
	"context"
	"fmt"
	"net"
	"net/url"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/listen"
	"github.com/blisspixel/fitr/internal/render"
)

// inspectListener uses socket ownership, never an HTTP request or runtime
// probe. Avoid echoing the supplied URL or the machine fingerprint.
func inspectListener(ctx context.Context, raw, mode string) int {
	ep, err := listen.ParseEndpoint(raw)
	u, urlErr := url.Parse(raw)
	if err != nil || urlErr != nil || !ep.Local || !net.ParseIP(ep.Host).IsLoopback() || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		errPrint("expected a literal loopback HTTP endpoint with a port", "", "fitr device --endpoint http://127.0.0.1:8080")
		return exitUsage
	}
	if ctx.Err() != nil {
		return exitInterrupt
	}
	o := startListenerObservation(ctx, ep)
	var r Result
	o.finish(&r)
	if ctx.Err() != nil {
		return exitInterrupt
	}
	return showListenerMemory(r.ProcessFootprint, mode)
}

func showListenerMemory(fp *device.ProcessFootprintReceipt, mode string) int {
	result := struct {
		Schema string               `json:"schema"`
		State  string               `json:"state"`
		Client *device.DRMClientGTT `json:"client_gtt,omitempty"`
		Scope  string               `json:"scope"`
	}{"fitr.listener-gtt.v1", "unavailable", nil, "DRM client and adapter counters only. Exact model residency is unresolved."}
	code := exitUnresolved
	if fp != nil && fp.ClientGTT != nil && !fp.ProcessIdentityChanged && fp.ValidClientGTT() {
		result.Client = fp.ClientGTT
		result.State = result.Client.State
		if result.State == "observed" {
			code = exitOK
		}
	}
	switch render.Resolve(mode) {
	case "json":
		if writeExperimentJSON(result) != exitOK {
			return exitError
		}
	case "none":
	default:
		if code != exitOK {
			fmt.Printf("  Listener GTT       %s\n  Requires one readable AMD GPU client on a local Linux llama-server.\n", result.State)
		} else {
			c := result.Client.Last
			fmt.Printf("  Client resident    %d bytes of GTT\n", *c.Resident)
			fmt.Printf("  Adapter used       %d bytes of GTT\n", *c.AdapterUsed)
			if c.Shared != nil {
				fmt.Printf("  Reported shared    %d bytes of GTT\n", *c.Shared)
			}
			fmt.Printf("  %s\n", result.Scope)
		}
	}
	return code
}
