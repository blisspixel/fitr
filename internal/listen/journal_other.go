//go:build !linux

package listen

// OllamaServiceLog is available only where systemd's journal is.
func OllamaServiceLog(Endpoint) (ServiceLog, error) { return ServiceLog{}, ErrUnobserved }
