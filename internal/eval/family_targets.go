package eval

import "fmt"

const (
	// MinFamiliesForNeedRate is the minimum number of independent scenario
	// families required before a pooled rate can establish a broader need.
	MinFamiliesForNeedRate = 2

	// MinFamiliesForPairedSignTest is the minimum number of discordant family
	// directions required for the two-sided exact sign test (2^(1-n) < 0.05).
	MinFamiliesForPairedSignTest = 6
)

// NeedFamilyCounts returns the number of distinct declared scenario families
// per need across the shipped generated check battery.
func NeedFamilyCounts() map[string]int {
	specs, err := loadChecks()
	if err != nil {
		return nil
	}
	byNeed := make(map[string]map[string]bool)
	for _, spec := range specs {
		if byNeed[spec.Need] == nil {
			byNeed[spec.Need] = make(map[string]bool)
		}
		family := spec.Family
		if family == "" {
			family = spec.ID
		}
		byNeed[spec.Need][family] = true
	}
	counts := make(map[string]int, len(byNeed))
	for need, fams := range byNeed {
		counts[need] = len(fams)
	}
	return counts
}

// NeedFamilyCeilingNotice returns a pre-inference explanation when the shipped
// or planned family count for a need cannot establish a rate floor (<2 families)
// or cannot separate two models under the exact family-level sign test (<6 families).
func NeedFamilyCeilingNotice(need string, families int) string {
	switch {
	case families <= 0:
		return ""
	case families < MinFamiliesForNeedRate:
		return fmt.Sprintf("family ceiling: %s has %d declared family (needs >=%d to establish a need-level rate floor and >=%d for a paired sign test); rate requirements stay unresolved/inconclusive regardless of -k",
			need, families, MinFamiliesForNeedRate, MinFamiliesForPairedSignTest)
	case families < MinFamiliesForPairedSignTest:
		return fmt.Sprintf("family ceiling: %s has %d declared families (paired family sign test needs >=%d discordant directions for p < 0.05); two models cannot separate on this need regardless of -k",
			need, families, MinFamiliesForPairedSignTest)
	default:
		return ""
	}
}
