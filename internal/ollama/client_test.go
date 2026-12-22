package ollama

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/diskspace"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestControlPlaneRequestsCarryDeadline(t *testing.T) {
	c := &Client{BaseURL: "http://127.0.0.1:11434", HTTP: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		deadline, ok := req.Context().Deadline()
		if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > controlPlaneTimeout {
			t.Errorf("control-plane deadline = %v, %v", deadline, ok)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(`{"models":[]}`)), Request: req}, nil
	})}}
	if _, err := c.Tags(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestReadFileTailIsBoundedAndKeepsLatestAccelerationReceipt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.log")
	body := "library=cpu\n" + strings.Repeat("x", maxServerLogTail) + "\nlibrary=cuda\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := boundedio.ReadTail(path, maxServerLogTail)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > maxServerLogTail {
		t.Fatalf("read %d bytes, limit is %d", len(b), maxServerLogTail)
	}
	matches := serverLibraryPattern.FindAllStringSubmatch(string(b), -1)
	if len(matches) != 1 || matches[0][1] != "cuda" {
		t.Fatalf("tail acceleration receipts = %v", matches)
	}
}

func TestInspectionRejectsInvalidRequestsAndInventory(t *testing.T) {
	bad := &Client{BaseURL: "http://\n", HTTP: http.DefaultClient}
	if bad.Reachable(context.Background()) {
		t.Fatal("malformed base URL must not be reachable")
	}
	if _, err := bad.Tags(context.Background()); err == nil {
		t.Fatal("Tags accepted a malformed base URL")
	}
	if _, err := bad.PS(context.Background()); err == nil {
		t.Fatal("PS accepted a malformed base URL")
	}

	for _, tc := range []struct {
		name, path, body, want string
	}{
		{"tags missing array", "/api/tags", `{}`, "missing the models array"},
		{"tags negative size", "/api/tags", `{"models":[{"name":"m","size":-1}]}`, "negative size"},
		{"tags duplicate", "/api/tags", `{"models":[{"name":"m"},{"name":"m"}]}`, "duplicate"},
		{"ps missing array", "/api/ps", `{}`, "missing the models array"},
		{"ps negative size", "/api/ps", `{"models":[{"name":"m","size":-1}]}`, "negative"},
		{"ps impossible vram", "/api/ps", `{"models":[{"name":"m","size":1,"size_vram":2}]}`, "larger than total"},
		{"ps duplicate", "/api/ps", `{"models":[{"name":"m"},{"name":"m"}]}`, "duplicate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path {
					http.NotFound(w, r)
					return
				}
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
			var err error
			if tc.path == "/api/tags" {
				_, err = client.Tags(context.Background())
			} else {
				_, err = client.PS(context.Background())
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestPullStreamsProgressAndSurfacesErrors(t *testing.T) {
	t.Setenv("OLLAMA_MODELS", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/pull" {
			t.Errorf("path = %s, want /api/pull", r.URL.Path)
		}
		flusher, _ := w.(http.Flusher)
		fmt.Fprintln(w, `{"status":"pulling manifest"}`)
		flusher.Flush()
		fmt.Fprintln(w, `{"status":"downloading","total":100,"completed":40}`)
		flusher.Flush()
		fmt.Fprintln(w, `{"status":"success","total":100,"completed":100}`)
	}))
	defer srv.Close()

	c := pullFixtureClient(srv)
	var last string
	var lastPct int
	if err := c.Pull(context.Background(), "hf.co/org/model:Q4_K_M", func(status string, pct int) {
		last, lastPct = status, pct
	}); err != nil {
		t.Fatal(err)
	}
	if last != "success" || lastPct != 100 {
		t.Fatalf("last progress = %q %d%%, want success 100%%", last, lastPct)
	}

	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, `{"status":"pulling manifest"}`)
		fmt.Fprintln(w, `{"error":"file does not exist"}`)
	}))
	defer errSrv.Close()
	c = pullFixtureClient(errSrv)
	if err := c.Pull(context.Background(), "hf.co/missing/model", nil); err == nil {
		t.Fatal("a pull error from the server must surface")
	}
}

func pullFixtureClient(server *httptest.Server) *Client {
	return &Client{
		BaseURL: server.URL, HTTP: server.Client(),
		pullBudget: func(string) diskspace.Budget {
			return diskspace.Budget{Known: true, Free: 4 << 30, Reserve: 2 << 30}
		},
	}
}

func TestShowCapturesModelInfoAndSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/show" {
			t.Errorf("path = %s", r.URL.Path)
		}
		fmt.Fprintln(w, `{
			"details":{"parameter_size":"30.5B","quantization_level":"Q4_K_M","family":"qwen3moe"},
			"size":20401094656,
			"model_info":{
				"general.architecture":"qwen3moe",
				"general.parameter_count":30532132864,
				"qwen3moe.block_count":48,
				"qwen3moe.expert_count":128,
				"qwen3moe.expert_used_count":8
			}
		}`)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	mi, err := c.Show(context.Background(), "qwen3:30b")
	if err != nil {
		t.Fatal(err)
	}
	if mi.Size != 20401094656 || mi.Details.Family != "qwen3moe" {
		t.Fatalf("size/family = %d %q", mi.Size, mi.Details.Family)
	}
	if mi.Info["general.architecture"] != "qwen3moe" {
		t.Fatalf("model_info dropped: %v", mi.Info)
	}
	if mi.Info["qwen3moe.expert_used_count"] != float64(8) {
		t.Fatalf("expert_used_count = %v (JSON numbers must survive)", mi.Info["qwen3moe.expert_used_count"])
	}
}

func TestTagsPreservesImmutableModelDigest(t *testing.T) {
	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Errorf("path = %s, want /api/tags", r.URL.Path)
		}
		fmt.Fprintf(w, `{"models":[{"name":"qwen:latest","size":123,"digest":%q}]}`, digest)
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	models, err := c.Tags(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].Digest != digest {
		t.Fatalf("tags lost resolved identity fields: %+v", models)
	}
}

func TestEffectiveContextUsesExactLoadedModelReceipt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/ps" {
			t.Errorf("path = %s, want /api/ps", r.URL.Path)
		}
		fmt.Fprint(w, `{"models":[`+
			`{"name":"other:latest","context_length":4096},`+
			`{"name":"qwen:latest","context_length":32768}]}`)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}

	running, err := c.PS(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(running) != 2 || running[1].ContextLength != 32768 {
		t.Fatalf("PS context receipt = %+v", running)
	}
	got, observed, err := c.EffectiveContext(context.Background(), "qwen:latest")
	if err != nil || !observed || got != 32768 {
		t.Fatalf("EffectiveContext = %d, %v, %v", got, observed, err)
	}
	got, observed, err = c.EffectiveContext(context.Background(), "qwen")
	if err != nil || observed || got != 0 {
		t.Fatalf("mutable alias must not select a receipt: %d, %v, %v", got, observed, err)
	}
}

func TestEffectiveContextPreservesMissingAndRejectsInvalidReceipts(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{"missing field", `{"models":[{"name":"model"}]}`, ""},
		{"negative field", `{"models":[{"name":"model","context_length":-1}]}`, "negative"},
		{"ambiguous model", `{"models":[{"name":"model","context_length":4096},{"name":"model","context_length":8192}]}`, "ambiguous"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
			got, observed, err := c.EffectiveContext(context.Background(), "model")
			if tc.wantErr == "" {
				if err != nil || observed || got != 0 {
					t.Fatalf("missing observation = %d, %v, %v", got, observed, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || observed || got != 0 {
				t.Fatalf("invalid observation = %d, %v, %v", got, observed, err)
			}
		})
	}
}

func TestGenerateRequiresStrictFramesAndTerminalReceipt(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantText  string
		wantError string
	}{
		{
			name: "legitimate stream",
			body: `{"response":"ok","done":false}` + "\n" +
				`{"done":true,"done_reason":"stop","eval_count":1,"eval_duration":1000}` + "\n",
			wantText: "ok",
		},
		{name: "malformed frame", body: "{\n", wantError: "generate frame"},
		{name: "duplicate field", body: `{"done":false,"done":true}` + "\n", wantError: "duplicate JSON object name"},
		{name: "trailing JSON in frame", body: `{"done":true} {}` + "\n", wantError: "content after JSON frame"},
		{name: "early EOF", body: `{"response":"partial","done":false}` + "\n", wantText: "partial", wantError: "before a terminal frame"},
		{name: "data after terminal", body: `{"done":true}` + "\n" + `{"response":"spoof"}` + "\n", wantError: "after the terminal frame"},
		{name: "negative receipt", body: `{"done":true,"eval_count":-1}` + "\n", wantError: "negative metric"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
			text, _, err := c.Generate(context.Background(), "m", "p", Deterministic(8, 8192))
			if text != tc.wantText {
				t.Fatalf("text = %q, want %q", text, tc.wantText)
			}
			if tc.wantError == "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("error = %v, want %q", err, tc.wantError)
			}
		})
	}
}

func TestChatRequiresSingleBoundedTerminalResponse(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantError string
	}{
		{"legitimate response", `{"message":{"role":"assistant","content":"ok"},"done":true,"done_reason":"stop"}`, ""},
		{"missing terminal", `{"message":{"role":"assistant","content":"partial"}}`, "terminal receipt"},
		{"wrong role", `{"message":{"role":"user","content":"spoof"},"done":true}`, "want assistant"},
		{"trailing response", `{"done":true} {}`, "content after JSON frame"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
			_, _, err := c.Chat(context.Background(), "m", nil, nil, Deterministic(8, 8192))
			if tc.wantError == "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("error = %v, want %q", err, tc.wantError)
			}
		})
	}
}

func TestPullRejectsMalformedAndIncompleteStreams(t *testing.T) {
	t.Setenv("OLLAMA_MODELS", t.TempDir())
	for _, tc := range []struct {
		name, body, want string
	}{
		{"malformed", "{\n", "pull frame"},
		{"early EOF", `{"status":"downloading","total":10,"completed":5}` + "\n", "before a success receipt"},
		{"after success", `{"status":"success"}` + "\n" + `{"status":"extra"}` + "\n", "after the terminal frame"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := pullFixtureClient(srv)
			if err := c.Pull(context.Background(), "m", nil); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

// fitr had no disk awareness at all: `fitr run <model> --pull` streamed
// gigabytes with no idea how much room was left, and a pasted Hugging Face
// reference pulls without even asking for --pull. A measurement tool that
// bricks the machine it was measuring has not made an honest trade.
func TestPullRefusesWhatWillNotFit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OLLAMA_MODELS", dir)
	budget := diskspace.Budget{Known: true, Free: 4 << 20, Reserve: 5 << 20}
	c := &Client{pullBudget: func(path string) diskspace.Budget {
		if path != dir {
			t.Fatalf("probed %q, want model volume %q", path, dir)
		}
		return budget
	}}
	// The requested layer alone fits. It cannot consume the reserve.
	err := c.checkPullRoom(1 << 20)
	if err == nil {
		t.Fatal("a pull below the volume reserve was allowed")
	}
	for _, want := range []string{
		"1048576 bytes for this layer", "4194304 bytes free", "5242880 bytes in reserve", "OLLAMA_MODELS",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("diagnostic is missing %q: %v", want, err)
		}
	}
	// The exact boundary is allowed.
	budget.Free = 6 << 20
	if err := c.checkPullRoom(1 << 20); err != nil {
		t.Errorf("a 1 MB pull was refused: %v", err)
	}
	// A size the server never reported is not a reason to refuse.
	if err := c.checkPullRoom(0); err != nil {
		t.Errorf("an unreported size must not block the pull: %v", err)
	}
	budget = diskspace.Budget{}
	if err := c.checkPullRoom(1 << 20); err != nil {
		t.Errorf("an unreadable volume must not be treated as out of space: %v", err)
	}
}

// The model store is the volume that matters, not fitr's results directory and
// not the working directory. OLLAMA_MODELS moves it.
func TestModelStoreDirFollowsTheRuntime(t *testing.T) {
	t.Setenv("OLLAMA_MODELS", filepath.Join("some", "other", "volume"))
	if got := modelStoreDir(); got != filepath.Join("some", "other", "volume") {
		t.Errorf("modelStoreDir = %q, want the OLLAMA_MODELS override", got)
	}
	t.Setenv("OLLAMA_MODELS", "")
	if got := modelStoreDir(); got == "" || !strings.Contains(got, ".ollama") {
		t.Errorf("default model store = %q, want the runtime's own path", got)
	}
}

func TestClientIdentityConstructionVersionAndAcceleration(t *testing.T) {
	t.Setenv("OLLAMA_BASE_URL", "http://127.0.0.1:9999/")
	c := New()
	if c.Name() != "ollama" || c.URL() != "http://127.0.0.1:9999" {
		t.Fatalf("client identity = %q %q", c.Name(), c.URL())
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/version" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"version":"0.99.1"}`)
	}))
	defer srv.Close()
	c.BaseURL, c.HTTP = srv.URL, srv.Client()
	if got := c.Version(context.Background()); got != "0.99.1" {
		t.Fatalf("server version = %q", got)
	}

	root := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("LOCALAPPDATA", root)
	} else {
		t.Setenv("HOME", root)
	}
	path := filepath.Join(root, "Ollama", "server.log")
	if runtime.GOOS != "windows" {
		path = filepath.Join(root, ".ollama", "logs", "server.log")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("library=cpu\nlibrary=cuda\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The file above is not open in a process bound to this endpoint. The
	// httptest server is this process and may hold unrelated logs, so the
	// probe targets a port nothing is listening on.
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dead := closed.Addr().String()
	closed.Close()
	c.BaseURL = "http://" + dead
	if got := c.Accel(context.Background()); got != "" {
		t.Fatalf("unbound server log produced acceleration %q", got)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if got := c.Accel(cancelled); got != "" {
		t.Fatalf("cancelled acceleration probe = %q", got)
	}
}

func TestNativeHTTPErrorIsBoundedAndStopAllUnloadsResidents(t *testing.T) {
	resp := &http.Response{
		StatusCode: http.StatusBadRequest,
		Status:     "400 Bad Request",
		Body:       io.NopCloser(strings.NewReader(`{"error":"model unavailable"}`)),
	}
	if err := nativeHTTPError(resp); err == nil || !strings.Contains(err.Error(), "model unavailable") {
		t.Fatalf("native HTTP error = %v", err)
	}

	resident := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ps":
			if resident {
				fmt.Fprint(w, `{"models":[{"name":"model","size":1024,"size_vram":1024}]}`)
			} else {
				fmt.Fprint(w, `{"models":[]}`)
			}
		case "/api/generate":
			resident = false
			fmt.Fprint(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	left, err := c.StopAll(context.Background())
	if err != nil || len(left) != 0 || resident {
		t.Fatalf("StopAll = %v, %v, resident=%v", left, err, resident)
	}
}

func TestNewRefusesRedirects(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("ollama client followed redirect")
	}))
	defer target.Close()
	redir := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusFound))
	defer redir.Close()
	c := New()
	c.BaseURL = redir.URL
	if c.Reachable(context.Background()) {
		t.Fatal("New() ollama client followed HTTP redirect")
	}
}

func TestGenerateAndChatSeparateThinkingChannel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/generate":
			fmt.Fprintln(w, `{"response":"","thinking":"step1 ","done":false}`)
			fmt.Fprintln(w, `{"response":"OK","thinking":"step2","done":true,"done_reason":"stop","eval_count":5,"prompt_eval_count":3,"eval_duration":1000000}`)
		case "/api/chat":
			fmt.Fprint(w, `{"message":{"role":"assistant","content":"hi","thinking":"chat-trace"},"done":true,"done_reason":"stop","eval_count":4,"prompt_eval_count":2}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	text, gm, err := c.Generate(context.Background(), "m", "hi", Deterministic(32, 8192))
	if err != nil || text != "OK" || gm.ThinkingText != "step1 step2" || gm.ThinkingChars != len("step1 step2") {
		t.Fatalf("Generate got text=%q gm=%+v err=%v", text, gm, err)
	}
	msg, cm, err := c.Chat(context.Background(), "m", []Message{{Role: "user", Content: "hi"}}, nil, Deterministic(32, 8192))
	if err != nil || msg.Content != "hi" || msg.Thinking != "chat-trace" || cm.ThinkingChars != len("chat-trace") {
		t.Fatalf("Chat got msg=%+v cm=%+v err=%v", msg, cm, err)
	}
}
