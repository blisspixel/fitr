package experiment

import (
	"testing"

	"github.com/blisspixel/fitr/internal/device"
)

func TestDepthListenerCannotPromoteOrInventReadings(t *testing.T) {
	const policy = device.ListenerPolicyV1
	s := DepthStepObservation{Outcome: "measured"}
	if !s.validListenerReadings(policy, 1000) {
		t.Fatal("missing counters prevent unrelated timing")
	}
	d := device.ProcPagingCounters{Pswpout: 1}.Subtract(device.ProcPagingCounters{}, "cold_prompt")
	s.Paging = &d
	if s.validListenerReadings(policy, 1000) {
		t.Fatal("paging pressure suppressed")
	}
	s.Paged = true
	if !s.validListenerReadings(policy, 1000) || s.validListenerReadings("", 1000) {
		t.Fatal("unsealed counters")
	}
	fp := &device.ProcessFootprintReceipt{Schema: device.ProcessFootprintSchema, PIDBinding: "listener", Formula: device.ProcessFootprintFormula, Samples: 2}
	s.ProcessFootprint = fp
	fp.AcceleratorPool.BaselinePhase = "in_run"
	if !s.validListenerReadings(policy, 1000) {
		t.Fatal("missing diagnostic footprint")
	}
	fp.ClientGTT = &device.DRMClientGTT{State: "observed"}
	if s.validListenerReadings(policy, 1000) {
		t.Fatal("client with no paired readings")
	}
	fp.ClientGTT = nil
	fp.FitCleanly = true
	if s.validListenerReadings(policy, 1000) {
		t.Fatal("clean fit from in-run baseline")
	}
	fp.FitCleanly = false
	fp.AcceleratorPool.BaselinePhase = "pre_load"
	if s.validListenerReadings(policy, 1000) {
		t.Fatal("invented pre-load baseline")
	}
	s.ProcessFootprint = nil
	s.Outcome = "skipped_projected_over_limit"
	if s.validListenerReadings(policy, 1000) {
		t.Fatal("unmeasured phase with readings")
	}
	s.Outcome = "measured"
	d.PswpinDelta = nil
	if s.validListenerReadings(policy, 1000) {
		t.Fatal("partially observed deltas")
	}
}
