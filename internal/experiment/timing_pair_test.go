package experiment

import (
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/device"
)

func TestTimingRequiresOneConsistentDraftPair(t *testing.T) {
	target := "sha256:" + strings.Repeat("a", 64)
	s := TimingSource{LaunchSource: device.ConfigSourceLlamaStartup, Speculation: "draft-simple", DraftBytes: 123, DraftSHA256: "sha256:" + strings.Repeat("b", 64)}
	s.PairSHA256 = device.SpeculativePairDigest(s.Speculation, target, s.DraftSHA256, s.DraftBytes)
	if !s.validPair(target) || s.validPair("sha256:"+strings.Repeat("c", 64)) {
		t.Fatal("target binding mismatch")
	}
	for i, change := range []func(*TimingSource){
		func(p *TimingSource) { p.PairSHA256 = "" },
		func(p *TimingSource) { p.DraftBytes++ },
		func(p *TimingSource) { p.DraftSHA256 = "" },
		func(p *TimingSource) { p.Speculation = "draft-mtp" },
		func(p *TimingSource) { p.LaunchSource = "unobserved" },
	} {
		p := s
		change(&p)
		if p.validPair(target) {
			t.Fatalf("invalid pair %d", i)
		}
	}
}
