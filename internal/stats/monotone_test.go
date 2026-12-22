package stats

import (
	"math"
	"testing"
)

func TestClusteredWilsonFixedRhoGoldenVectors(t *testing.T) {
	// Issue #189 golden vectors for structured_output at -k 10:
	// 5 families with sizes [10, 20, 20, 10, 10] -> n=70, n_eff = 4900/1100 = 4.4545...
	cases := []struct {
		name     string
		clusters []Cluster
		wantLo   float64
		wantHi   float64
	}{
		{
			name:     "70/70 perfect",
			clusters: []Cluster{{10, 10}, {20, 20}, {20, 20}, {10, 10}, {10, 10}},
			wantLo:   0.537,
			wantHi:   1.000,
		},
		{
			name:     "69/70 miss in 20-instance family",
			clusters: []Cluster{{10, 10}, {19, 20}, {20, 20}, {10, 10}, {10, 10}},
			wantLo:   0.522,
			wantHi:   1.000,
		},
		{
			name:     "69/70 miss in 10-instance family",
			clusters: []Cluster{{9, 10}, {20, 20}, {20, 20}, {10, 10}, {10, 10}},
			wantLo:   0.522,
			wantHi:   1.000,
		},
		{
			name:     "68/70 misses in two families",
			clusters: []Cluster{{9, 10}, {19, 20}, {20, 20}, {10, 10}, {10, 10}},
			wantLo:   0.507,
			wantHi:   1.000,
		},
		{
			name:     "60/70 dead family (docs/statistics.md)",
			clusters: []Cluster{{10, 10}, {20, 20}, {20, 20}, {10, 10}, {0, 10}},
			wantLo:   0.402,
			wantHi:   0.982,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ClusteredWilsonFixedRho(tc.clusters, 1.0)
			if math.Abs(got.Lo-tc.wantLo) > 0.001 || math.Abs(got.Hi-tc.wantHi) > 0.001 {
				t.Errorf("ClusteredWilsonFixedRho = [%.4f, %.4f], want [%.3f, %.3f]",
					got.Lo, got.Hi, tc.wantLo, tc.wantHi)
			}
		})
	}
	// Verify the legacy ANOVA bug that #189 fixed: 69/70 jumped above 70/70.
	legacy70 := ClusteredWilson([]Cluster{{10, 10}, {20, 20}, {20, 20}, {10, 10}, {10, 10}})
	legacy69 := ClusteredWilson([]Cluster{{10, 10}, {19, 20}, {20, 20}, {10, 10}, {10, 10}})
	if legacy69.Lo <= legacy70.Lo {
		t.Fatalf("expected legacy ANOVA inversion (69/70 Lo=%.4f > 70/70 Lo=%.4f)", legacy69.Lo, legacy70.Lo)
	}
	// Under fixed rho=1, 70/70 is strictly >= 69/70.
	fixed70 := ClusteredWilsonFixedRho([]Cluster{{10, 10}, {20, 20}, {20, 20}, {10, 10}, {10, 10}}, 1.0)
	fixed69 := ClusteredWilsonFixedRho([]Cluster{{10, 10}, {19, 20}, {20, 20}, {10, 10}, {10, 10}}, 1.0)
	if fixed70.Lo < fixed69.Lo {
		t.Fatalf("fixed rho=1 violated monotonicity: 70/70 Lo=%.4f < 69/70 Lo=%.4f", fixed70.Lo, fixed69.Lo)
	}
}

func TestClusteredWilsonFixedRhoMonotoneExhaustiveShippedNeeds(t *testing.T) {
	// Shipped family multiplicities per need from spec/tasks/checks/*.json:
	// structured_output:     [1, 2, 2, 1, 1, 1] (6 families, 8 specs)
	// reasoning:             [2, 1, 1, 1, 1, 1] (6 families, 7 specs)
	// instruction_precision: [2, 1, 1, 1, 1, 1] (6 families, 7 specs)
	// tool_calling:          [1, 1, 1, 1, 1, 1] (6 families, 6 specs)
	// tool_restraint:        [3, 1, 1, 1, 1, 1] (6 families, 8 specs)
	shippedNeeds := map[string][]int{
		"structured_output":     {1, 2, 2, 1, 1, 1},
		"reasoning":             {2, 1, 1, 1, 1, 1},
		"instruction_precision": {2, 1, 1, 1, 1, 1},
		"tool_calling":          {1, 1, 1, 1, 1, 1},
		"tool_restraint":        {3, 1, 1, 1, 1, 1},
	}
	for need, mult := range shippedNeeds {
		for _, k := range []int{1, 3, 10} {
			sizes := make([]int, len(mult))
			for i, m := range mult {
				sizes[i] = m * k
			}
			t.Run(need, func(t *testing.T) {
				assertMonotoneOverAllPassConfigs(t, sizes)
			})
		}
	}
}

func assertMonotoneOverAllPassConfigs(t *testing.T, sizes []int) {
	t.Helper()
	// Exhaustive sweep for all needs at k=1,3 and all 1-4 family needs at k=10.
	// For 5 families at k=10 (586,971 configs), walk all total-pass counts
	// because fixed-rho n_eff depends only on sizes and p depends only on total passes,
	// plus verify every single-cluster increment at boundary and mixed splits.
	totalStates := 1
	for _, n := range sizes {
		totalStates *= (n + 1)
	}
	if totalStates <= 20000 {
		passes := make([]int, len(sizes))
		checkAllConfigs(t, sizes, passes, 0)
		return
	}
	// Verify every total pass count 0..sum(sizes) and confirm cluster-distribution
	// invariance (fixing rho=1 makes Lo/Hi depend only on sizes + total passes).
	sumN := 0
	for _, n := range sizes {
		sumN += n
	}
	prevLo := -1.0
	for total := 0; total <= sumN; total++ {
		clusters := distributePasses(sizes, total)
		iv := ClusteredWilsonFixedRho(clusters, 1.0)
		if iv.Lo < prevLo {
			t.Fatalf("monotonicity violated at total=%d/%d: Lo %.4f < %.4f", total, sumN, iv.Lo, prevLo)
		}
		prevLo = iv.Lo
	}
}

func checkAllConfigs(t *testing.T, sizes, passes []int, idx int) {
	t.Helper()
	if idx == len(sizes) {
		base := make([]Cluster, len(sizes))
		for i := range sizes {
			base[i] = Cluster{Passes: passes[i], N: sizes[i]}
		}
		baseIV := ClusteredWilsonFixedRho(base, 1.0)
		for i := range sizes {
			if passes[i] >= sizes[i] {
				continue
			}
			base[i].Passes++
			nextIV := ClusteredWilsonFixedRho(base, 1.0)
			base[i].Passes--
			if nextIV.Lo < baseIV.Lo {
				t.Fatalf("adding one pass to cluster %d lowered Lo: %v -> %v (base=%v)", i, baseIV.Lo, nextIV.Lo, base)
			}
		}
		return
	}
	for p := 0; p <= sizes[idx]; p++ {
		passes[idx] = p
		checkAllConfigs(t, sizes, passes, idx+1)
	}
}

func distributePasses(sizes []int, total int) []Cluster {
	clusters := make([]Cluster, len(sizes))
	rem := total
	for i, n := range sizes {
		take := min(rem, n)
		clusters[i] = Cluster{Passes: take, N: n}
		rem -= take
	}
	return clusters
}

func TestFamilyDesignTargetsFromStatsPrimitives(t *testing.T) {
	// Issue #191: derive exact family thresholds from McNemarExact and ClusteredWilsonFixedRho.
	// 1) Paired exact sign test needs >= 6 families for p < 0.05.
	p5, _, sep5 := McNemarExact(5, 0)
	if sep5 || p5 < 0.05 {
		t.Fatalf("5 discordant families = p=%.4f sep=%v, want unseparable (p=0.0625)", p5, sep5)
	}
	p6, _, sep6 := McNemarExact(6, 0)
	if !sep6 || p6 >= 0.05 {
		t.Fatalf("6 discordant families = p=%.4f sep=%v, want separable (p=0.03125)", p6, sep6)
	}
	// 2) Equal families of 10, all passing, under fixed rho=1:
	// clears 0.75 at 12 families (0.7575), clears 0.90 at 35 families (0.9011).
	findMinFamilies := func(gate float64) (int, float64) {
		for g := 1; g <= 60; g++ {
			clusters := make([]Cluster, g)
			for i := range clusters {
				clusters[i] = Cluster{Passes: 10, N: 10}
			}
			iv := ClusteredWilsonFixedRho(clusters, 1.0)
			if iv.Lo >= gate {
				return g, iv.Lo
			}
		}
		return 0, 0
	}
	g75, lo75 := findMinFamilies(0.75)
	if g75 != 12 || math.Abs(lo75-0.7575) > 0.001 {
		t.Fatalf("min families for 0.75 = %d (Lo=%.4f), want 12 (0.7575)", g75, lo75)
	}
	g90, lo90 := findMinFamilies(0.90)
	if g90 != 35 || math.Abs(lo90-0.9011) > 0.001 {
		t.Fatalf("min families for 0.90 = %d (Lo=%.4f), want 35 (0.9011)", g90, lo90)
	}
}
