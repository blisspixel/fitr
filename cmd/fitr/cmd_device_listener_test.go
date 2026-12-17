package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/device"
)

func TestDeviceEndpointIsLocalOnly(t *testing.T) {
	for _, endpoint := range []string{"", "localhost", "http://localhost:1234", "http://192.0.2.1:1234", "http://secret@127.0.0.1:1234", "http://[::1]:1234/?secret", "http://127.0.0.1:80/v1"} {
		code := cmdDevice(context.Background(), []string{"--endpoint", endpoint, "--display", "none"})
		if code != exitUsage {
			t.Fatalf("unexpected endpoint accepted, exit %d", code)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if code := cmdDevice(ctx, []string{"--endpoint", "http://127.0.0.1:1234"}); code != exitInterrupt {
		t.Fatal(code)
	}
	output, code := captureTopStdout(t, func() int {
		return cmdDevice(context.Background(), []string{"--endpoint", "http://127.0.0.1:1", "--display", "json"})
	})
	if code != exitUnresolved || !strings.Contains(output, "unavailable") || strings.Contains(output, "127.0.0.1") {
		t.Fatalf("unresolved %d %s", code, output)
	}
}

func TestDeviceClientReadings(t *testing.T) {
	used, charged, zero := uint64(1234), uint64(900), uint64(0)
	v := &device.DRMGTTSample{Descriptors: 1, AdapterUsed: &used, Resident: &charged, Shared: &zero}
	fp := device.BuildProcessFootprintReceiptObserved(device.ProcessFootprintObservation{Samples: 1, AlignedSamples: 1, Adapter: "card1", GTTBaselineObserved: true, GTTPeakObserved: true, GTTPeak: used, GTTBaselinePhase: "in_run"})
	fp.ClientGTT = &device.DRMClientGTT{State: "observed", Paired: 1, First: v, Peak: v, Last: v}
	out, code := captureTopStdout(t, func() int { return showListenerMemory(&fp, "json") })
	if code != exitOK || !json.Valid([]byte(out)) || !strings.Contains(out, "resident_bytes") || strings.Contains(out, "footprint_bytes") {
		t.Fatal(out)
	}
	out, code = captureTopStdout(t, func() int { return showListenerMemory(&fp, "plain") })
	if code != exitOK || !strings.Contains(out, "900 bytes") || !strings.Contains(out, "1234 bytes") || !strings.Contains(out, "unresolved") {
		t.Fatal(out)
	}
	fp.ClientGTT = &device.DRMClientGTT{State: "multiple_clients"}
	out, code = captureTopStdout(t, func() int { return showListenerMemory(&fp, "plain") })
	if code != exitUnresolved || !strings.Contains(out, "multiple_clients") {
		t.Fatal(out)
	}
	if showListenerMemory(nil, "none") != exitUnresolved {
		t.Fatal("missing listener returned success")
	}
}
