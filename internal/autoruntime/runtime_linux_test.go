//go:build linux

package autoruntime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/ollama"
)

func init() {
	if len(os.Args) != 2 || !strings.HasPrefix(filepath.Base(os.Args[0]), "ollama-fixture") {
		return
	}
	switch os.Args[1] {
	case "--version":
		verifyLinuxFixtureEnv()
		fmt.Println("Warning: client version is 0.0.1-fixture")
		os.Exit(0)
	case "fixture-descendant":
		time.Sleep(time.Minute)
		os.Exit(0)
	case "serve":
		serveLinuxFixture()
		os.Exit(0)
	}
}

func verifyLinuxFixtureEnv() {
	for _, key := range []string{"HTTPS_PROXY", "HTTP_PROXY", "FITR_OPENAI_API_KEY", "OLLAMA_API_KEY", "AWS_SECRET_ACCESS_KEY"} {
		if os.Getenv(key) != "" {
			os.Exit(7)
		}
	}
	homeCount := 0
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "HOME=") {
			homeCount++
		}
	}
	if homeCount != 1 {
		os.Exit(13)
	}
	if os.Getenv("HOME") == "" || os.Getenv("HOME") != os.Getenv("XDG_CONFIG_HOME") {
		os.Exit(14)
	}
	ldPath := os.Getenv("LD_LIBRARY_PATH")
	if ldPath == "" || strings.Contains(ldPath, "poison") || strings.Contains(ldPath, ":") {
		os.Exit(15)
	}
}

func serveLinuxFixture() {
	verifyLinuxFixtureEnv()
	if os.Getenv("OLLAMA_NO_CLOUD") != "true" || os.Getenv("OLLAMA_NOPRUNE") != "true" || os.Getenv("OLLAMA_NUM_PARALLEL") != "1" {
		os.Exit(8)
	}
	if os.Getenv("OLLAMA_CONTEXT_LENGTH") == "513" {
		os.Exit(9)
	}
	listener, err := net.Listen("tcp4", os.Getenv("OLLAMA_HOST"))
	if err != nil {
		os.Exit(10)
	}
	if os.Getenv("OLLAMA_CONTEXT_LENGTH") == "516" {
		child := exec.Command(os.Args[0], "fixture-descendant")
		if child.Start() != nil {
			os.Exit(11)
		}
		if os.WriteFile(filepath.Join(os.Getenv("HOME"), "descendant.pid"), []byte(strconv.Itoa(child.Process.Pid)), 0o600) != nil {
			os.Exit(12)
		}
	}
	fmt.Println("Ollama cloud disabled: true")
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/version":
			_, _ = io.WriteString(w, `{"version":"0.0.1-fixture"}`)
		case "/api/show":
			_, _ = io.WriteString(w, `{"model_info":{"general.architecture":"llama"},"template":"fixture","parameters":"temperature 0","capabilities":["completion"]}`)
		case "/api/generate":
			_, _ = io.WriteString(w, `{"response":"fixture","done":true,"eval_count":1,"eval_duration":1000000}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}), ReadHeaderTimeout: time.Second}
	_ = server.Serve(listener)
}

func copySelfExecutable(t *testing.T, dest string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	input, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	output, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(output, input); err != nil {
		_ = output.Close()
		t.Fatal(err)
	}
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
}

func createLinuxModelStore(t *testing.T, root string) string {
	t.Helper()
	models := filepath.Join(root, "models")
	if err := os.Mkdir(models, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"blobs", "manifests"} {
		if err := os.Mkdir(filepath.Join(models, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return models
}

func linuxSiblingFixture(t *testing.T) (executable, libRoot, models string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o700); err != nil {
		t.Fatal(err)
	}
	executable = filepath.Join(binDir, "ollama-fixture")
	copySelfExecutable(t, executable)
	libRoot = filepath.Join(root, "lib", "ollama")
	if err := os.MkdirAll(filepath.Join(libRoot, "cuda_v12"), 0o700); err != nil {
		t.Fatal(err)
	}
	for rel, body := range map[string]string{
		"libggml.so":                 "synthetic ggml",
		"libggml-cpu.so.0":           "synthetic cpu",
		"cuda_v12/libcudart.so.12.8": "synthetic cudart",
	} {
		if err := os.WriteFile(filepath.Join(libRoot, rel), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	models = createLinuxModelStore(t, root)
	return executable, libRoot, models
}

func linuxAdjacentFixture(t *testing.T) (executable, libRoot, models string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	executable = filepath.Join(root, "ollama-fixture")
	copySelfExecutable(t, executable)
	libRoot = filepath.Join(root, "lib", "ollama")
	if err := os.MkdirAll(libRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		filepath.Join(libRoot, "libggml.so"):   "synthetic adjacent ggml",
		filepath.Join(libRoot, "libggml.so.1"): "synthetic adjacent versioned",
		filepath.Join(root, "libtop.so"):       "synthetic top level so",
		filepath.Join(root, "libtop.so.2"):     "synthetic top level versioned so",
	} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	models = createLinuxModelStore(t, root)
	return executable, libRoot, models
}

func setAmbientLinuxPoisonEnv(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LD_LIBRARY_PATH", "/tmp/poison-unhashed-libs:/evil/lib")
	for _, key := range []string{"HTTPS_PROXY", "HTTP_PROXY", "FITR_OPENAI_API_KEY", "OLLAMA_API_KEY", "AWS_SECRET_ACCESS_KEY"} {
		t.Setenv(key, "must-not-inherit")
	}
}

func assertLinuxEnvIsolated(t *testing.T, env []string, wantHome, wantLibRoot string) {
	t.Helper()
	homeCount, ldCount := 0, 0
	for _, entry := range env {
		switch {
		case strings.HasPrefix(entry, "HOME="):
			homeCount++
			if entry != "HOME="+wantHome {
				t.Fatalf("unexpected HOME entry %q, want %q", entry, "HOME="+wantHome)
			}
		case strings.HasPrefix(entry, "LD_LIBRARY_PATH="):
			ldCount++
			if entry != "LD_LIBRARY_PATH="+wantLibRoot {
				t.Fatalf("unexpected LD_LIBRARY_PATH entry %q, want %q", entry, "LD_LIBRARY_PATH="+wantLibRoot)
			}
		}
	}
	if homeCount != 1 {
		t.Fatalf("HOME appeared %d times in child env, want 1", homeCount)
	}
	if ldCount != 1 {
		t.Fatalf("LD_LIBRARY_PATH appeared %d times in child env, want 1", ldCount)
	}
}

func assertOwnedEndpointsRestricted(t *testing.T, ctx context.Context, r *Runtime) {
	t.Helper()
	for _, path := range []string{"/api/pull", "/api/show?model=other", "/api/delete"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.URL()+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if response, err := r.HTTPClient().Do(req); err == nil {
			_ = response.Body.Close()
			t.Fatalf("unsupported endpoint accepted: %s", path)
		}
	}
}

func TestLinuxOwnedRuntimeSiblingLayoutLifecycleAndEnvIsolation(t *testing.T) {
	executable, libRoot, models := linuxSiblingFixture(t)
	setAmbientLinuxPoisonEnv(t)

	spec, err := Inspect(t.Context(), executable, models)
	if err != nil {
		t.Fatalf("Inspect sibling ../lib/ollama layout: %v", err)
	}
	env, err := childEnvironment(spec, libRoot, "/tmp/fitr-private-home", "127.0.0.1:11434")
	if err != nil {
		t.Fatalf("childEnvironment: %v", err)
	}
	assertLinuxEnvIsolated(t, env, "/tmp/fitr-private-home", libRoot)

	prepared, err := Prepare(t.Context(), spec)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r, err := Start(ctx, prepared)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	if err := r.Alive(); err != nil {
		t.Fatalf("Alive: %v", err)
	}
	configuration, err := r.ModelConfiguration(ctx, "fixture")
	if err != nil || configuration.Validate() != nil {
		t.Fatalf("ModelConfiguration = %v, %v", configuration, err)
	}
	binding, err := r.BindingMetadata(configuration.SHA256, spec.ExecutableSHA256)
	if err != nil || binding.Validate() != nil || binding.ProfileSHA256 != prepared.ProfileSHA256 {
		t.Fatalf("BindingMetadata = %v, %v", binding, err)
	}
	assertOwnedEndpointsRestricted(t, ctx, r)

	cancel()
	deadline := time.Now().Add(2 * time.Second)
	for r.Alive() == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := r.Alive(); !errors.Is(err, ErrOwnershipLost) || !ollama.IsLocalityError(err) {
		t.Fatalf("ownership failure is not fatal locality: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(r.home); !os.IsNotExist(err) {
		t.Fatalf("private home remained after close: %v", err)
	}
}

func TestLinuxOwnedRuntimeAdjacentLayoutAndSOHashing(t *testing.T) {
	executable, libRoot, models := linuxAdjacentFixture(t)
	setAmbientLinuxPoisonEnv(t)

	spec, err := Inspect(t.Context(), executable, models)
	if err != nil {
		t.Fatalf("Inspect adjacent lib/ollama layout: %v", err)
	}
	prepared, err := Prepare(t.Context(), spec)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	r, err := Start(t.Context(), prepared)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := os.WriteFile(filepath.Join(libRoot, "libggml.so.1"), []byte("drifted"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(t.Context(), spec); err == nil {
		t.Fatal("mutated lib/ollama .so.* accepted")
	}

	spec2, err := Inspect(t.Context(), executable, models)
	if err != nil {
		t.Fatalf("re-Inspect after lib/ollama change: %v", err)
	}
	if spec2.LibrariesSHA256 == spec.LibrariesSHA256 {
		t.Fatal("LibrariesSHA256 did not change after lib/ollama .so.* mutation")
	}

	if err := os.WriteFile(filepath.Join(filepath.Dir(executable), "libtop.so.2"), []byte("drifted-top"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(t.Context(), spec2); err == nil {
		t.Fatal("mutated top-level .so.* accepted")
	}

	linkPath := filepath.Join(libRoot, "libevil.so")
	if err := os.Symlink(filepath.Join(libRoot, "libggml.so"), linkPath); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(t.Context(), executable, models); err == nil {
		t.Fatal("symlink inside lib/ollama accepted")
	}
}

func TestLinuxResolveLibraryRootRefusesSymlinkFallbackAndChecksSONames(t *testing.T) {
	executable, libRoot, _ := linuxSiblingFixture(t)
	binLib := filepath.Join(filepath.Dir(executable), "lib")
	if err := os.Symlink(filepath.Dir(libRoot), binLib); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveLibraryRoot(executable); err == nil {
		t.Fatal("symlinked adjacent lib/ fell back to sibling ../lib/ollama instead of failing closed")
	}

	for name, want := range map[string]bool{
		"libggml.so":           true,
		"libggml-cpu.so.0":     true,
		"libcudart.so.12.8.90": true,
		".so":                  false,
		".so.1":                false,
		"libbroken.so.":        false,
		"fixture.dll":          false,
		"ollama":               false,
	} {
		if got := isSharedObjectName(name); got != want {
			t.Fatalf("isSharedObjectName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestLinuxOwnedRuntimeStopsDescendantAndRejectsDrift(t *testing.T) {
	executable, _, models := linuxSiblingFixture(t)
	setAmbientLinuxPoisonEnv(t)

	spec, err := Inspect(t.Context(), executable, models)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	spec.NumCtx = 516
	prepared, err := Prepare(t.Context(), spec)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	changed := prepared
	changed.Spec.ReserveBytes++
	if _, err := Start(t.Context(), changed); err == nil {
		t.Fatal("mutated preparation launched")
	}

	r, err := Start(t.Context(), prepared)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	data, err := os.ReadFile(filepath.Join(r.home, "descendant.pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatalf("expected descendant pid %d alive before Close: %v", pid, err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("descendant pid %d survived Close: kill(0) = %v", pid, err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close is not idempotent: %v", err)
	}

	early := spec
	early.NumCtx = 513
	earlyPrepared, err := Prepare(t.Context(), early)
	if err != nil {
		t.Fatalf("Prepare early-exit: %v", err)
	}
	if _, err := Start(t.Context(), earlyPrepared); err == nil {
		t.Fatal("early-exiting child accepted")
	}
}

func TestLinuxProcessGuardSurvivesCallerThreadExit(t *testing.T) {
	started := make(chan *processGuard, 1)
	errCh := make(chan error, 1)
	go func() {
		// Leaving this goroutine locked causes the Go runtime to terminate its
		// OS thread upon return, triggering Linux Pdeathsig if startProcess
		// forked on the caller's thread instead of a dedicated locked waiter.
		runtime.LockOSThread()
		cmd := exec.Command("/bin/sleep", "30")
		guard, err := startProcess(cmd)
		if err != nil {
			errCh <- err
			return
		}
		started <- guard
	}()
	select {
	case err := <-errCh:
		t.Fatalf("startProcess: %v", err)
	case guard := <-started:
		t.Cleanup(func() { _ = guard.stop() })
		time.Sleep(150 * time.Millisecond)
		if err := guard.alive(); err != nil {
			t.Fatalf("child died after caller OS thread exited: %v", err)
		}
		if err := guard.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
		if err := guard.wait(); err == nil {
			t.Fatal("expected signal exit error from guard.wait() after stop")
		}
	}
}
