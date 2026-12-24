package device

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const cpuBusyInterval = 500 * time.Millisecond

// HostCPUBusy samples how many logical CPUs other work kept busy over a short
// interval (#255). It is taken while no candidate is resident. The value moves
// by the second, so it is display evidence and never part of a fingerprint.
func HostCPUBusy(ctx context.Context) (busy float64, ok bool) {
	if runtime.GOOS != "linux" {
		return 0, false
	}
	before, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, false
	}
	timer := time.NewTimer(cpuBusyInterval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return 0, false
	case <-timer.C:
	}
	after, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, false
	}
	share, ok := cpuBusyShare(string(before), string(after))
	return share * float64(runtime.NumCPU()), ok
}

func cpuBusyShare(before, after string) (float64, bool) {
	total0, idle0, ok0 := cpuTicks(before)
	total1, idle1, ok1 := cpuTicks(after)
	if !ok0 || !ok1 || total1 <= total0 || idle1 < idle0 || idle1-idle0 > total1-total0 {
		return 0, false
	}
	total := total1 - total0
	return float64(total-(idle1-idle0)) / float64(total), true
}

// cpuTicks reads the aggregate line. Per proc_stat(5), guest time is already
// included in user time, so only the first eight counters are summed.
func cpuTicks(stat string) (total, idle uint64, ok bool) {
	line, _, _ := strings.Cut(stat, "\n")
	fields := strings.Fields(line)
	if len(fields) < 9 || fields[0] != "cpu" {
		return 0, 0, false
	}
	for i, field := range fields[1:9] {
		ticks, err := strconv.ParseUint(field, 10, 64)
		if err != nil || ticks > 1<<60 {
			return 0, 0, false
		}
		total += ticks
		if i == 3 || i == 4 { // idle, iowait
			idle += ticks
		}
	}
	return total, idle, true
}

// CPUContentionNote names the background load beside a CPU-only speed result.
// It reports what was observed and the lever, never a thread count to use.
func CPUContentionNote(placement string, busy float64, logical int) string {
	if placement != "CPU" || logical <= 0 || busy < 1 {
		return ""
	}
	return fmt.Sprintf("other programs kept %.1f of %d logical CPUs busy before the load; "+
		"CPU inference that uses every CPU can stall behind them. "+
		"Treat speed as this moment's result, and try a lower num_thread or a quieter machine", busy, logical)
}
