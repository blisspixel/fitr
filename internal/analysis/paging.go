package analysis

import "github.com/blisspixel/fitr/internal/record"

// addListenerEvidence runs even without an allocation. System pressure can
// disprove clean fit but cannot establish what process caused it.
func (c *Capacity) addListenerEvidence(r *record.Record) {
	if fp := r.ProcessFootprint; fp != nil {
		c.PagingReason = fp.System.PressureReason()
		c.PressureFailure = c.PagingReason != ""
	}
	if r.Manifest == nil {
		return
	}
	for _, d := range r.Paging {
		o := d.Observation(r.Manifest.Model.SizeBytes)
		// Zero deltas do not establish physical residency of mapped weights.
		if o.State == "resident" {
			o.State = "below_threshold"
		}
		c.Paging = append(c.Paging, o)
		if o.State != "paged" {
			continue
		}
		c.Paged = true
		if c.PagingReason == "" {
			c.PagingReason = d.Phase + " paged. " + o.Reason
		}
		if d.PswpoutDelta != nil && *d.PswpoutDelta > 0 && !c.PressureFailure {
			c.PressureFailure = true
			c.PagingReason = d.Phase + " did not fit cleanly. " + o.Reason
		}
	}
}
