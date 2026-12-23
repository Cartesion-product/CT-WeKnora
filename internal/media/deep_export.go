package media

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"sort"
	"strings"

	"github.com/Tencent/WeKnora/internal/types"
)

// ShotPrompt is one shot's suggested prompt, composed from what the analysis
// already says. Order follows the design: subject, action, scene, composition,
// camera. A dimension that is not applicable or could not be read contributes
// nothing; the prompt never fills a gap with an invented detail.
func ShotPrompt(shot types.VideoAnalysisShot) string {
	var parts []string
	for _, dim := range types.VideoShotDimensions {
		if text := dimensionText(shot.Dimensions[dim]); text != "" {
			parts = append(parts, text)
		}
	}
	if shot.Camera != "" {
		parts = append(parts, "镜头运动："+shot.Camera)
	}
	if len(parts) == 0 && strings.TrimSpace(shot.Description) != "" {
		parts = append(parts, strings.TrimSpace(shot.Description))
	}
	return strings.Join(parts, "，")
}

// dimensionText flattens what the model saw, in a stable key order. Measured
// values are left out of prompts: they describe the original footage's numbers,
// not something a prompt can ask for.
func dimensionText(d types.VideoDimension) string {
	keys := make([]string, 0, len(d.Seen))
	for k := range d.Seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		if v, ok := d.Seen[k].(string); ok && strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return strings.Join(out, "；")
}

func clock(ms int64) string {
	s := ms / 1000
	return fmt.Sprintf("%02d:%02d.%d", s/60, s%60, (ms%1000)/100)
}

// DeepExport is what the report is rendered from: the stored analysis plus
// the file name to title it with.
type DeepExport struct {
	Title    string
	Analysis *types.VideoAnalysis
}

// Markdown renders a plain, readable report. Model text is included as written;
// Markdown has no executable content, and the HTML form escapes it.
func (e DeepExport) Markdown() string {
	a := e.Analysis
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", oneLine(e.Title))
	fmt.Fprintf(&b, "时长 %s · %d 个镜头 · 节奏 %s（平均 %.1f 秒，每分钟 %.1f 次切镜）\n\n",
		clock(a.DurationMS), len(a.Shots), a.Pacing.Class, a.Pacing.AvgShotS, a.Pacing.CutsPerMinute)
	if o := a.Overview; o != nil {
		b.WriteString("## 总览\n\n")
		if o.Summary != "" {
			fmt.Fprintf(&b, "%s\n\n", o.Summary)
		}
		if o.Hook != "" {
			fmt.Fprintf(&b, "- 开场：%s\n", o.Hook)
		}
		if o.Style != "" {
			fmt.Fprintf(&b, "- 风格：%s\n", o.Style)
		}
		for _, h := range o.Highlights {
			fmt.Fprintf(&b, "- 亮点：%s\n", h)
		}
		b.WriteString("\n")
	}
	if len(a.Missing) > 0 {
		b.WriteString("## 待确认\n\n")
		b.WriteString("系统自己标出的疑点：某个镜头的某一维模型没能读出来，或全片摘要没有生成。需要时对照原片判断；补全这些项请重新解析。\n\n")
		for _, g := range a.Missing {
			fmt.Fprintf(&b, "- %s（镜头 %d）：%s\n", g.Kind, g.Shot, g.Reason)
		}
		b.WriteString("\n")
	}
	b.WriteString("## 分镜\n\n")
	for _, s := range a.Shots {
		fmt.Fprintf(&b, "### 镜头 %d · %s–%s\n\n", s.Index, clock(s.StartMS), clock(s.EndMS))
		var facts []string
		if s.Production != "" {
			facts = append(facts, "制作方式："+nameOf(productionNames, s.Production))
		}
		if s.Transition != "" {
			facts = append(facts, "转场："+nameOf(transitionNames, s.Transition))
		}
		if s.Camera != "" {
			facts = append(facts, "运镜："+nameOf(cameraNames, s.Camera))
		}
		if len(facts) > 0 {
			fmt.Fprintf(&b, "%s\n\n", strings.Join(facts, " · "))
		}
		if s.Description != "" {
			fmt.Fprintf(&b, "%s\n\n", s.Description)
		}
		for _, dim := range types.VideoShotDimensions {
			d := s.Dimensions[dim]
			switch {
			case dimensionText(d) != "":
				fmt.Fprintf(&b, "- %s（看图）：%s\n", dim, dimensionText(d))
			case d.NotApplicable != "":
				fmt.Fprintf(&b, "- %s：不适用（%s）\n", dim, d.NotApplicable)
			case d.Unavailable != "":
				fmt.Fprintf(&b, "- %s：未能读取（%s）\n", dim, d.Unavailable)
			}
		}
		if p := ShotPrompt(s); p != "" {
			fmt.Fprintf(&b, "\n提示词：%s\n", p)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "---\n解析版本 %s · 模型 %s · 引擎 %s\n", a.ProcessorVersion, a.Model, a.EngineCommit)
	return b.String()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// HTML renders the same report as one self-contained page: no scripts, no
// external requests. Every model- or user-supplied string is escaped.
func (e DeepExport) HTML() string {
	md := e.Markdown()
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\">")
	b.WriteString("<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'\">")
	fmt.Fprintf(&b, "<title>%s</title>", html.EscapeString(oneLine(e.Title)))
	b.WriteString("<style>body{font:14px/1.6 system-ui,sans-serif;max-width:760px;margin:24px auto;padding:0 16px;color:#222}")
	b.WriteString("h1{font-size:22px}h2{font-size:18px;margin-top:28px}h3{font-size:15px;margin-top:20px}")
	b.WriteString("li{margin:2px 0}hr{border:0;border-top:1px solid #ddd;margin:24px 0}p{margin:8px 0}</style></head><body>")
	inList := false
	closeList := func() {
		if inList {
			b.WriteString("</ul>")
			inList = false
		}
	}
	for _, line := range strings.Split(md, "\n") {
		switch {
		case strings.HasPrefix(line, "# "):
			closeList()
			fmt.Fprintf(&b, "<h1>%s</h1>", html.EscapeString(line[2:]))
		case strings.HasPrefix(line, "## "):
			closeList()
			fmt.Fprintf(&b, "<h2>%s</h2>", html.EscapeString(line[3:]))
		case strings.HasPrefix(line, "### "):
			closeList()
			fmt.Fprintf(&b, "<h3>%s</h3>", html.EscapeString(line[4:]))
		case strings.HasPrefix(line, "- "):
			if !inList {
				b.WriteString("<ul>")
				inList = true
			}
			fmt.Fprintf(&b, "<li>%s</li>", html.EscapeString(line[2:]))
		case line == "---":
			closeList()
			b.WriteString("<hr>")
		case strings.TrimSpace(line) == "":
			closeList()
		default:
			closeList()
			fmt.Fprintf(&b, "<p>%s</p>", html.EscapeString(line))
		}
	}
	closeList()
	b.WriteString("</body></html>")
	return b.String()
}

// Frame is one keyframe image for the ZIP, named by shot.
type Frame struct {
	Shot int
	Data []byte
}

// MaxExportFrames bounds the ZIP: one frame per shot at most.
const MaxExportFrames = 200

// Zip packs the report, the structured JSON and the frames. VIDEO.md is the
// entry point and says what each file is.
func (e DeepExport) Zip(w io.Writer, frames []Frame) error {
	zw := zip.NewWriter(w)
	add := func(name string, data []byte) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	}
	raw, err := json.MarshalIndent(e.Analysis, "", "  ")
	if err != nil {
		return err
	}
	index := fmt.Sprintf("# %s\n\n- report.md：可读报告\n- report.html：同一份报告的独立网页\n- analysis.json：结构化解析结果（%s）\n- frames/：每个镜头的关键帧\n",
		oneLine(e.Title), e.Analysis.Schema)
	for _, f := range []struct {
		name string
		data []byte
	}{{"VIDEO.md", []byte(index)}, {"report.md", []byte(e.Markdown())}, {"report.html", []byte(e.HTML())}, {"analysis.json", raw}} {
		if err := add(f.name, f.data); err != nil {
			return err
		}
	}
	if len(frames) > MaxExportFrames {
		frames = frames[:MaxExportFrames]
	}
	for _, fr := range frames {
		if err := add(fmt.Sprintf("frames/shot-%03d.jpg", fr.Shot), fr.Data); err != nil {
			return err
		}
	}
	return zw.Close()
}

// ZipBytes is Zip into memory, for tests and small exports.
func (e DeepExport) ZipBytes(frames []Frame) ([]byte, error) {
	var buf bytes.Buffer
	if err := e.Zip(&buf, frames); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
