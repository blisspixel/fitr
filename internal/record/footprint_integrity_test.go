package record

import (
	"bytes"
	"testing"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
)

func TestCompletionRejectsInjectedFootprint(t *testing.T) {
	r := completedEvidenceRecord(t, []eval.ExecResult{{Outcome: eval.OutcomeInconclusive}},
		[]eval.CheckOutcome{{TaskID: "check", Pass: true, Outcome: eval.OutcomePass}})
	fp := device.BuildProcessFootprintReceipt("card0", 500, 10, device.PeakHostCounters{RSSAnonPeakBytes: 1 << 30}, 100, 1000, device.SystemFootprint{}, nil, false)
	r.ProcessFootprint = &fp
	if err := r.ValidateEvidenceContract(); err == nil {
		t.Fatal("completion accepted an injected process footprint")
	}
}

func TestListenerEvidenceBoundToManifestAndCompletion(t *testing.T) {
	plan := TaskPlan{ListenerPolicy: device.ListenerPolicyV1, SpeedSamples: 1}
	phase := device.ProcPagingCounters{MajFlt: 1, ReadBytes: 10}.Subtract(device.ProcPagingCounters{}, "speed")
	fp := device.BuildProcessFootprintReceiptObserved(device.ProcessFootprintObservation{Samples: 1, SampleIntervalMS: 500, GTTBaselineObserved: true, GTTBaselinePhase: "in_run", Adapter: "card0"})
	r := &Record{TaskPlan: plan, Paging: []device.PagingDelta{phase}, ProcessFootprint: &fp, Manifest: &RunManifest{Model: ModelIdentity{Backend: "llama-server"}}}
	if err := r.validateListenerEvidence(); err != nil {
		t.Fatal(err)
	}
	encode := func() []byte {
		b, err := r.completedEvidenceJSON(device.Profile{})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	original := encode()
	*r.Paging[0].ReadBytesDelta = 11
	if bytes.Equal(original, encode()) {
		t.Fatal("read bytes not sealed")
	}
	*r.Paging[0].ReadBytesDelta = 10
	fp.Samples++
	if bytes.Equal(original, encode()) {
		t.Fatal("sample count not sealed")
	}
	for _, change := range []func(*Record){
		func(a *Record) { a.Paging = append(a.Paging, phase) },
		func(a *Record) { a.TaskPlan.ListenerPolicy = "" },
		func(a *Record) { a.TaskPlan.SpeedSamples = 0 },
		func(a *Record) { a.Paging = []device.PagingDelta{{Phase: "speed"}} },
		func(a *Record) { a.Manifest = nil },
		func(a *Record) { a.ProcessFootprint = &device.ProcessFootprintReceipt{} },
	} {
		a := *r
		change(&a)
		if a.validateListenerEvidence() == nil {
			t.Fatal("invalid listener evidence accepted")
		}
	}
	plan.ListenerPolicy = "unknown"
	if plan.Validate() == nil {
		t.Fatal("unknown policy")
	}
}
