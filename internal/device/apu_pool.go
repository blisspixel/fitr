package device

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/capacity"
)

const APUAvailabilityFormula = capacity.APUAvailabilityFormula

// UnifiedPoolAccount is the read-only Linux AMD APU host-configuration memory
// account (#144). Absent kernel/sysfs files stay nil (never fabricated as zero)
// and carry explicit per-field state in FieldStates.
type UnifiedPoolAccount struct {
	InstalledBytes           *uint64           `json:"installed_bytes"`
	MemTotalBytes            *uint64           `json:"mem_total_bytes"`
	CrashkernelReservedBytes *uint64           `json:"crashkernel_reserved_bytes"`
	UMACarveoutBytes         *uint64           `json:"uma_carveout_bytes"`
	GTTTotalBytes            *uint64           `json:"gtt_total_bytes"`
	GTTUsedBytes             *uint64           `json:"gtt_used_bytes"`
	GTTLimitSource           string            `json:"gtt_limit_source"`
	TTMPagesLimit            *uint64           `json:"ttm_pages_limit"`
	AMDGPUGTTSizeMiB         *uint64           `json:"amdgpu_gttsize_mib"`
	SwapTotalBytes           *uint64           `json:"swap_total_bytes"`
	FieldStates              map[string]string `json:"field_states,omitempty"`
	Notes                    []string          `json:"notes,omitempty"`
	GTTExceedsRAMReason      string            `json:"gtt_exceeds_ram_reason,omitempty"`
}

type APUAvailabilityObservation = capacity.APUAvailabilityObservation

// ReadUnifiedPoolAccountAt reads Linux procfs/sysfs/drm fixtures read-only.
// It never writes to /sys/module or any boot/kernel file.
func ReadUnifiedPoolAccountAt(procRoot, sysRoot, drmRoot string) *UnifiedPoolAccount {
	acc := &UnifiedPoolAccount{
		GTTLimitSource: "unobserved",
		FieldStates:    map[string]string{"installed_bytes": "unobserved", "gtt_used_bytes": "unobserved", "gtt_total_bytes": "unobserved", "uma_carveout_bytes": "unobserved"},
	}
	meminfo := parseProcMeminfoBytes(filepath.Join(procRoot, "meminfo"))
	assignOptionalBytes(&acc.MemTotalBytes, acc.FieldStates, "mem_total_bytes", meminfo, "MemTotal")
	assignOptionalBytes(&acc.SwapTotalBytes, acc.FieldStates, "swap_total_bytes", meminfo, "SwapTotal")

	readSysfsUintPtr(&acc.CrashkernelReservedBytes, acc.FieldStates, "crashkernel_reserved_bytes",
		filepath.Join(sysRoot, "kernel", "kexec_crash_size"))
	readSysfsUintPtr(&acc.TTMPagesLimit, acc.FieldStates, "ttm_pages_limit",
		filepath.Join(sysRoot, "module", "ttm", "parameters", "pages_limit"))
	readSysfsUintPtr(&acc.AMDGPUGTTSizeMiB, acc.FieldStates, "amdgpu_gttsize_mib",
		filepath.Join(sysRoot, "module", "amdgpu", "parameters", "gttsize"))

	readAPUDRMInto(acc, drmRoot)
	classifyGTTPoolNotes(acc)
	return acc
}

func classifyGTTPoolNotes(acc *UnifiedPoolAccount) {
	switch {
	case acc.TTMPagesLimit != nil && *acc.TTMPagesLimit > 0:
		acc.GTTLimitSource = "ttm.pages_limit"
	case acc.AMDGPUGTTSizeMiB != nil && *acc.AMDGPUGTTSizeMiB > 0:
		acc.GTTLimitSource = "amdgpu.gttsize"
	case acc.GTTTotalBytes != nil:
		acc.GTTLimitSource = "driver default"
	}
	if acc.CrashkernelReservedBytes != nil && *acc.CrashkernelReservedBytes > 0 {
		acc.Notes = append(acc.Notes, "crashkernel_reserved")
	}
	if acc.GTTTotalBytes != nil && acc.MemTotalBytes != nil {
		if *acc.GTTTotalBytes > *acc.MemTotalBytes {
			acc.GTTExceedsRAMReason = fmt.Sprintf(
				"gtt_total_bytes (%d) exceeds mem_total_bytes (%d); limit source is %s; no budget inferred",
				*acc.GTTTotalBytes, *acc.MemTotalBytes, acc.GTTLimitSource)
			acc.Notes = append(acc.Notes, "gtt_exceeds_mem_total")
		}
	}
}

// ComputeAPUTransientAvailability returns min(gtt_total - gtt_used, MemAvailable)
// sealed with both inputs and timestamps so --capacity-reserve-gb can bound
// unified-pool plans honestly without treating either counter alone as headroom.
func ComputeAPUTransientAvailability(account *UnifiedPoolAccount, memAvailableBytes *uint64, gttAt, memAt time.Time) (*APUAvailabilityObservation, error) {
	if account == nil {
		return nil, errors.New("unified pool account is unavailable")
	}
	if account.GTTExceedsRAMReason != "" {
		return nil, errors.New(account.GTTExceedsRAMReason)
	}
	if account.GTTTotalBytes == nil || account.GTTUsedBytes == nil || memAvailableBytes == nil {
		return nil, errors.New("both GTT headroom (gtt_total, gtt_used) and host MemAvailable are required")
	}
	if account.MemTotalBytes == nil {
		return nil, errors.New("MemTotal is required to check the mapping limit")
	}
	return capacity.NewAPUAvailability(*account.GTTTotalBytes, *account.GTTUsedBytes, *account.MemTotalBytes, *memAvailableBytes, gttAt, memAt)
}

// FormatAPUPoolLeverAdvice prints read-only kernel-parameter lever arithmetic
// from observed values and an operator-supplied reserve without mutating any file.
func FormatAPUPoolLeverAdvice(account *UnifiedPoolAccount, operatorReserveBytes uint64) []string {
	if account == nil || account.MemTotalBytes == nil || operatorReserveBytes == 0 {
		return nil
	}
	var advice []string
	if account.GTTExceedsRAMReason != "" {
		return []string{account.GTTExceedsRAMReason}
	}
	if *account.MemTotalBytes > operatorReserveBytes {
		targetBytes := *account.MemTotalBytes - operatorReserveBytes
		if account.GTTTotalBytes != nil && targetBytes > *account.GTTTotalBytes {
			pages := targetBytes / uint64(os.Getpagesize())
			advice = append(advice, fmt.Sprintf(
				"GTT limit (%s) is below MemTotal minus your reserve. ttm.pages_limit=%d targets %d bytes (leaves less host memory)",
				account.GTTLimitSource, pages, pages*uint64(os.Getpagesize())))
		}
	}
	if account.CrashkernelReservedBytes != nil && *account.CrashkernelReservedBytes > 0 {
		advice = append(advice, fmt.Sprintf(
			"crashkernel reserves %d bytes for crash dumps, outside MemTotal",
			*account.CrashkernelReservedBytes))
	}
	return advice
}

func parseProcMeminfoBytes(path string) map[string]*uint64 {
	b, err := boundedio.ReadFile(path, maxProcFileBytes)
	if err != nil {
		return nil
	}
	out := map[string]*uint64{}
	for _, line := range strings.Split(string(b), "\n") {
		k, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if k != "MemTotal" && k != "SwapTotal" {
			continue
		}
		_, repeated := out[k]
		out[k] = nil
		fields := strings.Fields(rest)
		if repeated || len(fields) != 2 || fields[1] != "kB" {
			continue
		}
		if v, err := strconv.ParseUint(fields[0], 10, 64); err == nil && v <= math.MaxUint64/1024 {
			out[k] = new(v * 1024)
		}
	}
	return out
}

func assignOptionalBytes(dst **uint64, states map[string]string, field string, m map[string]*uint64, key string) {
	if m == nil {
		states[field] = "absent"
		return
	}
	v, ok := m[key]
	if !ok {
		states[field] = "absent"
		return
	}
	if v == nil {
		states[field] = "invalid"
		return
	}
	*dst = v
	states[field] = "observed"
}

func readSysfsUintPtr(dst **uint64, states map[string]string, field, path string) {
	b, err := boundedio.ReadFile(path, 4096)
	if errors.Is(err, os.ErrNotExist) {
		states[field] = "absent"
		return
	}
	if err != nil {
		states[field] = "unreadable"
		return
	}
	text := strings.TrimSpace(string(b))
	v, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		states[field] = "invalid"
		return
	}
	*dst = &v
	states[field] = "observed"
}
