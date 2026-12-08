//go:build linux

package autoruntime

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/blisspixel/fitr/internal/listen"
)

func supported() error { return nil }

func openLockedRead(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, errors.New("owned runtime executable must be a regular file")
	}
	return f, nil
}

type processGuard struct {
	pid  int
	done chan struct{}
}

func startProcess(cmd *exec.Cmd) (*processGuard, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid:   true,
		Pdeathsig: syscall.SIGTERM,
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	g := &processGuard{
		pid:  cmd.Process.Pid,
		done: make(chan struct{}),
	}
	go func() {
		_ = cmd.Wait()
		close(g.done)
	}()
	return g, nil
}

func (g *processGuard) stop() error {
	if g == nil || g.pid <= 0 {
		return nil
	}
	// Signal only the dedicated process group fitr launched.
	errTerm := syscall.Kill(-g.pid, syscall.SIGTERM)
	if errors.Is(errTerm, syscall.ESRCH) {
		return nil
	}
	select {
	case <-g.done:
		return nil
	case <-time.After(2 * time.Second):
	}
	errKill := syscall.Kill(-g.pid, syscall.SIGKILL)
	if errors.Is(errKill, syscall.ESRCH) {
		return nil
	}
	select {
	case <-g.done:
		return nil
	case <-time.After(2 * time.Second):
		return errors.New("owned runtime process group did not exit after SIGKILL")
	}
}

func (g *processGuard) alive() error {
	if g == nil || g.pid <= 0 {
		return errors.New("owned runtime process is not started")
	}
	select {
	case <-g.done:
		return errors.New("owned runtime process has exited")
	default:
		return nil
	}
}

// listenerOwned is the fail-closed check for a Linux runtime fitr launched. It
// accepts only a loopback-only socket owned exclusively by pid via
// internal/listen. Any wildcard, non-loopback, missing, or shared listener
// fails closed.
func listenerOwned(pid, port int) error {
	if pid <= 0 || port < 1 || port > 65535 {
		return errors.New("invalid owned listener pid or port")
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d", port)
	ep, err := listen.ParseEndpoint(endpoint)
	if err != nil {
		return err
	}
	ownerPID, err := listen.ListeningPID(ep)
	if err != nil {
		return fmt.Errorf("owned loopback listener is not present: %w", err)
	}
	if ownerPID != pid {
		return errors.New("selected loopback listener belongs to another process")
	}
	rep := listen.InspectOwnership(endpoint)
	if rep.PID != pid || rep.BindScope != "loopback_only" || rep.LoopbackOnly == nil || !*rep.LoopbackOnly {
		return errors.New("selected loopback listener belongs to another process or a wildcard address")
	}
	return nil
}

func systemEnvironment() ([]string, error) {
	env := []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"}
	for _, key := range []string{"HOME", "XDG_RUNTIME_DIR", "LD_LIBRARY_PATH"} {
		if val := strings.TrimSpace(os.Getenv(key)); val != "" {
			env = append(env, key+"="+val)
		}
	}
	return env, nil
}

func protectDirectory(path string) error {
	return os.Chmod(path, 0o700)
}
