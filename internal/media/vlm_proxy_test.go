package media

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type upstreamCapture struct {
	mu   sync.Mutex
	auth string
	body map[string]any
	path string
}

func newUpstream(t *testing.T, status int, reply string) (*httptest.Server, *upstreamCapture) {
	t.Helper()
	cap := &upstreamCapture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		cap.mu.Lock()
		cap.auth, cap.path = r.Header.Get("Authorization"), r.URL.Path
		_ = json.Unmarshal(raw, &cap.body)
		cap.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv, cap
}

func post(t *testing.T, p *VLMProxy, token, path, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, p.URL()+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

func TestVLMProxyInjectsFieldsAndSwapsKey(t *testing.T) {
	up, cap := newUpstream(t, 200, `{"choices":[{"message":{"content":"ok"}}]}`)
	p, err := StartVLMProxy(VLMProxyConfig{UpstreamBaseURL: up.URL + "/v1/", APIKey: "real-key",
		Inject: map[string]any{"enable_thinking": false}})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	status, body := post(t, p, p.Token(), "/chat/completions", `{"model":"m","enable_thinking":true,"max_tokens":50}`)
	if status != 200 || !strings.Contains(body, `"ok"`) {
		t.Fatalf("status=%d body=%s", status, body)
	}
	if cap.auth != "Bearer real-key" || cap.path != "/v1/chat/completions" {
		t.Fatalf("upstream saw auth=%q path=%q", cap.auth, cap.path)
	}
	if cap.body["enable_thinking"] != false || cap.body["model"] != "m" || cap.body["max_tokens"] != float64(50) {
		t.Fatalf("upstream body = %v", cap.body)
	}
	if s := p.Stats(); s.Calls != 1 || s.RequestBytes == 0 || s.BudgetExceeded {
		t.Fatalf("stats = %+v", s)
	}
}

func TestVLMProxyRejectsWrongTokenAndPaths(t *testing.T) {
	up, cap := newUpstream(t, 200, `{}`)
	p, _ := StartVLMProxy(VLMProxyConfig{UpstreamBaseURL: up.URL, APIKey: "k"})
	defer p.Close()
	if status, _ := post(t, p, "wrong", "/chat/completions", `{}`); status != http.StatusUnauthorized {
		t.Errorf("wrong token status = %d", status)
	}
	if status, _ := post(t, p, "", "/chat/completions", `{}`); status != http.StatusUnauthorized {
		t.Errorf("missing token status = %d", status)
	}
	if status, _ := post(t, p, p.Token(), "/models", `{}`); status != http.StatusNotFound {
		t.Errorf("other path status = %d", status)
	}
	if status, _ := post(t, p, p.Token(), "/chat/completions", `not json`); status != http.StatusBadRequest {
		t.Errorf("bad json status = %d", status)
	}
	if cap.path != "" {
		t.Errorf("rejected requests must not reach upstream, saw %q", cap.path)
	}
}

func TestVLMProxyBudgetAndSizeLimit(t *testing.T) {
	up, _ := newUpstream(t, 200, `{}`)
	p, _ := StartVLMProxy(VLMProxyConfig{UpstreamBaseURL: up.URL, APIKey: "k", MaxCalls: 2, MaxBodyBytes: 64})
	defer p.Close()
	for i := 0; i < 2; i++ {
		if status, _ := post(t, p, p.Token(), "/chat/completions", `{"a":1}`); status != 200 {
			t.Fatalf("call %d status = %d", i, status)
		}
	}
	if status, _ := post(t, p, p.Token(), "/chat/completions", `{"a":1}`); status != http.StatusTooManyRequests {
		t.Errorf("third call status = %d, want 429", status)
	}
	big := `{"a":"` + strings.Repeat("x", 200) + `"}`
	if status, _ := post(t, p, p.Token(), "/chat/completions", big); status != http.StatusRequestEntityTooLarge {
		t.Errorf("oversize status = %d, want 413", status)
	}
	if s := p.Stats(); s.Calls != 2 || s.Rejected != 1 || !s.BudgetExceeded {
		t.Fatalf("stats = %+v", s)
	}
}

func TestVLMProxyPassesUpstreamErrorStatus(t *testing.T) {
	up, _ := newUpstream(t, 422, `{"error":"image invalid"}`)
	p, _ := StartVLMProxy(VLMProxyConfig{UpstreamBaseURL: up.URL, APIKey: "k"})
	defer p.Close()
	status, body := post(t, p, p.Token(), "/chat/completions", `{}`)
	if status != 422 || !strings.Contains(body, "image invalid") {
		t.Fatalf("status=%d body=%s", status, body)
	}
	if s := p.Stats(); s.UpstreamErrors != 0 {
		t.Fatalf("a 4xx content rejection is not an outage: %+v", s)
	}
}

func TestStartVLMProxyNeedsUpstream(t *testing.T) {
	if _, err := StartVLMProxy(VLMProxyConfig{}); err == nil {
		t.Fatal("expected an error without an upstream URL")
	}
}
