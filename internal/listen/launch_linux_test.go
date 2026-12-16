package listen

import (
	"slices"
	"testing"
)

func TestCommandLineKeepsEmptyArguments(t *testing.T) {
	got := parseProcCmdline([]byte("llama-server\x00-c\x00\x00unrelated\x00"))
	if !slices.Equal(got, []string{"llama-server", "-c", "", "unrelated"}) {
		t.Fatalf("empty argument lost: %q", got)
	}
}
