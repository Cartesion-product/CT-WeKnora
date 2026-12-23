package media

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// VLMProxyConfig describes one deep-analysis run's view of the knowledge base's
// vision model. The rea-video child process only ever sees the proxy's loopback
// address and a throwaway token; the real endpoint, API key and any request
// fields rea-video cannot set itself stay here in the worker.
type VLMProxyConfig struct {
	UpstreamBaseURL string
	APIKey          string
	// Inject is merged into every request body, overriding what the child sent.
	// Used to switch off model thinking (e.g. {"enable_thinking": false}).
	Inject map[string]any
	// MaxCalls bounds model requests for this run; 0 means unlimited. Calls over
	// the budget get 429, which rea-video treats as the service being down and
	// stops asking after two in a row, so the run degrades instead of looping.
	MaxCalls     int
	MaxBodyBytes int64
	Client       *http.Client
}

type VLMProxyStats struct {
	Calls          int64 `json:"calls"`
	Rejected       int64 `json:"rejected"`
	UpstreamErrors int64 `json:"upstream_errors"`
	RequestBytes   int64 `json:"request_bytes"`
	BudgetExceeded bool  `json:"budget_exceeded"`
}

type VLMProxy struct {
	cfg      VLMProxyConfig
	token    string
	listener net.Listener
	server   *http.Server

	calls, rejected, upstreamErrors, requestBytes atomic.Int64
	budgetExceeded                                atomic.Bool
}

// StartVLMProxy listens on a random loopback port. The caller must Close it
// when the rea-video process exits.
func StartVLMProxy(cfg VLMProxyConfig) (*VLMProxy, error) {
	if strings.TrimSpace(cfg.UpstreamBaseURL) == "" {
		return nil, errors.New("vlm proxy needs an upstream base URL")
	}
	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = 32 << 20
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: 200 * time.Second}
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &VLMProxy{cfg: cfg, token: hex.EncodeToString(raw), listener: listener}
	mux := http.NewServeMux()
	mux.HandleFunc("/chat/completions", p.handle)
	p.server = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = p.server.Serve(listener) }()
	return p, nil
}

// URL is what REA_VLM_BASE_URL should be set to.
func (p *VLMProxy) URL() string { return "http://" + p.listener.Addr().String() }

// Token is what REA_VLM_API_KEY should be set to. Without it, any other process
// in the container could spend the real key through this port.
func (p *VLMProxy) Token() string { return p.token }

func (p *VLMProxy) Stats() VLMProxyStats {
	return VLMProxyStats{Calls: p.calls.Load(), Rejected: p.rejected.Load(),
		UpstreamErrors: p.upstreamErrors.Load(), RequestBytes: p.requestBytes.Load(),
		BudgetExceeded: p.budgetExceeded.Load()}
}

func (p *VLMProxy) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return p.server.Shutdown(ctx)
}

func (p *VLMProxy) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if subtle.ConstantTimeCompare([]byte(got), []byte(p.token)) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, p.cfg.MaxBodyBytes))
	if err != nil {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		http.Error(w, "request body is not a JSON object", http.StatusBadRequest)
		return
	}
	// Count the call before forwarding so concurrent shot workers cannot all
	// slip past the budget together.
	if n := p.calls.Add(1); p.cfg.MaxCalls > 0 && n > int64(p.cfg.MaxCalls) {
		p.calls.Add(-1)
		p.rejected.Add(1)
		p.budgetExceeded.Store(true)
		http.Error(w, "vision model call budget exhausted for this video", http.StatusTooManyRequests)
		return
	}
	for k, v := range p.cfg.Inject {
		doc[k] = v
	}
	out, err := json.Marshal(doc)
	if err != nil {
		http.Error(w, "cannot encode request", http.StatusInternalServerError)
		return
	}
	p.requestBytes.Add(int64(len(out)))
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost,
		strings.TrimRight(p.cfg.UpstreamBaseURL, "/")+"/chat/completions", bytes.NewReader(out))
	if err != nil {
		http.Error(w, "bad upstream URL", http.StatusBadGateway)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)
	resp, err := p.cfg.Client.Do(req)
	if err != nil {
		p.upstreamErrors.Add(1)
		http.Error(w, fmt.Sprintf("vision model unreachable: %v", err), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		p.upstreamErrors.Add(1)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(resp.Body, 16<<20))
}
