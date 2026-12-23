//go:build e2e

package media

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Run: REA_VIDEO_MODELS_DIR=<dir> REA_E2E_VIDEO=<mp4> go test ./internal/media -tags e2e -run TestE2E
// Runs the real pinned rea-video through the real proxy against a fake model
// endpoint. Needs REA_E2E_VIDEO (path) and rea-video on PATH.
func TestE2EReaVideoThroughProxy(t *testing.T) {
	video := os.Getenv("REA_E2E_VIDEO")
	if video == "" {
		t.Skip("REA_E2E_VIDEO not set")
	}
	var calls, withThinkingOff, images atomic.Int64
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var doc map[string]any
		_ = json.Unmarshal(raw, &doc)
		calls.Add(1)
		if doc["enable_thinking"] == false {
			withThinkingOff.Add(1)
		}
		images.Add(int64(strings.Count(string(raw), "image_url")))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"{}"}}]}`)
	}))
	defer up.Close()
	proxy, err := StartVLMProxy(VLMProxyConfig{UpstreamBaseURL: up.URL, APIKey: "real",
		Inject: map[string]any{"enable_thinking": false}, MaxCalls: 40})
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	out := t.TempDir()
	path, err := RunReaVideo(context.Background(), ReaVideoRunConfig{InputPath: video, OutDir: out,
		ModelsDir: os.Getenv("REA_VIDEO_MODELS_DIR"), VLMBaseURL: proxy.URL(), VLMToken: proxy.Token(),
		VLMModel: "fake", Timeout: 10 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	b, err := ParseReaBreakdown(raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("shots=%d calls=%d thinkingOff=%d images=%d stats=%+v", len(b.Shots), calls.Load(), withThinkingOff.Load(), images.Load(), proxy.Stats())
	if calls.Load() == 0 {
		t.Fatal("rea-video never called the model through the proxy")
	}
	if withThinkingOff.Load() != calls.Load() {
		t.Fatalf("only %d of %d upstream calls carried enable_thinking=false", withThinkingOff.Load(), calls.Load())
	}
}
