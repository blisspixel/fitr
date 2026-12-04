package render

import (
	"fmt"
	"io"

	"github.com/blisspixel/fitr/internal/llamaserver"
)

func WriteRuntimeMemory(w io.Writer, report llamaserver.RuntimeMemory) {
	width := Width()
	Field(w, "  Model", 17, report.Model, width)
	Field(w, "  Source", 17, report.Source, width)
	if report.AllocationContextTokens > 0 {
		Field(w, "  Allocation", 17, fmt.Sprintf("%d tokens across slots", report.AllocationContextTokens), width)
	}
	if report.Reason != "" {
		Field(w, "  Unavailable", 17, report.Reason, width)
		return
	}
	for _, device := range report.Devices {
		Field(w, "  Pool", 17, device.Name+" ("+device.Kind+")", width)
		Field(w, "    Model", 17, artifactBytes(device.ModelBytes), width)
		Field(w, "    Context", 17, artifactBytes(device.ContextBytes), width)
		Field(w, "    Compute", 17, artifactBytes(device.ComputeBytes), width)
	}
	Field(w, "  Scope", 17, "Router allocation. Fit and resident memory require separate evidence.", width)
}
