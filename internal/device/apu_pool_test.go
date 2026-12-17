package device

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAPUTransientAvailabilityAndGTTExceedsRAMReason(t *testing.T) {
	t1 := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	t2 := t1.Add(50 * time.Millisecond)

	u64 := func(v uint64) *uint64 { return &v }
	acc := &UnifiedPoolAccount{
		MemTotalBytes:            u64(201_863_462_912),
		CrashkernelReservedBytes: u64(4_563_402_752),
		GTTTotalBytes:            u64(188_978_561_024),
		GTTUsedBytes:             u64(100_000_000_000),
		TTMPagesLimit:            u64(46_137_344),
	}
	classifyGTTPoolNotes(acc)
	if acc.GTTLimitSource != "ttm.pages_limit" || acc.GTTExceedsRAMReason != "" {
		t.Fatalf("account = %+v", acc)
	}

	// Host MemAvailable binds when smaller than GTT headroom (88.98 GB vs 20 GB).
	obsHost, err := ComputeAPUTransientAvailability(acc, u64(20_000_000_000), t1, t2)
	if err != nil || obsHost.BindingSide != "host_mem_available" || obsHost.AvailableBytes != 20_000_000_000 || !obsHost.Transient {
		t.Fatalf("host-binding obs = %+v, err=%v", obsHost, err)
	}

	// GTT headroom binds when smaller than host MemAvailable (88.98 GB vs 120 GB).
	obsGTT, err := ComputeAPUTransientAvailability(acc, u64(120_000_000_000), t1, t2)
	if err != nil || obsGTT.BindingSide != "gtt_headroom" || obsGTT.AvailableBytes != 88_978_561_024 {
		t.Fatalf("gtt-binding obs = %+v, err=%v", obsGTT, err)
	}

	// GTT > MemTotal yields named reason and refuses budget.
	over := &UnifiedPoolAccount{
		MemTotalBytes: u64(128 << 30),
		GTTTotalBytes: u64(160 << 30),
		GTTUsedBytes:  u64(0),
		TTMPagesLimit: u64(41_943_040),
	}
	classifyGTTPoolNotes(over)
	if !strings.Contains(over.GTTExceedsRAMReason, "ttm.pages_limit") {
		t.Fatalf("expected named reason with ttm.pages_limit, got %q", over.GTTExceedsRAMReason)
	}
	if _, err := ComputeAPUTransientAvailability(over, u64(100<<30), t1, t2); err == nil {
		t.Fatal("expected refusal when GTT exceeds MemTotal")
	}

	advice := FormatAPUPoolLeverAdvice(acc, 8<<30)
	if len(advice) < 2 || !strings.Contains(advice[0], "ttm.pages_limit=") || !strings.Contains(advice[1], "crashkernel") {
		t.Fatalf("unexpected advice: %v", advice)
	}
}

func TestReadUnifiedPoolAccountAbsentFilesStayNil(t *testing.T) {
	base := t.TempDir()
	acc := ReadUnifiedPoolAccountAt(filepath.Join(base, "proc"), filepath.Join(base, "sys"), filepath.Join(base, "drm"))
	if acc.InstalledBytes != nil || acc.MemTotalBytes != nil || acc.CrashkernelReservedBytes != nil ||
		acc.GTTTotalBytes != nil || acc.TTMPagesLimit != nil || acc.AMDGPUGTTSizeMiB != nil {
		t.Fatalf("absent sysfs/procfs files must stay nil, never zero: %+v", acc)
	}
	if acc.FieldStates["crashkernel_reserved_bytes"] != "absent" || acc.FieldStates["ttm_pages_limit"] != "absent" {
		t.Fatalf("expected absent states, got %+v", acc.FieldStates)
	}
}

func TestAPUMissingInputsCannotSupportCapacity(t *testing.T) {
	total, used, avail := uint64(32<<30), uint64(0), uint64(4<<30)
	acc := &UnifiedPoolAccount{GTTTotalBytes: &total, GTTUsedBytes: &used}
	if _, err := ComputeAPUTransientAvailability(acc, &avail, time.Now(), time.Now()); err == nil {
		t.Error("missing MemTotal accepted")
	}
	acc.MemTotalBytes = &total
	used = total + 1
	if _, err := ComputeAPUTransientAvailability(acc, &avail, time.Now(), time.Now()); err == nil {
		t.Error("impossible GTT counters accepted")
	}
	acc.MemTotalBytes = new(uint64(64 << 30))
	if advice := FormatAPUPoolLeverAdvice(acc, 0); len(advice) > 0 {
		t.Errorf("unsolicited advice %v", advice)
	}
	absent := ReadUnifiedPoolAccountAt(t.TempDir(), t.TempDir(), t.TempDir())
	for _, key := range []string{"gtt_used_bytes", "gtt_total_bytes", "uma_carveout_bytes"} {
		if absent.FieldStates[key] == "" {
			t.Errorf("missing state for %s", key)
		}
	}
}

func TestAPUMalformedMemTotalCannotSupplyPlan(t *testing.T) {
	for _, line := range []string{"MemTotal: 100 MB", "MemTotal: 100 kB trailing", "MemTotal: 100", "MemTotal: 100 kB\nMemTotal: 200 kB"} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "meminfo"), []byte(line+"\nSwapTotal: 0 kB\n"), 0600); err != nil {
			t.Fatal(err)
		}
		a := ReadUnifiedPoolAccountAt(root, root, root)
		if a.MemTotalBytes != nil || a.FieldStates["mem_total_bytes"] != "invalid" || a.SwapTotalBytes == nil || *a.SwapTotalBytes != 0 {
			t.Errorf("accepted %q", line)
		}
	}
}
