package llamaserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const recordedMemoryID = "SmolLM2-135M-Instruct-Q4_K_M"

// Subset of the Windows Vulkan b12774 GET /models response. The fixture
// retains only the selected entry and removes host-specific launcher data.
func fixtureRuntimeMemory(tb testing.TB) string {
	tb.Helper()
	raw, err := os.ReadFile("testdata/router-memory-b12774.json")
	if err != nil {
		tb.Fatal(err)
	}
	return string(raw)
}

func TestRouterMemoryReportUsesActualAllocation(t *testing.T) {
	var listing routerMemoryListing
	if err := decodeBoundedJSON(strings.NewReader(fixtureRuntimeMemory(t)), &listing); err != nil {
		t.Fatal(err)
	}
	report := listing.observe(recordedMemoryID, 8192)
	if report.State != "observed" || report.AllocationContextTokens != 8192 || len(report.Devices) != 2 {
		t.Fatalf("report = %+v", report)
	}
	if report.Devices[0].ComputeBytes != 18364432 || report.Devices[1].ContextBytes != 0 {
		t.Fatalf("devices = %+v", report.Devices)
	}
	for _, report := range []RuntimeMemory{listing.observe("not-an-id", 8192), listing.observe(recordedMemoryID, 4096)} {
		if report.State != "unavailable" || report.Reason == "" || len(report.Devices) != 0 {
			t.Fatalf("mismatched report = %+v", report)
		}
	}
	listing.Data = append(listing.Data, listing.Data[0])
	if report := listing.observe(recordedMemoryID, 0); report.State != "unavailable" {
		t.Fatalf("ambiguous report = %+v", report)
	}
}

func TestRouterMemoryRefusesIncompleteAllocation(t *testing.T) {
	raw := fixtureRuntimeMemory(t)
	for _, tc := range []struct{ from, to string }{
		{`"loaded"`, `"sleeping"`},
		{`"value": "loaded"`, `"VALUE": "loaded"`},
		{`"effective"`, `"missing"`},
		{`"effective"`, `"EFFECTIVE"`},
		{`"data"`, `"DATA"`},
		{`"memory"`, `"old_field"`},
		{`"compute": 18364432`, `"COMPUTE": 18364432`},
		{`"compute": 18364432`, `"other": 0`},
		{`"compute": 18364432`, `"compute": null`},
		{`"compute": 18364432`, `"compute": -1`},
		{`"compute": 18364432`, `"compute": 9223372036854775808`},
		{`"compute": 18364432`, `"compute": "18364432"`},
		{`"kind": "host"`, `"kind": "unknown"`},
		{`"n_ctx": 8192`, `"n_ctx": []`},
	} {
		var listing routerMemoryListing
		if err := decodeBoundedJSON(strings.NewReader(strings.ReplaceAll(raw, tc.from, tc.to)), &listing); err != nil {
			t.Fatal(err)
		}
		report := listing.observe(recordedMemoryID, 0)
		if report.State != "unavailable" || len(report.Devices) != 0 {
			t.Errorf("replacement %s: %+v", tc.to, report)
		}
	}
}

func TestRouterMemoryRefusesRedirectAndBaseQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.RequestURI() != "/models" {
			t.Errorf("unexpected request %s", req.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		http.Redirect(w, req, "/models?reload=1", http.StatusFound)
	}))
	t.Cleanup(server.Close)
	for _, endpoint := range []string{server.URL, server.URL + "/models?reload=1#bad"} {
		client := &Client{BaseURL: endpoint, HTTP: server.Client()}
		if _, err := client.ObserveRuntimeMemory(context.Background(), recordedMemoryID, 0); err == nil {
			t.Errorf("expected refusal for %s", endpoint)
		}
	}
}

func FuzzRouterRuntimeMemory(f *testing.F) {
	f.Add(fixtureRuntimeMemory(f))
	f.Add(`{"data":[{"id":"SmolLM2-135M-Instruct-Q4_K_M","memory":null}]}`)
	f.Fuzz(func(t *testing.T, raw string) {
		var listing routerMemoryListing
		if decodeBoundedJSON(strings.NewReader(raw), &listing) != nil {
			return
		}
		report := listing.observe(recordedMemoryID, 8192)
		if report.State == "observed" && (report.AllocationContextTokens != 8192 || len(report.Devices) == 0) {
			t.Fatalf("invalid observed allocation: %+v", report)
		}
	})
}
