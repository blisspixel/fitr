package device

import (
	"testing"

	"github.com/blisspixel/fitr/internal/capacity"
	"github.com/blisspixel/fitr/internal/listen"
)

func TestOllamaServiceLogSuppliesConfigurationTheListenerWithholds(t *testing.T) {
	previousListener, previousService := readListenerConfig, readOllamaServiceLog
	t.Cleanup(func() { readListenerConfig, readOllamaServiceLog = previousListener, previousService })
	readListenerConfig = func(string) (map[string]string, error) { return nil, listen.ErrUnobserved }
	readOllamaServiceLog = func(listen.Endpoint) (listen.ServiceLog, error) {
		return listen.ServiceLog{Config: "env=\"map[OLLAMA_KV_CACHE_TYPE:q8_0 SECRET:x OLLAMA_NUM_PARALLEL:1]\""}, nil
	}
	cfg, source := observeOllamaConfig("http://127.0.0.1:11434")
	if source != ConfigSourceServerLog || cfg["OLLAMA_KV_CACHE_TYPE"] != "q8_0" || cfg["OLLAMA_NUM_PARALLEL"] != "1" {
		t.Fatalf("config = %v from %q", cfg, source)
	}
	if _, ok := cfg["SECRET"]; ok {
		t.Fatal("an unlisted key was copied")
	}
	if _, source := observeOllamaConfig("http://example.test:11434"); source != ConfigSourceUnobserved {
		t.Fatalf("remote endpoint used the local journal: %q", source)
	}
	readOllamaServiceLog = func(listen.Endpoint) (listen.ServiceLog, error) { return listen.ServiceLog{}, listen.ErrUnobserved }
	if cfg, source := observeOllamaConfig("http://127.0.0.1:11434"); source != ConfigSourceUnobserved || cfg["OLLAMA_KV_CACHE_TYPE"] != "" {
		t.Fatalf("unreadable journal produced %v from %q", cfg, source)
	}
}

func TestReportedCPUBackendSelectsHostMemoryBeforeALoad(t *testing.T) {
	base := Fingerprint{GPU: "unknown", RAMGb: 15, GPUBackend: "cpu", AccelSource: AccelSourceRuntime, InferenceDevice: "unknown"}
	if got := SelectMemoryCapacity(base); got.Domain != capacity.DomainHost || got.GB != 15 {
		t.Fatalf("reported CPU backend = %+v", got)
	}
	unreported, offloaded := base, base
	unreported.AccelSource = AccelSourceUnobserved
	offloaded.InferenceDevice = "GPU 40%"
	for name, fp := range map[string]Fingerprint{"unreported": unreported, "offloaded": offloaded} {
		if got := SelectMemoryCapacity(fp); got.Domain == capacity.DomainHost {
			t.Fatalf("%s backend selected host memory", name)
		}
	}
}
