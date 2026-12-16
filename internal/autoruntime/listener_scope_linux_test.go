package autoruntime

import (
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/listen"
)

func TestListenerScopeDoesNotInventOwnershipChange(t *testing.T) {
	cases := []struct {
		report listen.OwnershipReport
		want   string
	}{
		{listen.OwnershipReport{ListenerStatus: listen.StatusUnobserved}, "unobserved"},
		{listen.OwnershipReport{ListenerStatus: listen.StatusNone}, "no listener"},
		{listen.OwnershipReport{ListenerStatus: listen.StatusObserved, PID: 9}, "another process"},
		{listen.OwnershipReport{ListenerStatus: listen.StatusObserved, PID: 10, BindScope: "wildcard", LoopbackOnly: new(false)}, "wildcard"},
	}
	for _, c := range cases {
		err := verifyOwnedScope(10, c.report)
		if err == nil || !strings.Contains(err.Error(), c.want) || (c.want != "another process" && strings.Contains(err.Error(), "another process")) {
			t.Errorf("want %s, got %v", c.want, err)
		}
	}
}
