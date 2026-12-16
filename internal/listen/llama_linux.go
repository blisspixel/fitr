package listen

import (
	"os"
	"path/filepath"
	"strconv"
)

// LlamaListener binds the loopback listener, executable name and process
// instance. Both identifiers are transient and must stay out of receipts.
func LlamaListener(ep Endpoint) (int, uint64, error) {
	pid, err := ListeningPID(ep)
	if err != nil {
		return 0, 0, err
	}
	ticks, err := ProcessStartTicks(pid)
	if err != nil {
		return 0, 0, err
	}
	exe, err := os.Readlink(filepath.Join(procRoot, strconv.Itoa(pid), "exe"))
	if err != nil || filepath.Base(exe) != "llama-server" {
		return 0, 0, ErrUnobserved
	}
	return pid, ticks, nil
}
