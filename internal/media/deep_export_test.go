package media

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func exportFixture() DeepExport {
	return DeepExport{Title: "演示 <b>x</b>.mp4", Analysis: &types.VideoAnalysis{
		Schema: "video_analysis.v1", ProcessorVersion: "p1", Model: "m", EngineCommit: "c1", DurationMS: 8000,
		Pacing:   types.VideoAnalysisPacing{Class: "steady", AvgShotS: 4, CutsPerMinute: 15},
		Overview: &types.VideoAnalysisOverview{Summary: "<script>alert(1)</script>", Hook: "开场点击"},
		Shots: []types.VideoAnalysisShot{
			{Index: 1, StartMS: 0, EndMS: 4000, Production: "screen_recording", Camera: "static",
				Dimensions: map[string]types.VideoDimension{
					"subject":     {Seen: map[string]any{"type": "设置页开关"}},
					"action":      {Seen: map[string]any{"verb": "点击"}},
					"scene":       {NotApplicable: "纯界面"},
					"composition": {Unavailable: "模型未返回"},
					"camera":      {Measured: map[string]any{"support": "fixed"}},
				}},
			{Index: 2, StartMS: 4000, EndMS: 8000, Description: "只有描述",
				Dimensions: map[string]types.VideoDimension{}},
		}}}
}

func TestShotPromptFollowsTheDesignOrderAndSkipsGaps(t *testing.T) {
	got := ShotPrompt(exportFixture().Analysis.Shots[0])
	if got != "设置页开关，点击，镜头运动：static" {
		t.Fatalf("prompt = %q", got)
	}
	// Not applicable and unavailable dimensions add nothing, and measured-only
	// values are not turned into prompt text.
	if strings.Contains(got, "纯界面") || strings.Contains(got, "fixed") {
		t.Fatalf("prompt must not carry gaps or measurements: %q", got)
	}
	// With no readings at all the description is the only honest source.
	if got := ShotPrompt(exportFixture().Analysis.Shots[1]); got != "只有描述" {
		t.Fatalf("fallback prompt = %q", got)
	}
}

func TestHTMLReportEscapesEverythingTheModelWrote(t *testing.T) {
	page := exportFixture().HTML()
	for _, bad := range []string{"<script>", "<b>x</b>"} {
		if strings.Contains(page, bad) {
			t.Fatalf("unescaped %q in report", bad)
		}
	}
	if !strings.Contains(page, "&lt;script&gt;") {
		t.Fatal("the model text should still be visible, escaped")
	}
	if !strings.Contains(page, "Content-Security-Policy") || strings.Contains(page, "src=") {
		t.Fatal("the page must declare no external loads")
	}
}

func TestZipHasTheDocumentedFilesAndBoundsFrames(t *testing.T) {
	frames := make([]Frame, MaxExportFrames+5)
	for i := range frames {
		frames[i] = Frame{Shot: i + 1, Data: []byte{0xff, 0xd8}}
	}
	raw, err := exportFixture().ZipBytes(frames)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{"VIDEO.md", "report.md", "report.html", "analysis.json", "frames/shot-001.jpg"} {
		if !names[want] {
			t.Errorf("zip is missing %s", want)
		}
	}
	if len(zr.File) != 4+MaxExportFrames {
		t.Errorf("frames should be capped at %d, zip has %d files", MaxExportFrames, len(zr.File))
	}
	for _, f := range zr.File {
		if f.Name == "VIDEO.md" {
			rc, _ := f.Open()
			body, _ := io.ReadAll(rc)
			rc.Close()
			if !strings.Contains(string(body), "video_analysis.v1") {
				t.Errorf("VIDEO.md should name the schema: %s", body)
			}
		}
	}
}

func TestReportNamesEngineLabelsAndKeepsUnknownOnes(t *testing.T) {
	e := exportFixture()
	e.Analysis.Shots[0].Production = "stop_motion"
	e.Analysis.Shots[0].Transition = "flash"
	e.Analysis.Shots[0].Camera = "planar_zoom_pan"
	e.Analysis.Shots[1].Production = "hologram_2030"
	md := e.Markdown()
	for _, want := range []string{"制作方式：定格动画", "转场：闪白", "运镜：平面推拉摇移", "制作方式：hologram_2030"} {
		if !strings.Contains(md, want) {
			t.Fatalf("report is missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "stop_motion") {
		t.Fatal("a known label must not leak into the report as its engine name")
	}
	// The prompt is for generation tools: it keeps the engine's own word.
	if got := ShotPrompt(e.Analysis.Shots[0]); !strings.Contains(got, "planar_zoom_pan") {
		t.Fatalf("prompt changed: %q", got)
	}
}

func TestPendingSectionExplainsItself(t *testing.T) {
	e := exportFixture()
	e.Analysis.Missing = []types.VideoAnalysisGap{{Kind: "overview", Reason: "模型调用失败"}}
	md := e.Markdown()
	if !strings.Contains(md, "## 待确认") || !strings.Contains(md, "重新解析") {
		t.Fatalf("pending section must say what it is and what to do:\n%s", md)
	}
}
