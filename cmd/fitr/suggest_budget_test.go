package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/llm"
	"github.com/blisspixel/fitr/internal/suggest"
)

func TestSharedMemoryDoesNotFitOrPull(t *testing.T) {
	cases := []device.Fingerprint{
		{GPU: "AMD Radeon 780M", VRAMGb: 16, VRAMSource: device.AMDGTTMappingSource, RAMGb: 64},
		{GPU: "AMD Radeon 780M", VRAMGb: 4, VRAMSource: "drm sysfs", RAMGb: 32},
	}
	item := suggest.Candidate{Name: "qwen3.5:2b", Use: "general"}
	weights := int64(1 << 30)
	for _, fp := range cases {
		t.Run(fp.VRAMSource, func(t *testing.T) {
			plan := planSuggestion(fp, 0)
			groups := suggest.Partition([]suggest.Candidate{item}, []int64{weights}, plan.Budget, suggest.PreferMoE(fp.GPU, fp.GPUBackend, fp.VRAMSource))
			if plan.Kind != "unmeasured" || len(groups) != 1 || groups[0].Class != suggest.WeightUnmeasured {
				t.Fatalf("plan=%+v groups=%+v", plan, groups)
			}
			line := formatSuggestCandidate(item, observedWeight{bytes: weights}, plan.Budget, groups[0].Class, "")
			if strings.Contains(line, "ollama pull") || !strings.Contains(plan.budgetLine(), "resident fit is unmeasured") {
				t.Fatalf("line=%s budget=%s", line, plan.budgetLine())
			}
		})
	}
}

func TestRepeatedRegistryFailuresDoNotRepeatTheResolverError(t *testing.T) {
	err := fmt.Errorf("Get \"https://registry.ollama.ai/v2/library/qwen2.5-coder/manifests/1.5b\": %w",
		&net.DNSError{Err: "no such host", Name: "registry.ollama.ai", IsNotFound: true})
	item := suggest.Candidate{Name: "qwen3.5:2b", Use: "general"}
	observed := make([]observedWeight, 7)
	items := make([]suggest.Candidate, len(observed))
	weights := make([]int64, len(observed))
	for i := range observed {
		observed[i].err = err
		items[i] = item
	}
	lines := suggestReportLines(items, observed, weights, suggestionPlan{}, "", device.Fingerprint{})
	joined := strings.Join(lines, "\n")
	if strings.Count(joined, "registry unreachable; sizes unobserved for all names") != 1 {
		t.Fatalf("note count in:\n%s", joined)
	}
	if strings.Contains(joined, "registry.ollama.ai") || strings.Contains(joined, "dial") || strings.Contains(joined, "no such host") {
		t.Fatalf("resolver error repeated on the rows:\n%s", joined)
	}
	rows := 0
	for _, line := range lines {
		if strings.Contains(line, "size unobserved (offline)") {
			rows++
		}
	}
	if rows != len(observed) {
		t.Fatalf("offline rows = %d in:\n%s", rows, joined)
	}
}

func TestNonTransportRegistryFailureStaysOneUnobservedNote(t *testing.T) {
	item := suggest.Candidate{Name: "qwen3.5:2b", Use: "general"}
	observed := []observedWeight{{err: errors.New("manifest digest was not sha256")}}
	lines := suggestReportLines([]suggest.Candidate{item}, observed, []int64{0}, suggestionPlan{}, "", device.Fingerprint{})
	joined := strings.Join(lines, "\n")
	if strings.Count(joined, "some registry sizes are unobserved") != 1 || strings.Contains(joined, "manifest digest") || strings.Contains(joined, "offline") {
		t.Fatalf("lines:\n%s", joined)
	}
	if !strings.Contains(joined, "size unobserved") {
		t.Fatalf("row missing:\n%s", joined)
	}
}

func TestOperatorCeilingProjectsWithoutBecomingResidentFit(t *testing.T) {
	fp := device.Fingerprint{GPU: "AMD Radeon 780M", VRAMGb: 16, VRAMSource: device.AMDGTTMappingSource, RAMGb: 64}
	plan := planSuggestion(fp, 8)
	if plan.Kind != "ceiling" || plan.Budget != 8 || !strings.Contains(plan.budgetLine(), "operator ceiling") || strings.Contains(plan.budgetLine(), "resident budget") && !strings.Contains(plan.budgetLine(), "not a measured resident budget") {
		t.Fatalf("ceiling plan: %+v %s", plan, plan.budgetLine())
	}
	item := suggest.Candidate{Name: "qwen3.5:2b", Use: "general"}
	line := formatSuggestCandidate(item, observedWeight{bytes: 1 << 30}, plan.Budget, suggest.WeightFits, "")
	if !strings.Contains(line, "catalog tag general") || !strings.Contains(line, "Ollama library recipe") || !strings.Contains(line, "ollama pull "+item.Name) {
		t.Fatalf("ceiling recipe: %s", line)
	}
	other := formatSuggestCandidate(item, observedWeight{bytes: 1 << 30}, plan.Budget, suggest.WeightFits, "llama-server")
	if strings.Contains(other, "ollama pull") || !strings.Contains(other, "unmeasured on this runtime") {
		t.Fatalf("other runtime: %s", other)
	}
}

func TestDiscreteBudgetStillPartitionsAndIgnoresACeiling(t *testing.T) {
	fp := device.Fingerprint{GPU: "NVIDIA GeForce RTX 4090", VRAMGb: 24, VRAMSource: "nvidia-smi"}
	plan := planSuggestion(fp, 4)
	if plan.Kind != "accelerator" || plan.Budget != 24 || plan.Source != "nvidia-smi" {
		t.Fatalf("discrete plan: %+v", plan)
	}
	if !strings.Contains(plan.budgetLine(), "discrete accelerator") {
		t.Fatalf("ceiling was silent: %s", plan.budgetLine())
	}
	small := suggest.Candidate{Name: "qwen3.5:2b", Use: "general"}
	large := suggest.Candidate{Name: "gpt-oss:20b", Use: "agent", CatalogMoE: true}
	// 30 GiB exceeds the 24 GiB discrete budget. 20 GiB would still fit it.
	groups := suggest.Partition([]suggest.Candidate{large, small}, []int64{30 << 30, 1 << 30}, plan.Budget, false)
	if len(groups) < 2 || groups[0].Class != suggest.WeightFits || groups[0].Items[0].Name != small.Name || groups[1].Class != suggest.WeightOverBudget {
		t.Fatalf("groups: %+v", groups)
	}
}

func TestDiscoverErrorIsNotAnEmptyRuntime(t *testing.T) {
	item := suggest.Candidate{Name: "qwen3.5:2b", Use: "general"}
	line := formatSuggestCandidate(item, observedWeight{bytes: 1 << 30}, 8, suggest.WeightFits, reachabilityUnmeasured)
	if strings.Contains(line, "ollama pull") || !strings.Contains(line, "reachability was unmeasured") {
		t.Fatalf("discover error: %s", line)
	}
}

func TestCeilingFlagRejectsNonPositive(t *testing.T) {
	previous := machineErrors
	machineErrors = false
	t.Cleanup(func() { machineErrors = previous })
	for _, arg := range []string{"NaN", "-1", "+Inf", "-Inf"} {
		t.Run(arg, func(t *testing.T) {
			stdout, stderr, code := captureCommandOutput(t, func() int {
				return cmdSuggest(context.Background(), []string{"--ceiling-gb", arg})
			})
			if code != exitUsage || stdout != "" || !strings.Contains(stderr, "invalid --ceiling-gb") {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}
}

func TestLibraryRuntimePrefersOllamaAndNone(t *testing.T) {
	if got := reachableLibraryRuntime(nil); got != "" {
		t.Fatalf("none = %q", got)
	}
	if got := reachableLibraryRuntime([]llm.Found{{Kind: "llama-server"}, {Kind: "ollama"}}); got != "ollama" {
		t.Fatalf("ollama present = %q", got)
	}
	if got := reachableLibraryRuntime([]llm.Found{{Kind: "llama-server"}}); got != "llama-server" {
		t.Fatalf("other = %q", got)
	}
}

func TestFetchManifestRejectsOversizedAndRedirects(t *testing.T) {
	oversizedBody := append([]byte(`{"layers":[{"size":123}]}`), bytes.Repeat([]byte(" "), 1<<20)...)
	oversizedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(oversizedBody)
	}))
	defer oversizedSrv.Close()

	if _, err := fetchManifestFrom(context.Background(), oversizedSrv.URL, suggestHTTPClient()); err == nil {
		t.Fatal("expected oversized manifest response to fail closed")
	}

	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"layers":[{"size":42}]}`))
	}))
	defer targetSrv.Close()

	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, targetSrv.URL, http.StatusFound)
	}))
	defer redirSrv.Close()

	if _, err := fetchManifestFrom(context.Background(), redirSrv.URL, suggestHTTPClient()); err == nil {
		t.Fatal("expected redirect to loopback target to be rejected")
	}

	client := suggestHTTPClient()
	if client.CheckRedirect == nil {
		t.Fatal("suggestHTTPClient must enforce CheckRedirect")
	}
	httpsVia, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://registry.ollama.ai/v2/library/m/manifests/latest", nil)
	for _, tc := range []struct {
		name string
		url  string
		via  []*http.Request
	}{
		{name: "localhost", url: "https://localhost/manifest", via: []*http.Request{httpsVia}},
		{name: "sub_localhost", url: "https://api.localhost/manifest", via: []*http.Request{httpsVia}},
		{name: "loopback_v4", url: "https://127.0.0.1/manifest", via: []*http.Request{httpsVia}},
		{name: "link_local", url: "https://169.254.169.254/latest/meta-data", via: []*http.Request{httpsVia}},
		{name: "private_v4", url: "https://10.0.0.1/manifest", via: []*http.Request{httpsVia}},
		{name: "downgrade_http", url: "http://example.com/manifest", via: []*http.Request{httpsVia}},
		{name: "too_many_hops", url: "https://example.com/manifest", via: []*http.Request{httpsVia, httpsVia, httpsVia, httpsVia, httpsVia}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, tc.url, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := client.CheckRedirect(req, tc.via); err == nil {
				t.Fatalf("CheckRedirect unexpectedly allowed %s (%s)", tc.name, tc.url)
			}
		})
	}
}
