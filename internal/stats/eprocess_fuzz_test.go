package stats

import (
	"bytes"
	"encoding/json"
	"testing"
)

func seedSequentialReplayFuzz(f *testing.F) {
	f.Helper()
	sched, err := SealSequentialSchedule(SequentialScheduleInput{
		MaxRounds:     3,
		ProfileDigest: "sha256:fuzz-prof",
		PolicyDigest:  "sha256:fuzz-pol",
		Needs: []NeedDesign{{
			Need: "coding",
			Gate: "3/4",
			Families: []FamilyDesign{
				{Family: "fam1", TaskIDs: []string{"t1", "t2"}},
				{Family: "fam2", TaskIDs: []string{"t3"}},
			},
		}},
		SeedSource:   SeedSourceCSPRNG,
		SelectorSeed: [32]byte{1, 2, 3, 4},
	})
	if err != nil {
		return
	}
	ctrl, err := NewFiltrationController(sched)
	if err != nil {
		return
	}
	entries, round, ok, err := ctrl.NextRound("coding")
	if err != nil || !ok {
		return
	}
	obs := make([]SequentialObservation, len(entries))
	for i, e := range entries {
		obs[i] = SequentialObservation{
			ScheduleIndex: e.ScheduleIndex, Round: round, Need: e.Need,
			Family: e.Family, TaskID: e.TaskID, InstanceSeed: e.InstanceSeed, Outcome: OutcomePass,
		}
	}
	if _, err := ctrl.RecordRound("coding", round, obs); err != nil {
		return
	}
	comp, err := ctrl.Complete()
	if err != nil {
		return
	}
	sRaw, err1 := json.Marshal(sched)
	cRaw, err2 := json.Marshal(comp)
	if err1 == nil && err2 == nil {
		f.Add(sRaw, cRaw)
	}
	seedGuardedFlagFuzz(f)
}

func seedGuardedFlagFuzz(f *testing.F) {
	f.Helper()
	sched, err := SealSequentialSchedule(SequentialScheduleInput{
		MaxRounds:     12,
		ProfileDigest: "sha256:fuzz-prof-guard",
		PolicyDigest:  "sha256:fuzz-pol-guard",
		Needs: []NeedDesign{{
			Need:             "coding",
			Gate:             "3/4",
			FamilyGuardFloor: "3/4",
			Families: []FamilyDesign{
				{Family: "fam1", TaskIDs: []string{"t1", "t2", "t3", "t4"}},
				{Family: "fam2", TaskIDs: []string{"t5"}},
			},
		}},
		SeedSource:   SeedSourceCSPRNG,
		SelectorSeed: [32]byte{9, 8, 7, 6},
	})
	if err != nil {
		return
	}
	ctrl, err := NewFiltrationController(sched)
	if err != nil {
		return
	}
	for {
		entries, round, ok, err := ctrl.NextRound("coding")
		if err != nil || !ok {
			break
		}
		obs := make([]SequentialObservation, len(entries))
		for i, e := range entries {
			outcome := OutcomePass
			if e.Family == "fam2" {
				outcome = OutcomeFail
			}
			obs[i] = SequentialObservation{
				ScheduleIndex: e.ScheduleIndex, Round: round, Need: e.Need,
				Family: e.Family, TaskID: e.TaskID, InstanceSeed: e.InstanceSeed, Outcome: outcome,
			}
		}
		if _, err := ctrl.RecordRound("coding", round, obs); err != nil {
			return
		}
	}
	comp, err := ctrl.Complete()
	if err != nil {
		return
	}
	sRaw, err1 := json.Marshal(sched)
	cRaw, err2 := json.Marshal(comp)
	if err1 == nil && err2 == nil {
		f.Add(sRaw, cRaw)
	}
}

func FuzzVerifySequentialReplay(f *testing.F) {
	seedSequentialReplayFuzz(f)
	f.Fuzz(func(t *testing.T, schedJSON, compJSON []byte) {
		if len(schedJSON) > 65536 || len(compJSON) > 65536 {
			return
		}
		if _, err := ParseStrictRat(string(schedJSON)); err == nil {
			_, _ = ParseGateRat(string(bytes.TrimSpace(schedJSON)))
		}
		s, err1 := DecodeSequentialScheduleJSON(schedJSON)
		c, err2 := DecodeSequentialCompletionJSON(compJSON)
		if err1 == nil && err2 == nil {
			_ = VerifySequentialReplay(s, c)
		}
	})
}
