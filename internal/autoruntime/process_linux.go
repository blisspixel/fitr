//go:build linux

package autoruntime

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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
	pid      int
	done     chan struct{}
	waitErr  error
	stopOnce sync.Once
	stopErr  error
}

// startProcess runs cmd.Start and the sole cmd.Wait inside one OS-thread-locked
// goroutine. Holding that OS thread until the child exits avoids Linux
// PR_SET_PDEATHSIG firing prematurely when Go recycles a caller thread (Go
// issue #27505) and eliminates concurrent cmd.Wait races.
func startProcess(cmd *exec.Cmd) (*processGuard, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid:   true,
		Pdeathsig: syscall.SIGTERM,
	}
	started := make(chan error, 1)
	g := &processGuard{
		done: make(chan struct{}),
	}
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := cmd.Start(); err != nil {
			started <- err
			close(g.done)
			return
		}
		g.pid = cmd.Process.Pid
		started <- nil
		g.waitErr = cmd.Wait()
		close(g.done)
	}()
	if err := <-started; err != nil {
		return nil, err
	}
	return g, nil
}

func (g *processGuard) wait() error {
	if g == nil || g.done == nil {
		return errors.New("owned runtime process is not started")
	}
	<-g.done
	return g.waitErr
}

func (g *processGuard) stop() error {
	if g == nil || g.pid <= 0 {
		return nil
	}
	g.stopOnce.Do(func() {
		g.stopErr = g.stopGroup()
	})
	return g.stopErr
}

func (g *processGuard) stopGroup() error {
	// Signal only the dedicated process group fitr launched.
	if err := syscall.Kill(-g.pid, syscall.SIGTERM); !errors.Is(err, syscall.ESRCH) {
		select {
		case <-g.done:
		case <-time.After(2 * time.Second):
		}
		if !g.waitProcessGroupGone(500 * time.Millisecond) {
			if err := g.forceKillGroup(); err != nil {
				return err
			}
		}
	}
	select {
	case <-g.done:
		return nil
	case <-time.After(2 * time.Second):
		return errors.New("owned runtime process did not exit after termination")
	}
}

func (g *processGuard) forceKillGroup() error {
	errKill := syscall.Kill(-g.pid, syscall.SIGKILL)
	if errors.Is(errKill, syscall.ESRCH) {
		return nil
	}
	select {
	case <-g.done:
	case <-time.After(2 * time.Second):
		return errors.New("owned runtime process group did not exit after SIGKILL")
	}
	if !g.waitProcessGroupGone(2 * time.Second) {
		return errors.New("owned runtime process group did not exit after SIGKILL")
	}
	return nil
}

func (g *processGuard) waitProcessGroupGone(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if errors.Is(syscall.Kill(-g.pid, 0), syscall.ESRCH) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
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
		return fmt.Errorf("cannot verify owned loopback listener: %w", err)
	}
	if ownerPID != pid {
		return errors.New("selected loopback listener belongs to another process")
	}
	return verifyOwnedScope(pid, listen.InspectOwnership(endpoint))
}

func verifyOwnedScope(pid int, rep listen.OwnershipReport) error {
	switch {
	case rep.ListenerStatus == listen.StatusNone:
		return errors.New("no listener remained on the selected loopback address")
	case rep.ListenerStatus != listen.StatusObserved || rep.PID <= 0:
		return errors.New("exclusive listener ownership was unobserved on recheck")
	case rep.PID != pid:
		return errors.New("selected loopback listener belongs to another process")
	case rep.BindScope == "wildcard":
		return errors.New("selected listener binds a wildcard address")
	case rep.BindScope != "loopback_only" || rep.LoopbackOnly == nil || !*rep.LoopbackOnly:
		return errors.New("selected listener is not verified as loopback-only")
	}
	return nil
}

func systemEnvironment() ([]string, error) {
	env := []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"}
	if val := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); val != "" {
		env = append(env, "XDG_RUNTIME_DIR="+val)
	}
	return env, nil
}

func runtimeLibraryEnvironment(libRoot string) []string {
	if libRoot == "" {
		return nil
	}
	return []string{"LD_LIBRARY_PATH=" + libRoot}
}

func resolveLibraryRoot(executable string) (string, error) {
	base := filepath.Dir(executable)
	if info, err := os.Lstat(filepath.Join(base, "lib")); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("owned runtime requires a physical lib/ollama tree, not a symbolic link")
	}
	adjacent := filepath.Join(base, "lib", "ollama")
	_, adjErr := os.Lstat(adjacent)
	if adjErr == nil {
		root, err := physicalPath(adjacent, true)
		if err != nil {
			return "", fmt.Errorf("owned runtime requires its physical lib/ollama tree: %w", err)
		}
		return root, nil
	}
	if !errors.Is(adjErr, os.ErrNotExist) {
		return "", fmt.Errorf("owned runtime requires its physical lib/ollama tree: %w", adjErr)
	}
	parent := filepath.Dir(base)
	if parent == base {
		return "", errors.New("owned runtime requires its physical adjacent or sibling ../lib/ollama tree")
	}
	sibling := filepath.Join(parent, "lib", "ollama")
	root, err := physicalPath(sibling, true)
	if err != nil {
		return "", fmt.Errorf("owned runtime requires its physical adjacent or sibling ../lib/ollama tree: %w", err)
	}
	return root, nil
}

func isTopLevelLibrary(name string) bool {
	return isSharedObjectName(name)
}

func isSharedObjectName(name string) bool {
	if strings.HasSuffix(name, ".so") {
		return len(name) > len(".so")
	}
	idx := strings.Index(name, ".so.")
	return idx > 0 && idx+len(".so.") < len(name)
}

func protectDirectory(path string) error {
	return os.Chmod(path, 0o700)
}
