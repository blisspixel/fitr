package device

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/boundedio"
)

// Linux v7.0.14, 458c6079fc1d41d564c37679c8ace02cd83ee817:
// Documentation/gpu/drm-usage-stats.rst and drivers/gpu/drm/amd/amdgpu/
// amdgpu_{fdinfo,vm,gtt_mgr}.c. A client can include a mapping backed by a
// device allocation even when drm-shared-gtt is zero. Never add these bytes
// to RSS or use them as adapter growth.
const (
	maxListenerFDs    = 4096
	maxDRMDescriptors = 32
	maxDRMInfo        = 32 << 10
)

// DRMGTTSample pairs one client's resident bytes with a stable pair of
// surrounding adapter readings. Total and shared refer to preferred
// placement, whereas residency uses actual placement.
type DRMGTTSample struct {
	Descriptors int     `json:"descriptors"`
	AdapterUsed *uint64 `json:"adapter_used_bytes"`
	Resident    *uint64 `json:"resident_bytes"`
	Shared      *uint64 `json:"shared_bytes,omitempty"`
	Total       *uint64 `json:"total_bytes,omitempty"`
}

type DRMClientGTT struct {
	State  string        `json:"state"`
	Paired int           `json:"paired_samples,omitempty"`
	First  *DRMGTTSample `json:"first,omitempty"`
	Peak   *DRMGTTSample `json:"peak,omitempty"`
	Last   *DRMGTTSample `json:"last,omitempty"`
}

type drmKey struct {
	pci string
	id  uint64
}
type drmClient struct {
	key     drmKey
	reading DRMGTTSample
}

// Keys and descriptor numbers live only while collecting. A second open
// creates a distinct client even if both files name the same render node.
type drmSeries struct {
	key     drmKey
	summary DRMClientGTT
}

func (s *drmSeries) observe(client drmClient, state string) {
	r := &s.summary
	if r.State != "" && r.State != "observed" {
		return
	}
	if state != "observed" {
		*r = DRMClientGTT{State: state}
		return
	}
	if r.First == nil {
		s.key = client.key
		r.First = &client.reading
	} else if s.key != client.key {
		*r = DRMClientGTT{State: "client_changed"}
		return
	}
	r.State = "observed"
	r.Paired++
	r.Last = &client.reading
	if r.Peak == nil || *client.reading.Resident > *r.Peak.Resident {
		r.Peak = r.Last
	}
}

func validDRMSample(v *DRMGTTSample, maxUsed uint64) bool {
	return v != nil && v.Descriptors > 0 && v.Descriptors <= maxDRMDescriptors &&
		v.Resident != nil && v.AdapterUsed != nil && *v.AdapterUsed <= maxUsed &&
		(v.Shared == nil || v.Total == nil || *v.Shared <= *v.Total)
}

func sameDRMSample(a, b *DRMGTTSample) bool {
	eq := func(x, y *uint64) bool { return x == y || x != nil && y != nil && *x == *y }
	return a.Descriptors == b.Descriptors && eq(a.Resident, b.Resident) && eq(a.Shared, b.Shared) && eq(a.Total, b.Total) && eq(a.AdapterUsed, b.AdapterUsed)
}

// ValidClientGTT also accepts historical receipts with no client evidence.
func (r ProcessFootprintReceipt) ValidClientGTT() bool {
	c := r.ClientGTT
	if c == nil {
		return true
	}
	if c.State != "observed" {
		return slices.Contains([]string{"unavailable", "multiple_clients", "client_changed", "unstable", "incomplete"}, c.State) &&
			c.Paired == 0 && c.First == nil && c.Peak == nil && c.Last == nil
	}
	a := r.AcceleratorPool
	if r.ProcessIdentityChanged || a.AdapterChanged || !a.BaselineObserved || !a.PeakObserved || a.Adapter == "" ||
		c.Paired <= 0 || c.Paired != r.AlignedSamples || c.Paired != r.Samples {
		return false
	}
	for _, v := range []*DRMGTTSample{c.First, c.Peak, c.Last} {
		if !validDRMSample(v, a.GTTUsedPeakBytes) {
			return false
		}
	}
	if *c.Peak.Resident < *c.First.Resident || *c.Peak.Resident < *c.Last.Resident {
		return false
	}
	if *c.Peak.Resident == *c.First.Resident && !sameDRMSample(c.First, c.Peak) {
		return false
	}
	if c.Paired == 1 {
		return sameDRMSample(c.First, c.Last)
	}
	return c.Paired > 2 || sameDRMSample(c.Peak, c.First) || sameDRMSample(c.Peak, c.Last)
}

func drmBytes(value string) (*uint64, bool) {
	f := strings.Fields(value)
	if len(f) < 1 || len(f) > 2 {
		return nil, false
	}
	n, err := strconv.ParseUint(f[0], 10, 64)
	if err != nil {
		return nil, false
	}
	var multiplier uint64 = 1
	if len(f) == 2 {
		switch f[1] {
		case "KiB":
			multiplier = 1024
		case "MiB":
			multiplier = 1024 * 1024
		default:
			return nil, false
		}
	}
	if n > math.MaxUint64/multiplier {
		return nil, false
	}
	n *= multiplier
	return &n, true
}

func parseDRMInfo(data []byte, pci string) (drmClient, bool) {
	if len(data) > maxDRMInfo || len(data) == 0 || data[len(data)-1] != '\n' {
		return drmClient{}, false
	}
	fields := map[string]string{}
	for line := range strings.SplitSeq(string(data), "\n") {
		k, v, ok := strings.Cut(line, ":")
		switch k {
		case "drm-driver", "drm-pdev", "drm-client-id", "drm-resident-gtt", "drm-memory-gtt", "drm-shared-gtt", "drm-total-gtt":
			if _, dup := fields[k]; !ok || dup {
				return drmClient{}, false
			}
			fields[k] = strings.TrimSpace(v)
		}
	}
	id, err := strconv.ParseUint(fields["drm-client-id"], 10, 64)
	if err != nil || fields["drm-driver"] != "amdgpu" || pci == "" || fields["drm-pdev"] != pci {
		return drmClient{}, false
	}
	var v DRMGTTSample
	for k, dst := range map[string]**uint64{"drm-resident-gtt": &v.Resident, "drm-shared-gtt": &v.Shared, "drm-total-gtt": &v.Total} {
		if raw, present := fields[k]; present {
			n, ok := drmBytes(raw)
			if !ok {
				return drmClient{}, false
			}
			*dst = n
		}
	}
	if v.Resident == nil || v.Shared != nil && v.Total != nil && *v.Shared > *v.Total {
		return drmClient{}, false
	}
	if alias, present := fields["drm-memory-gtt"]; present {
		n, ok := drmBytes(alias)
		if !ok || *n != *v.Resident {
			return drmClient{}, false
		}
	}
	return drmClient{key: drmKey{pci, id}, reading: v}, true
}

func pciSlot(root string) string {
	b, err := boundedio.ReadFile(filepath.Join(root, "uevent"), 4096)
	if err != nil {
		return ""
	}
	var slot string
	for line := range strings.SplitSeq(string(b), "\n") {
		if v, ok := strings.CutPrefix(line, "PCI_SLOT_NAME="); ok {
			if slot != "" || len(v) != 12 || v[4] != ':' || v[7] != ':' || v[10] != '.' {
				return ""
			}
			for i, r := range v {
				if i != 4 && i != 7 && i != 10 && !strings.ContainsRune("0123456789abcdef", r) {
					return ""
				}
			}
			slot = v
		}
	}
	return slot
}

func readDRMFiles(proc string, pci string) (drmClient, string) {
	fdDir := filepath.Join(proc, "fd")
	dir, err := os.Open(fdDir)
	if err != nil {
		return drmClient{}, "unavailable"
	}
	defer func() { _ = dir.Close() }()
	entries, err := dir.ReadDir(maxListenerFDs + 1)
	if err != nil || len(entries) > maxListenerFDs {
		return drmClient{}, "incomplete"
	}
	var client drmClient
	count := 0
	for _, e := range entries {
		fd := filepath.Join(fdDir, e.Name())
		target, err := os.Readlink(fd)
		if err != nil {
			return drmClient{}, "incomplete"
		}
		if !strings.HasPrefix(target, "/dev/dri/") {
			continue
		}
		count++
		if count > maxDRMDescriptors {
			return drmClient{}, "incomplete"
		}
		data, err := boundedio.ReadFile(filepath.Join(proc, "fdinfo", e.Name()), maxDRMInfo)
		if err != nil {
			return drmClient{}, "incomplete"
		}
		if after, err := os.Readlink(fd); err != nil || after != target {
			return drmClient{}, "unstable"
		}
		next, ok := parseDRMInfo(data, pci)
		if !ok {
			return drmClient{}, "incomplete"
		}
		if count > 1 {
			if next.key != client.key {
				return drmClient{}, "multiple_clients"
			}
			if !sameDRMSample(&client.reading, &next.reading) {
				return drmClient{}, "unstable"
			}
		}
		client = next
	}
	if count == 0 {
		return drmClient{}, "unavailable"
	}
	client.reading.Descriptors = count
	return client, "observed"
}

func readListenerGTT(proc, root, adapter string, before uint64) (drmClient, string) {
	path := filepath.Join(root, adapter, "device")
	pci := pciSlot(path)
	if pci == "" {
		return drmClient{}, "unavailable"
	}
	client, state := readDRMFiles(proc, pci)
	if state != "observed" {
		return drmClient{}, state
	}
	after, used, ok := readSingleDRMGTTUsed(root)
	if !ok || after != adapter || used != before || pciSlot(path) != pci {
		return drmClient{}, "unstable"
	}
	client.reading.AdapterUsed = &used
	return client, state
}
