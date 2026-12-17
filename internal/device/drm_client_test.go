package device

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Reduced Linux 7.0.0-44 amdgpu fdinfo. Slot and identifier substituted.
const nativeFDInfo = "drm-driver:\tamdgpu\ndrm-client-id:\t17001\ndrm-pdev:\t0000:01:00.0\n" +
	"drm-total-gtt:\t96128976 KiB\ndrm-shared-gtt:\t0\ndrm-resident-gtt:\t96128964 KiB\ndrm-memory-gtt: \t96128964 KiB\n"

func TestDRMClientSourceAndUnits(t *testing.T) {
	const slot = "0000:01:00.0"
	c, ok := parseDRMInfo([]byte(nativeFDInfo), slot)
	if !ok || *c.reading.Resident != 98436059136 || *c.reading.Total != 98436071424 || c.reading.Shared == nil || *c.reading.Shared != 0 {
		t.Fatal("native binary units or measured zero lost")
	}
	short := "drm-driver: amdgpu\ndrm-client-id: 9\ndrm-pdev: " + slot + "\ndrm-resident-gtt: 2 MiB\n"
	c, ok = parseDRMInfo([]byte(short), slot)
	if !ok || *c.reading.Resident != 2<<20 || c.reading.Total != nil || c.reading.Shared != nil {
		t.Fatal("missing counters became zero")
	}
	for _, in := range []string{
		"", strings.TrimSuffix(nativeFDInfo, "\n"), nativeFDInfo + "drm-total-gtt: 4\n", short + "drm-memory-gtt: 2\n",
		strings.Replace(short, "2 MiB", "-1 KiB", 1), strings.Replace(short, "2 MiB", "2 MB", 1),
		strings.Replace(short, "2 MiB", "18446744073709551615 KiB", 1), strings.Replace(short, "2 MiB", "", 1),
		strings.Replace(short, "2 MiB", "2 KiB extra", 1), short + "drm-shared-gtt: x\n", short + "drm-shared-gtt: 3\ndrm-total-gtt: 2\n",
		strings.Replace(short, "resident", "memory", 1), strings.Replace(short, "amdgpu", "other", 1),
		strings.Replace(short, "client-id", "not-id", 1), strings.Replace(short, slot, "0000:02:00.0", 1),
		strings.Repeat("x", maxDRMInfo) + "\n" + short,
	} {
		if _, ok := parseDRMInfo([]byte(in), slot); ok {
			t.Fatal("invalid fdinfo accepted")
		}
	}
}

func TestDRMSeriesBindsOneClient(t *testing.T) {
	key := drmKey{"0000:01:00.0", 17001}
	var tick uint64
	src := FootprintSampleSources{
		ReadStatus:          func() (ProcStatusRSS, error) { return ProcStatusRSS{RSSAnonBytes: 100}, nil },
		ReadGTTUsed:         func() (string, uint64, bool) { return "card1", 1000 + tick, true },
		ReadProcessIdentity: func() (string, bool) { return "private", true },
		readClientGTT: func(_ string, adapter uint64) (drmClient, string) {
			resident := []uint64{0, 500, 100}[tick]
			return drmClient{key, DRMGTTSample{Descriptors: 2, AdapterUsed: &adapter, Resident: &resident}}, "observed"
		},
	}
	s := NewProcessFootprintSampler(time.Second, src)
	s.SampleOnce()
	tick++
	s.SampleOnce()
	tick++
	fp := s.Stop()
	c := fp.ClientGTT
	if !fp.ValidClientGTT() || fp.CanSatisfyExactContextResidentClaim(true) || fp.FootprintBytes != 102 || c.Paired != 3 ||
		*c.First.Resident != 0 || *c.Peak.Resident != 500 || *c.Peak.AdapterUsed != 1001 || *c.Last.Resident != 100 {
		t.Fatalf("client charge lost or added to footprint: %+v", fp)
	}
	raw, err := json.Marshal(fp)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"17001", "0000:01:00.0", "private", "fdinfo"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("private identifier escaped")
		}
	}
	var back ProcessFootprintReceipt
	if json.Unmarshal(raw, &back) != nil || !back.ValidClientGTT() {
		t.Fatal("client evidence did not round trip")
	}
	for _, change := range []func(*DRMClientGTT){
		func(v *DRMClientGTT) { v.Paired-- }, func(v *DRMClientGTT) { v.Peak = v.First },
		func(v *DRMClientGTT) { v.Last = nil }, func(v *DRMClientGTT) { v.State = "unknown" },
		func(v *DRMClientGTT) { v.State = "incomplete" }, func(v *DRMClientGTT) { v.First = &DRMGTTSample{Descriptors: 1} },
	} {
		bad := *c
		change(&bad)
		fp.ClientGTT = &bad
		if fp.ValidClientGTT() {
			t.Fatalf("accepted inconsistent client summary: %+v", bad)
		}
	}
	fp.ClientGTT = nil
	if !fp.ValidClientGTT() {
		t.Fatal("historical receipt lost")
	}
	s = NewProcessFootprintSampler(time.Second, src)
	s.SampleOnce()
	key.id++
	fp = s.Stop()
	if fp.ClientGTT.State != "client_changed" || fp.ClientGTT.Peak != nil || !fp.ValidClientGTT() {
		t.Fatal("merged different client lifetimes")
	}
}

func TestDRMSeriesRejectsImpossibleShortHistories(t *testing.T) {
	v := func(n uint64) *DRMGTTSample { return &DRMGTTSample{Descriptors: 1, Resident: &n, AdapterUsed: &n} }
	c := &DRMClientGTT{State: "observed", Paired: 1, First: v(1), Peak: v(1), Last: v(1)}
	fp := BuildProcessFootprintReceiptObserved(ProcessFootprintObservation{Samples: 1, AlignedSamples: 1, Adapter: "card0", GTTBaselineObserved: true, GTTPeakObserved: true, GTTPeak: 2})
	fp.ClientGTT = c
	if !fp.ValidClientGTT() {
		t.Fatal("one sample rejected")
	}
	c.Last = v(0)
	if fp.ValidClientGTT() {
		t.Fatal("first and last differ for one sample")
	}
	fp.Samples, fp.AlignedSamples, c.Paired = 2, 2, 2
	c.Peak = v(2)
	if fp.ValidClientGTT() {
		t.Fatal("third value in two samples")
	}
	c.Last = v(2)
	if !fp.ValidClientGTT() {
		t.Fatal("last sample was peak")
	}
	c.Last.Descriptors = 0
	if fp.ValidClientGTT() {
		t.Fatal("invalid descriptor count")
	}
}
