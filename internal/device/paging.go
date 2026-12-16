package device

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/boundedio"
)

// ListenerPolicyV1 seals a 10% read threshold with major faults, or any
// system swap, and 500 ms in-run sampling where GTT is visible.
const ListenerPolicyV1 = "linux-listener-v1"

// ProcPagingCounters captures Linux procfs/vmstat paging counters before and
// after a measured phase (/proc/PID/stat majflt, /proc/PID/io read_bytes,
// /proc/vmstat pswpin & pswpout).
type ProcPagingCounters struct {
	MajFlt    uint64 `json:"majflt"`
	ReadBytes uint64 `json:"read_bytes"`
	Pswpin    uint64 `json:"pswpin"`
	Pswpout   uint64 `json:"pswpout"`
}

// PagingDelta is raw evidence. Persist only differences, never a PID or
// process start time. Pointers preserve absent versus measured zero on disk.
type PagingDelta struct {
	Phase          string  `json:"phase"`
	MajFltDelta    *uint64 `json:"majflt_delta,omitempty"`
	ReadBytesDelta *uint64 `json:"read_bytes_delta,omitempty"`
	PswpinDelta    *uint64 `json:"pswpin_delta,omitempty"`
	PswpoutDelta   *uint64 `json:"pswpout_delta,omitempty"`
}

func (d PagingDelta) Complete() bool {
	return d.MajFltDelta != nil && d.ReadBytesDelta != nil && d.PswpinDelta != nil && d.PswpoutDelta != nil
}

type PhasePagingObservation struct {
	PagingDelta
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

// Subtract rejects a reset or wrap. Saturating to zero would certify a
// clean phase that was never observed.
func (after ProcPagingCounters) Subtract(before ProcPagingCounters, phase string) PagingDelta {
	d := PagingDelta{Phase: phase}
	if after.MajFlt < before.MajFlt || after.ReadBytes < before.ReadBytes || after.Pswpin < before.Pswpin || after.Pswpout < before.Pswpout {
		return d
	}
	d.MajFltDelta = new(after.MajFlt - before.MajFlt)
	d.ReadBytesDelta = new(after.ReadBytes - before.ReadBytes)
	d.PswpinDelta = new(after.Pswpin - before.Pswpin)
	d.PswpoutDelta = new(after.Pswpout - before.Pswpout)
	return d
}

func ClassifyPhasePaging(before, after ProcPagingCounters, size int64, threshold float64) PhasePagingObservation {
	return after.Subtract(before, "").classify(size, threshold)
}

func (d PagingDelta) Observation(size int64) PhasePagingObservation {
	return d.classify(size, 0.10)
}

// "resident" means the threshold did not fire. It is never proof of an
// allocation or an attribution of system swap to this listener.
func (d PagingDelta) classify(size int64, threshold float64) PhasePagingObservation {
	o := PhasePagingObservation{PagingDelta: d, State: "unknown"}
	if !d.Complete() || math.IsNaN(threshold) || threshold <= 0 || threshold > 1 {
		return o
	}
	if *d.PswpinDelta > 0 || *d.PswpoutDelta > 0 {
		o.State = "paged"
		o.Reason = fmt.Sprintf("system paging observed (pswpin_delta=%d pswpout_delta=%d)", *d.PswpinDelta, *d.PswpoutDelta)
		return o
	}
	if size <= 0 {
		return o
	}
	o.State = "resident"
	limit := uint64(math.Ceil(float64(size) * threshold))
	if threshold == 0.10 {
		limit = (uint64(size) + 9) / 10
	}
	if *d.MajFltDelta > 0 && *d.ReadBytesDelta >= limit {
		o.State = "paged"
		o.Reason = fmt.Sprintf("paging signal (read_bytes_delta=%d majflt_delta=%d)", *d.ReadBytesDelta, *d.MajFltDelta)
	}
	return o
}

// ReadProcPaging reads all required counters from a listener and its host.
func ReadProcPaging(root string, pid int) (ProcPagingCounters, bool) {
	dir := filepath.Join(root, strconv.Itoa(pid))
	stat, e1 := boundedio.ReadFile(filepath.Join(dir, "stat"), maxProcFileBytes)
	ioData, e2 := boundedio.ReadFile(filepath.Join(dir, "io"), maxProcFileBytes)
	vmData, e3 := boundedio.ReadFile(filepath.Join(root, "vmstat"), maxProcFileBytes)
	if e1 != nil || e2 != nil || e3 != nil {
		return ProcPagingCounters{}, false
	}
	maj, ok1 := ParseProcStatMajFlt(stat)
	read, ok2 := ParseProcIOBytes(ioData)
	vm := ParseProcVMStat(vmData)
	in, ok3 := vm["pswpin"]
	out, ok4 := vm["pswpout"]
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return ProcPagingCounters{}, false
	}
	return ProcPagingCounters{MajFlt: maj, ReadBytes: read, Pswpin: in, Pswpout: out}, true
}

// ParseProcIOBytes requires a single unambiguous read_bytes counter.
func ParseProcIOBytes(data []byte) (uint64, bool) {
	var n uint64
	var found bool
	for line := range strings.SplitSeq(string(data), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if strings.TrimSpace(k) != "read_bytes" {
			continue
		}
		value, err := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
		if found || !ok || err != nil {
			return 0, false
		}
		n, found = value, true
	}
	return n, found
}

// ParseProcStatMajFlt extracts field 12 (majflt) from Linux /proc/<pid>/stat.
func ParseProcStatMajFlt(data []byte) (uint64, bool) {
	text := string(data)
	end := strings.LastIndex(text, ") ")
	if end < 0 {
		return 0, false
	}
	fields := strings.Fields(text[end+2:])
	// After ") ", field[0] is state (field 3), so field 12 (majflt) is index 9.
	if len(fields) <= 9 {
		return 0, false
	}
	n, err := strconv.ParseUint(fields[9], 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}
