//go:build !linux && !windows

package listen

// ListeningPID, ListenerEnviron, and OpenLogs have no proven read-only mechanism on
// this OS. Callers record unobserved rather than guessing from a process
// name or from a log path fitr was not shown.
func ListeningPID(Endpoint) (int, error) { return 0, ErrUnobserved }

func ListenerEnviron(Endpoint) (map[string]string, error) { return nil, ErrUnobserved }

func ListenerCmdline(Endpoint) ([]string, error) { return nil, ErrUnobserved }

func OpenLogs(int) ([]string, error) { return nil, ErrUnobserved }

func inspectOwnershipOS(Endpoint) OwnershipInput {
	return OwnershipInput{ListenerStatus: StatusUnobserved}
}
