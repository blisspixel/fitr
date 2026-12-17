package record

import (
	"errors"

	"github.com/blisspixel/fitr/internal/device"
)

// Observations may be unavailable, but can never be attached to an
// unplanned phase or used to describe another runtime.
func (r *Record) validateListenerEvidence() error {
	p := r.TaskPlan
	if p.ListenerPolicy == "" && len(r.Paging) == 0 && r.ProcessFootprint == nil {
		return nil
	}
	if p.ListenerPolicy != device.ListenerPolicyV1 || r.Manifest == nil || r.Manifest.Model.Backend != "llama-server" {
		return errors.New("listener evidence requires a planned llama-server observation")
	}
	if fp := r.ProcessFootprint; fp != nil && (fp.Schema != device.ProcessFootprintSchema || fp.PIDBinding != "listener" ||
		fp.SampleIntervalMS != 500 || fp.ProcessIdentityChanged || fp.Samples <= 0 || !fp.ValidClientGTT() ||
		fp.AcceleratorPool.BaselinePhase != "in_run" && fp.AcceleratorPool.BaselinePhase != "unobserved") {
		return errors.New("invalid in-run listener footprint")
	}
	planned := map[string]bool{
		"speed": p.SpeedSamples > 0, "coding": p.CodeTrials > 0, "checks": p.CheckTrialsLimit > 0,
		"plumbing": p.Plumbing, "tools": p.ToolTrials > 0, "withdrawal": p.Withdrawal,
		"refusal": p.RefusalTrials > 0, "agentic": p.AgenticTrials > 0, "context": p.ContextCells > 0,
	}
	for _, d := range r.Paging {
		if !planned[d.Phase] || !d.Complete() {
			return errors.New("unplanned, repeated or incomplete paging observation")
		}
		delete(planned, d.Phase)
	}
	return nil
}
