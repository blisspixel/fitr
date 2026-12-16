package autoruntime

import (
	"context"
	"errors"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/record"
)

// TestLiveLinuxOwnedRuntime exercises process ownership independently of role
// qualification. It starts only a verified private child and never pulls.
func TestLiveLinuxOwnedRuntime(t *testing.T) {
	exe, store, model := os.Getenv("FITR_LIVE_OWNED_EXE"), os.Getenv("FITR_LIVE_OWNED_STORE"), os.Getenv("FITR_LIVE_OWNED_MODEL")
	if exe == "" && store == "" && model == "" {
		t.Skip("opt in with a physical Ollama installation, store and installed model")
	}
	if exe == "" || store == "" || model == "" {
		t.Fatal("incomplete live owned runtime settings")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()
	spec, err := Inspect(ctx, exe, store)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Prepare(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Start(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := r.Alive(); err != nil {
		t.Fatal(err)
	}
	cfg, err := r.ModelConfiguration(ctx, model)
	if err != nil || cfg.Validate() != nil {
		t.Fatal("model configuration unavailable")
	}
	client := &ollama.Client{BaseURL: r.URL(), HTTP: r.HTTPClient()}
	if _, _, err := client.Generate(ctx, model, "Reply with OK.", ollama.Deterministic(8, spec.NumCtx)); err != nil {
		t.Fatal("private generation request failed")
	}
	resident, err := client.PS(ctx)
	if err != nil || len(resident) != 1 || resident[0].Name != model || resident[0].ContextLength != spec.NumCtx {
		t.Fatal("resident model or window differs from the approved request")
	}
	identity, err := record.NewModelIdentity(model, resident[0].Name, "ollama", spec.RuntimeVersion, resident[0].Digest, "", resident[0].Size)
	if err != nil {
		t.Fatal("invalid resident digest")
	}
	binding, err := r.BindingMetadata(cfg.SHA256, identity.RuntimeBoundDigest())
	if err != nil || binding.ValidateFor(identity) != nil || binding.ProfileSHA256 != p.ProfileSHA256 {
		t.Fatal("runtime binding unavailable")
	}
	if err := r.Alive(); err != nil {
		t.Fatal(err)
	}
	t.Logf("runtime %s, context %d, runtime-reported accelerator bytes %d", spec.RuntimeVersion, spec.NumCtx, resident[0].SizeVRAM)
	assertLinuxOwnedClosed(t, r)
}

func assertLinuxOwnedClosed(t *testing.T, r *Runtime) {
	t.Helper()
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(syscall.Kill(-r.guard.pid, 0), syscall.ESRCH) {
		t.Fatal("owned process group remained")
	}
	if _, err := os.Stat(r.home); !os.IsNotExist(err) {
		t.Fatal("private home remained")
	}
	if !errors.Is(r.Alive(), ErrOwnershipLost) {
		t.Fatal("closed runtime remained eligible")
	}
}
