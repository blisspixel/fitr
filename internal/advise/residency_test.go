package advise

import (
	"bytes"
	"strings"
	"testing"
)

func TestProjectResidencyStates(t *testing.T) {
	pool := int64(188_978_561_024)
	// Exceeds pool -> paged with exact shortfall.
	paged := ProjectResidency(266_287_972_352, &pool, nil)
	if paged.State != ResidencyPaged || paged.ShortfallBytes == nil || *paged.ShortfallBytes != 77_309_411_328 {
		t.Fatalf("paged projection = %+v, want shortfall 77309411328", paged)
	}
	if !strings.Contains(paged.Consequence, "storage bandwidth") {
		t.Fatalf("missing storage bandwidth consequence: %q", paged.Consequence)
	}

	// Within pool -> resident.
	res := ProjectResidency(109<<30, &pool, nil)
	if res.State != ResidencyResident || res.ShortfallBytes != nil {
		t.Fatalf("resident projection = %+v", res)
	}

	// Missing pool -> unknown.
	unk := ProjectResidency(109<<30, nil, nil)
	if unk.State != ResidencyUnknown {
		t.Fatalf("unknown projection = %+v", unk)
	}
}

func TestClassifyPhasePagingAndProcParsers(t *testing.T) {
	statBefore := []byte("4242 (llama-server) S 1 4242 4242 0 -1 4194304 100 0 5 0 10 2 0 0 20 0 1 0 12345")
	statAfter := []byte("4242 (llama-server) S 1 4242 4242 0 -1 4194304 100 0 5000 0 10 2 0 0 20 0 1 0 12345")
	majBefore, ok1 := ParseProcStatMajFlt(statBefore)
	majAfter, ok2 := ParseProcStatMajFlt(statAfter)
	if !ok1 || !ok2 || majBefore != 5 || majAfter != 5000 {
		t.Fatalf("majflt parse failed: before=(%d,%v) after=(%d,%v)", majBefore, ok1, majAfter, ok2)
	}

	ioAfter, ok := ParseProcIOBytes([]byte("rchar: 100\nread_bytes: 40000000000\n"))
	if !ok || ioAfter != 40_000_000_000 {
		t.Fatalf("read_bytes parse = (%d,%v)", ioAfter, ok)
	}

	paged := ClassifyPhasePaging(
		ProcPagingCounters{MajFlt: majBefore, ReadBytes: 0},
		ProcPagingCounters{MajFlt: majAfter, ReadBytes: ioAfter},
		150_000_000_000, 0.10,
	)
	if paged.State != ResidencyPaged || !strings.Contains(paged.Reason, "paging") {
		t.Fatalf("expected paged phase, got %+v", paged)
	}

	clean := ClassifyPhasePaging(
		ProcPagingCounters{MajFlt: 5, ReadBytes: 1024},
		ProcPagingCounters{MajFlt: 5, ReadBytes: 1024},
		150_000_000_000, 0.10,
	)
	if clean.State != ResidencyResident {
		t.Fatalf("zero deltas must stay resident, got %+v", clean)
	}
}

func TestEvaluatePopulatesResidencyCliffAndResident(t *testing.T) {
	paged := Evaluate(Input{
		Model:    "oversize-248g",
		WeightsB: 248 << 30,
		HaveGB:   176,
	})
	if paged.Residency == nil || paged.Residency.State != ResidencyPaged {
		t.Fatalf("expected Residency=paged, got %+v", paged.Residency)
	}
	foundGap := false
	for _, g := range paged.Gaps {
		if strings.Contains(g, "residency=paged") {
			foundGap = true
		}
	}
	if !foundGap {
		t.Fatalf("expected residency=paged gap, got %v", paged.Gaps)
	}

	resident := Evaluate(Input{
		Model:    "fits-16g",
		WeightsB: 16 << 30,
		HaveGB:   64,
	})
	if resident.Residency == nil || resident.Residency.State != ResidencyResident {
		t.Fatalf("expected Residency=resident, got %+v", resident.Residency)
	}
}

func TestEvaluateDoesNotCopyGPUFreeGBIntoHostAvailableBytesAndWritesPagedCliff(t *testing.T) {
	rep := Evaluate(Input{
		Model:    "oversize-248g",
		WeightsB: 248 << 30,
		HaveGB:   176,
		HaveSrc:  "nvidia-smi",
		FreeGB:   120, // GPU free memory, NOT host available memory
	})
	if rep.Residency == nil {
		t.Fatal("expected Residency projection")
	}
	if rep.Residency.HostAvailableBytes != nil {
		t.Fatalf("GPU FreeGB was copied into Residency.HostAvailableBytes = %d, want nil", *rep.Residency.HostAvailableBytes)
	}
	var buf bytes.Buffer
	Write(&buf, rep)
	text := buf.String()
	if !strings.Contains(text, "residency") || !strings.Contains(text, "72.0 GiB") || !strings.Contains(text, "77309411328") {
		t.Fatalf("advise text output omitted paged residency cliff and shortfall:\n%s", text)
	}

	hostAvail := int64(32 << 30)
	withHost := Evaluate(Input{
		Model:              "oversize-248g",
		WeightsB:           248 << 30,
		HaveGB:             176,
		HostAvailableBytes: &hostAvail,
	})
	if withHost.Residency == nil || withHost.Residency.HostAvailableBytes == nil || *withHost.Residency.HostAvailableBytes != hostAvail {
		t.Fatalf("explicit HostAvailableBytes was not preserved: %+v", withHost.Residency)
	}
}
