package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
)

// DeepProbeResult is what the settings page shows after "check this model".
// Each check is reported on its own so a failure says which requirement the
// endpoint does not meet, not just that the call failed.
type DeepProbeResult struct {
	Ready     bool             `json:"ready"`
	Checks    []DeepProbeCheck `json:"checks"`
	LatencyMS int64            `json:"latency_ms"`
}

type DeepProbeCheck struct {
	// Key is stable for the UI: usable, multi_image, thinking_off.
	Key string `json:"key"`
	// Status is ok, warn or fail. Warn does not block deep analysis.
	Status string `json:"status"`
	// Detail is a short, key-free note from the endpoint or from us.
	Detail string `json:"detail,omitempty"`
}

const (
	probeOK   = "ok"
	probeWarn = "warn"
	probeFail = "fail"
)

// ProbeDeepVisionModel sends one real request shaped like a deep-analysis call:
// two images in one message, with the vendor's switch for turning thinking off.
// Deep analysis depends on all three (the endpoint answers, it takes several
// images at once, it accepts the thinking switch), and each of them has failed
// on real endpoints. It costs one model call, so it only runs on request.
//
// Only the model side is covered. Whether the media worker has rea-video
// installed is invisible from here, since the worker is a separate container.
func ProbeDeepVisionModel(ctx context.Context, model *types.Model, client *http.Client) DeepProbeResult {
	started := time.Now()
	res := DeepProbeResult{}
	finish := func() DeepProbeResult {
		res.LatencyMS = time.Since(started).Milliseconds()
		res.Ready = true
		for _, c := range res.Checks {
			if c.Status == probeFail {
				res.Ready = false
			}
		}
		return res
	}
	add := func(key, status, detail string) {
		res.Checks = append(res.Checks, DeepProbeCheck{Key: key, Status: status, Detail: detail})
	}

	base := strings.TrimSpace(model.Parameters.BaseURL)
	if base == "" || strings.TrimSpace(model.Parameters.APIKey) == "" {
		add("usable", probeFail, "no_endpoint")
		return finish()
	}
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}

	off := thinkingOffFields(model)
	status, body, err := postProbe(ctx, client, base, model.Parameters.APIKey, model.Name, off)
	if err != nil {
		add("usable", probeFail, err.Error())
		return finish()
	}
	// A rejection with the switch on the wire is ambiguous: retry without it so
	// the report can say which of the two the endpoint objects to.
	if status == http.StatusBadRequest && len(off) > 0 {
		plainStatus, plainBody, plainErr := postProbe(ctx, client, base, model.Parameters.APIKey, model.Name, nil)
		if plainErr == nil && plainStatus == http.StatusOK && answered(plainBody) {
			add("usable", probeOK, "")
			add("multi_image", probeOK, "")
			add("thinking_off", probeFail, snippet(body))
			return finish()
		}
		status, body = plainStatus, plainBody
	}
	if status != http.StatusOK {
		add("usable", probeFail, fmt.Sprintf("http_%d: %s", status, snippet(body)))
		return finish()
	}
	add("usable", probeOK, "")

	switch text := answerText(body); {
	case text == "":
		add("multi_image", probeFail, "empty_answer")
	case mentionsBothColours(text):
		add("multi_image", probeOK, "")
	default:
		// Answered, but did not name both pictures: it probably saw only one.
		add("multi_image", probeFail, snippet([]byte(text)))
	}

	switch {
	case len(off) == 0:
		// Nothing to switch off. Not a failure, but deep runs may be slower.
		add("thinking_off", probeWarn, "no_switch")
	case hasReasoning(body):
		add("thinking_off", probeWarn, "still_thinking")
	default:
		add("thinking_off", probeOK, "")
	}
	return finish()
}

func postProbe(ctx context.Context, client *http.Client, base, key, model string, extra map[string]any) (int, []byte, error) {
	doc := map[string]any{
		"model": model, "max_tokens": 64, "temperature": 0,
		"messages": []any{map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "text", "text": "第一张和第二张图片各是什么颜色？只回答两个颜色名，先第一张后第二张。"},
			map[string]any{"type": "image_url", "image_url": map[string]any{"url": solidPNG(color.RGBA{R: 220, A: 255})}},
			map[string]any{"type": "image_url", "image_url": map[string]any{"url": solidPNG(color.RGBA{B: 220, A: 255})}},
		}}},
	}
	for k, v := range extra {
		doc[k] = v
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return 0, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return 0, nil, fmt.Errorf("bad_endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("unreachable")
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, out, nil
}

// solidPNG is a 96x96 flat-colour data URL: large enough that endpoints with a
// minimum image size accept it, small enough to cost next to nothing.
func solidPNG(c color.RGBA) string {
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	for y := 0; y < 96; y++ {
		for x := 0; x < 96; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

type probeChoice struct {
	Message struct {
		Content          any    `json:"content"`
		ReasoningContent string `json:"reasoning_content"`
		Reasoning        string `json:"reasoning"`
	} `json:"message"`
}

func firstChoice(body []byte) (probeChoice, bool) {
	var doc struct {
		Choices []probeChoice `json:"choices"`
	}
	if json.Unmarshal(body, &doc) != nil || len(doc.Choices) == 0 {
		return probeChoice{}, false
	}
	return doc.Choices[0], true
}

func answerText(body []byte) string {
	c, ok := firstChoice(body)
	if !ok {
		return ""
	}
	if s, ok := c.Message.Content.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func answered(body []byte) bool { return answerText(body) != "" }

func hasReasoning(body []byte) bool {
	c, ok := firstChoice(body)
	return ok && (strings.TrimSpace(c.Message.ReasoningContent) != "" || strings.TrimSpace(c.Message.Reasoning) != "")
}

// mentionsBothColours accepts the colour in either language; the prompt is in
// Chinese but endpoints answer in whatever they like.
func mentionsBothColours(text string) bool {
	t := strings.ToLower(text)
	red := strings.Contains(t, "red") || strings.Contains(t, "红")
	blue := strings.Contains(t, "blue") || strings.Contains(t, "蓝")
	return red && blue
}

// snippet keeps an upstream message short for display. It never includes the
// request, so the key cannot appear in it.
func snippet(b []byte) string {
	s := strings.Join(strings.Fields(string(b)), " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "…"
	}
	return s
}
