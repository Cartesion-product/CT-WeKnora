package service

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

// A model whose catalog entry has a thinking switch, so the probe sends it.
func probeModel(url string) *types.Model {
	return &types.Model{Name: "deepseek-v4.1-flash-1017", Source: types.ModelSourceRemote,
		Parameters: types.ModelParameters{BaseURL: url, APIKey: "sk-secret-key", Provider: "deepseek"}}
}

func checkStatus(res DeepProbeResult, key string) string {
	for _, c := range res.Checks {
		if c.Key == key {
			return c.Status
		}
	}
	return "missing"
}

func reply(w http.ResponseWriter, content, reasoning string) {
	msg := map[string]any{"content": content}
	if reasoning != "" {
		msg["reasoning_content"] = reasoning
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": msg}}})
}

func TestProbeReportsAWorkingEndpoint(t *testing.T) {
	var images int
	var sawKey, sawSwitch bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawKey = r.Header.Get("Authorization") == "Bearer sk-secret-key"
		raw, _ := io.ReadAll(r.Body)
		images = strings.Count(string(raw), `"type":"image_url"`)
		sawSwitch = strings.Contains(string(raw), "thinking") || strings.Contains(string(raw), "enable_thinking")
		reply(w, "红色 蓝色", "")
	}))
	defer srv.Close()

	res := ProbeDeepVisionModel(t.Context(), probeModel(srv.URL), nil)
	if !res.Ready {
		t.Fatalf("want ready, got %+v", res)
	}
	if images != 2 {
		t.Errorf("want two images in one request, sent %d", images)
	}
	if !sawKey {
		t.Error("the request must carry the model's key")
	}
	if !sawSwitch {
		t.Error("the request must carry the thinking switch for this model")
	}
	for _, k := range []string{"usable", "multi_image", "thinking_off"} {
		if checkStatus(res, k) != probeOK {
			t.Errorf("%s should be ok: %+v", k, res.Checks)
		}
	}
}

func TestProbeSaysWhenOnlyOneImageWasSeen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reply(w, "红色", "") }))
	defer srv.Close()
	res := ProbeDeepVisionModel(t.Context(), probeModel(srv.URL), nil)
	if res.Ready || checkStatus(res, "multi_image") != probeFail || checkStatus(res, "usable") != probeOK {
		t.Fatalf("one colour is a multi-image failure, got %+v", res)
	}
}

func TestProbeBlamesTheThinkingSwitchWhenOnlyThatIsRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), "thinking") {
			http.Error(w, `{"error":"unknown field thinking"}`, http.StatusBadRequest)
			return
		}
		reply(w, "red blue", "")
	}))
	defer srv.Close()
	res := ProbeDeepVisionModel(t.Context(), probeModel(srv.URL), nil)
	if res.Ready || checkStatus(res, "thinking_off") != probeFail || checkStatus(res, "multi_image") != probeOK {
		t.Fatalf("only the switch should be blamed, got %+v", res)
	}
}

func TestProbeWarnsButDoesNotBlockWhenThinkingStaysOn(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reply(w, "红 蓝", "let me think") }))
	defer srv.Close()
	res := ProbeDeepVisionModel(t.Context(), probeModel(srv.URL), nil)
	if !res.Ready || checkStatus(res, "thinking_off") != probeWarn {
		t.Fatalf("lingering reasoning is a warning, got %+v", res)
	}
}

func TestProbeFailsClearlyWithoutAnEndpointAndNeverEchoesTheKey(t *testing.T) {
	res := ProbeDeepVisionModel(t.Context(), &types.Model{Name: "x"}, nil)
	if res.Ready || checkStatus(res, "usable") != probeFail {
		t.Fatalf("no endpoint must fail, got %+v", res)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer srv.Close()
	res = ProbeDeepVisionModel(t.Context(), probeModel(srv.URL), nil)
	out, _ := json.Marshal(res)
	if res.Ready || strings.Contains(string(out), "sk-secret-key") {
		t.Fatalf("a 401 must fail without leaking the key: %s", out)
	}
}
