package device

import "testing"

func TestBuildExpectationRequiresRelevantSource(t *testing.T) {
	for _, tc := range []struct {
		expected      ExpectedBuild
		build, system string
	}{
		{ExpectedBuild{SystemInfoAbsent: []string{"Metal"}}, "b12774", ""},
		{ExpectedBuild{SystemInfoContains: []string{"Vulkan"}}, "b12774", ""},
		{ExpectedBuild{Commit: "171527522"}, "", "Vulkan"},
	} {
		if got := CheckBuildExpectation(tc.expected, tc.build, tc.system); got.State != "unobserved" {
			t.Errorf("missing source became %s", got.State)
		}
	}
}
