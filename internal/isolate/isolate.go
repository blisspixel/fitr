// Package isolate runs a generated verifier inside bubblewrap on Linux.
// The sandbox has no network and no view of the user's home directory.
// Other operating systems stay unavailable rather than executing on the host.
package isolate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	cpuSeconds        = 60
	addressSpaceBytes = 4 << 30
	processCeiling    = 8192
	fileCeiling       = 128
	probeTimeout      = 15 * time.Second
)

// Status is whether a verifier can run inside the sandbox. Reason is the
// enablement step when it cannot. It is not a quality score.
// Interpreter is the absolute path the probe ran. It is set only when
// Available is true, and the battery must launch that path rather than
// searching PATH for the name "python". A machine with /usr/bin/python3 and
// no python command used to pass this probe and then abort after speed and
// memory had already been measured.
type Status struct {
	Available   bool
	Reason      string
	Interpreter string
}

// Probe checks a task-local import with the same launcher as the verifier. A missing tool or a
// kernel that refuses the namespace is unavailable, not a failed model.
// The result is cached for the process: a run, a doctor check, and the
// inventory screen ask the same question.
func Probe() Status {
	probeOnce.Do(func() { probeResult = probe() })
	return probeResult
}

var (
	probeOnce   sync.Once
	probeResult Status
)

func probe() Status {
	if runtime.GOOS != "linux" {
		return Status{Reason: "isolated execution needs bubblewrap on Linux"}
	}
	if _, err := exec.LookPath("bwrap"); err != nil {
		return Status{Reason: "isolated execution is unavailable: bubblewrap (bwrap) is not installed"}
	}
	if _, err := os.Stat("/usr/bin/prlimit"); err != nil {
		return Status{Reason: "isolated execution is unavailable: /usr/bin/prlimit is not installed"}
	}
	python, err := probePython()
	if err != nil {
		return Status{Reason: "isolated execution is unavailable: " + err.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "fitr-isolate-")
	if err != nil {
		return Status{Reason: "isolated execution could not create the probe directory"}
	}
	defer os.RemoveAll(dir)
	for name, body := range map[string]string{"check.py": "from fitr_probe import value\nprint(value)\n", "fitr_probe.py": "value = 1\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			return Status{Reason: "isolated execution could not prepare the import probe"}
		}
	}
	cmd, err := TaskCommand(ctx, dir, python, []string{"check.py"})
	if err != nil {
		return Status{Reason: "isolated execution is unavailable: " + err.Error()}
	}
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "1" {
		detail := strings.TrimSpace(string(out))
		if detail == "" && err != nil {
			detail = err.Error()
		}
		return Status{Reason: "isolated execution is unavailable: bubblewrap did not run the probe (" + detail + ")"}
	}
	return Status{
		Available:   true,
		Interpreter: python,
		Reason:      "bubblewrap can run generated verifiers without the user's home directory or network",
	}
}

func probePython() (string, error) {
	found, err := firstExisting("/usr/bin/python3", "/usr/bin/python")
	if err != nil {
		return "", errors.New("/usr/bin/python3 is not installed")
	}
	return found, nil
}

// firstExisting returns the first path that is present. The error names the
// first candidate so a caller can report the interpreter it required. An
// empty list is a programmer error, not a missing install.
func firstExisting(paths ...string) (string, error) {
	if len(paths) == 0 {
		return "", errors.New("no interpreter path was checked")
	}
	for _, candidate := range paths {
		if candidate == "" {
			continue
		}
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%s is not installed", paths[0])
}

// TaskCommand runs the verifier in isolated mode. Python -I omits the
// script directory, so explicitly append the sandbox's task mount after
// standard libraries. Pass the filename as data and keep bytecode out of
// repeated verification of edited files.
func TaskCommand(ctx context.Context, dir, interpreter string, args []string) (*exec.Cmd, error) {
	if runtime.GOOS != "linux" {
		return nil, errors.New("bubblewrap isolation is only implemented on Linux")
	}
	if dir == "" || len(args) != 1 || filepath.Base(args[0]) != args[0] || !strings.HasSuffix(strings.ToLower(args[0]), ".py") {
		return nil, errors.New("expected a task-local Python verifier")
	}
	const launch = "import runpy, sys; del sys.argv[0]; sys.path.append('/work'); runpy.run_path(sys.argv[0], run_name='__main__')"
	return Command(ctx, dir, interpreter, []string{"-B", "-c", launch, args[0]})
}

// Command returns a bubblewrap invocation that runs interpreter with args.
// dir is the only writable directory, mounted at /work. An empty dir is the
// availability probe and does not bind a work tree.
func Command(ctx context.Context, dir, interpreter string, args []string) (*exec.Cmd, error) {
	if runtime.GOOS != "linux" {
		return nil, errors.New("bubblewrap isolation is only implemented on Linux")
	}
	if interpreter == "" || !filepath.IsAbs(interpreter) {
		return nil, errors.New("isolated interpreter path must be absolute")
	}
	argv, err := sandboxArgv(dir, interpreter, args)
	if err != nil {
		return nil, err
	}
	return exec.CommandContext(ctx, argv[0], argv[1:]...), nil
}

func sandboxArgv(dir, interpreter string, args []string) ([]string, error) {
	argv := []string{
		"bwrap", "--unshare-all", "--die-with-parent", "--new-session",
		"--ro-bind", "/usr", "/usr",
	}
	for _, host := range []string{"/bin", "/lib", "/lib64"} {
		argv = append(argv, bindOrSymlink(host)...)
	}
	root, err := interpreterRoot(interpreter)
	if err != nil {
		return nil, err
	}
	if root != "" {
		argv = append(argv, "--ro-bind", root, root)
	}
	argv = append(argv, "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp")
	if dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil || sensitiveSandboxDir(dir, abs) {
			return nil, errors.New("isolated work directory is not a task directory")
		}
		argv = append(argv, "--bind", abs, "/work", "--chdir", "/work")
	}
	argv = append(argv,
		"--clearenv", "--setenv", "PATH", "/usr/bin", "--setenv", "LANG", "C.UTF-8",
		"--", "/usr/bin/prlimit",
		"--cpu="+strconv.Itoa(cpuSeconds),
		"--as="+strconv.Itoa(addressSpaceBytes),
		"--nproc="+strconv.Itoa(processCeiling),
		"--nofile="+strconv.Itoa(fileCeiling),
		"--", interpreter, "-I",
	)
	argv = append(argv, args...)
	return argv, nil
}

func bindOrSymlink(host string) []string {
	info, err := os.Lstat(host)
	if err != nil {
		return nil
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(host)
		if err != nil || target == "" {
			return nil
		}
		return []string{"--symlink", target, host}
	}
	return []string{"--ro-bind", host, host}
}

// interpreterRoot is the install prefix of an interpreter that does not live
// under /usr. The prefix is mounted read-only at the same path. A prefix that
// is the user's home directory, or a top-level directory, is refused.
// These are Linux bubblewrap paths. The path package keeps slash semantics
// when Windows CI builds this argv: filepath would rewrite separators and
// reject a two-level prefix such as /opt/py.
func interpreterRoot(interpreter string) (string, error) {
	cleaned := path.Clean(filepath.ToSlash(interpreter))
	if cleaned == "/" || !strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("interpreter %s is outside /usr and its directory is too broad to bind", interpreter)
	}
	if strings.HasPrefix(cleaned, "/usr/") {
		return "", nil
	}
	dir := path.Dir(cleaned)
	root := dir
	if path.Base(dir) == "bin" {
		root = path.Dir(dir)
	}
	switch root {
	case "", "/", "/home", "/usr", "/opt", "/var", "/tmp", "/root", "/etc", "/bin", "/lib", "/lib64", "/sbin":
		return "", fmt.Errorf("interpreter %s is outside /usr and its directory is too broad to bind", interpreter)
	}
	if strings.HasPrefix(root, "/home/") || strings.HasPrefix(root, "/root/") || underUserHome(root) {
		return "", fmt.Errorf("interpreter %s is inside a restricted directory and cannot be bound", interpreter)
	}
	if strings.Count(strings.Trim(root, "/"), "/") < 1 {
		return "", fmt.Errorf("interpreter %s is outside /usr and its directory is too broad to bind", interpreter)
	}
	return root, nil
}

func sensitiveSandboxDir(raw, abs string) bool {
	for _, candidate := range []string{path.Clean(filepath.ToSlash(raw)), path.Clean(filepath.ToSlash(abs))} {
		switch candidate {
		case "/", "/home", "/root", "/etc", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/var", "/proc", "/dev":
			return true
		}
		if underUserHomeExact(candidate) {
			return true
		}
	}
	return false
}

func underUserHome(root string) bool {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return false
	}
	cleanHome := path.Clean(filepath.ToSlash(home))
	return strings.HasPrefix(cleanHome, "/") && (root == cleanHome || strings.HasPrefix(root, cleanHome+"/"))
}

func underUserHomeExact(candidate string) bool {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return false
	}
	cleanHome := path.Clean(filepath.ToSlash(home))
	return strings.HasPrefix(cleanHome, "/") && candidate == cleanHome
}
