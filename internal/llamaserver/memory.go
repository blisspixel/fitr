package llamaserver

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// RuntimeMemory describes the router's allocation snapshot for an already
// loaded model. Its context is the allocation across slots. It is separate
// from a fit verdict, resident bytes, and the context of any one request.
type RuntimeMemory struct {
	Schema                  string         `json:"schema"`
	Source                  string         `json:"source"`
	Model                   string         `json:"model"`
	State                   string         `json:"state"`
	Reason                  string         `json:"reason,omitempty"`
	AllocationContextTokens int            `json:"allocation_context_tokens,omitempty"`
	RequestedContextTokens  int            `json:"requested_allocation_context_tokens,omitempty"`
	Devices                 []MemoryDevice `json:"devices,omitempty"`
}

type MemoryDevice struct {
	Kind         string `json:"kind"`
	Name         string `json:"name"`
	ModelBytes   int64  `json:"model_bytes"`
	ContextBytes int64  `json:"context_bytes"`
	ComputeBytes int64  `json:"compute_bytes"`
}

type routerMemoryListing struct {
	Data []struct {
		ID     string          `json:"id"`
		Status json.RawMessage `json:"status"`
		Memory json.RawMessage `json:"memory"`
	} `json:"data"`
}

func (listing *routerMemoryListing) UnmarshalJSON(data []byte) error {
	// The router's wire names are exact. json v1 can treat a missing
	// field, such as "compute", as present under "COMPUTE".
	type wireListing routerMemoryListing
	return jsonv2.Unmarshal(data, (*wireListing)(listing))
}

// ObserveRuntimeMemory uses the llama.cpp b12774 GET /models contract.
// Supplying no query is deliberate: reload=1 can unload a running model.
// Redirects are refused so the request cannot acquire another path or query.
func (c *Client) ObserveRuntimeMemory(ctx context.Context, id string, expectedContext int) (RuntimeMemory, error) {
	base, err := url.Parse(c.BaseURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" ||
		base.User != nil || base.Opaque != "" || base.RawQuery != "" || base.ForceQuery || strings.Contains(c.BaseURL, "#") {
		return RuntimeMemory{}, errors.New("LLAMA_SERVER_URL must be an HTTP(S) base URL without credentials, a query, or a fragment")
	}
	client := *c.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	var listing routerMemoryListing
	if err := c.getNativeJSON(ctx, "/models", &client, &listing); err != nil {
		return RuntimeMemory{}, err
	}
	return listing.observe(id, expectedContext), nil
}

func (listing routerMemoryListing) observe(id string, expectedContext int) RuntimeMemory {
	report := RuntimeMemory{
		Schema: "fitr.llama-runtime-memory.v1", Source: "llama-server /models memory.effective",
		Model: id, State: "unavailable", RequestedContextTokens: expectedContext,
	}
	match := -1
	for i, entry := range listing.Data {
		if entry.ID == id {
			if match >= 0 {
				report.Reason = "multiple entries have the requested model ID"
				return report
			}
			match = i
		}
	}
	if match < 0 {
		report.Reason = "model ID is absent from /models; use the exact id shown there"
		return report
	}
	entry := listing.Data[match]
	if len(entry.Memory) == 0 || string(entry.Memory) == "null" {
		report.Reason = "no router memory report; use a llama-server router with --models-memory-margin"
		return report
	}
	var status struct {
		Value string `json:"value"`
	}
	if jsonv2.Unmarshal(entry.Status, &status) != nil || status.Value != "loaded" {
		report.Reason = "model is not reported loaded; load it in the router, then retry"
		return report
	}
	return readEffectiveMemory(report, entry.Memory)
}

func readEffectiveMemory(report RuntimeMemory, raw json.RawMessage) RuntimeMemory {
	var memory struct {
		Effective *struct {
			Context int `json:"n_ctx"`
			Devices []struct {
				Kind    string `json:"kind"`
				Name    string `json:"name"`
				Model   *int64 `json:"model"`
				Context *int64 `json:"context"`
				Compute *int64 `json:"compute"`
			} `json:"devices"`
		} `json:"effective"`
	}
	report.Reason = "missing or malformed effective allocation; the router's min and max estimates cannot substitute"
	if jsonv2.Unmarshal(raw, &memory) != nil || memory.Effective == nil {
		return report
	}
	effective := memory.Effective
	if effective.Context <= 0 || len(effective.Devices) == 0 || len(effective.Devices) > 128 {
		return report
	}
	devices := make([]MemoryDevice, 0, len(effective.Devices))
	seen := make(map[[2]string]bool, len(effective.Devices))
	for _, device := range effective.Devices {
		key := [2]string{device.Kind, device.Name}
		if seen[key] || !completeMemoryDevice(device.Kind, device.Name, device.Model, device.Context, device.Compute) {
			return report
		}
		seen[key] = true
		devices = append(devices, MemoryDevice{Kind: device.Kind, Name: device.Name, ModelBytes: *device.Model, ContextBytes: *device.Context, ComputeBytes: *device.Compute})
	}
	report.AllocationContextTokens = effective.Context
	if report.RequestedContextTokens > 0 && report.RequestedContextTokens != effective.Context {
		report.Reason = "reported allocation context differs from --ctx; check the router's total context across slots"
		return report
	}
	report.State, report.Reason, report.Devices = "observed", "", devices
	return report
}

func completeMemoryDevice(kind, name string, model, contextBytes, compute *int64) bool {
	return (kind == "device" || kind == "host") && strings.TrimSpace(name) != "" && len(name) <= 128 &&
		model != nil && contextBytes != nil && compute != nil && *model >= 0 && *contextBytes >= 0 && *compute >= 0
}
