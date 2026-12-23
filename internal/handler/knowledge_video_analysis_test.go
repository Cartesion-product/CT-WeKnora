package handler

import (
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func analysisFixture(n int) (*types.VideoAnalysis, []types.VideoSegment) {
	a := &types.VideoAnalysis{Schema: types.VideoAnalysisSchema, DurationMS: int64(n) * 1000}
	var segs []types.VideoSegment
	for i := 1; i <= n; i++ {
		dims := map[string]types.VideoDimension{}
		for _, d := range types.VideoShotDimensions {
			dims[d] = types.VideoDimension{Measured: map[string]any{"k": "v"}}
		}
		a.Shots = append(a.Shots, types.VideoAnalysisShot{Index: i, StartMS: int64(i-1) * 1000, EndMS: int64(i) * 1000, Dimensions: dims})
		segs = append(segs, types.VideoSegment{ID: "seg" + string(rune('0'+i))})
	}
	return a, segs
}

func TestAnalysisPageIsPagedAndLinksSegmentsAndThumbnails(t *testing.T) {
	a, segs := analysisFixture(5)
	thumbs := map[string]string{"seg2": "frame2"}

	first := buildVideoAnalysisPage("run1", a, segs, thumbs, 0, 2)
	if len(first.Shots) != 2 || first.NextOffset == nil || *first.NextOffset != 2 || first.ShotCount != 5 {
		t.Fatalf("first page wrong: %+v", first)
	}
	if first.Shots[1].SegmentID != "seg2" || first.Shots[1].ThumbnailID != "frame2" || first.Shots[0].ThumbnailID != "" {
		t.Fatalf("shots not linked to segments/thumbnails: %+v", first.Shots)
	}

	last := buildVideoAnalysisPage("run1", a, segs, thumbs, 4, 2)
	if len(last.Shots) != 1 || last.NextOffset != nil || last.Shots[0].Index != 5 {
		t.Fatalf("last page wrong: %+v", last)
	}

	past := buildVideoAnalysisPage("run1", a, segs, thumbs, 99, 2)
	if len(past.Shots) != 0 || past.NextOffset != nil {
		t.Fatalf("offset past the end must be an empty page: %+v", past)
	}
}

// The pending list must cover the whole video even when only one page of shots
// is returned, otherwise the "to confirm" badge would undercount.
func TestAnalysisPagePendingCoversAllShots(t *testing.T) {
	a, segs := analysisFixture(4)
	d := a.Shots[3].Dimensions["subject"]
	d.Unavailable = "model call failed"
	a.Shots[3].Dimensions["subject"] = d
	a.Missing = []types.VideoAnalysisGap{{Kind: "overview", Reason: "model returned no usable overview"}}

	page := buildVideoAnalysisPage("run1", a, segs, nil, 0, 1)
	if len(page.Shots) != 1 {
		t.Fatalf("want one shot on the page, got %d", len(page.Shots))
	}
	if len(page.Pending) != 2 {
		t.Fatalf("pending must include the gap and the shot-4 dimension: %+v", page.Pending)
	}
	var found bool
	for _, p := range page.Pending {
		if p.Kind == "dimension_unavailable" && p.Shot == 4 && p.Dimension == "subject" && p.Reason != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("unavailable dimension missing from pending: %+v", page.Pending)
	}
}

func TestAnalysisPageHasNonNilSlices(t *testing.T) {
	a, segs := analysisFixture(1)
	page := buildVideoAnalysisPage("run1", a, segs, nil, 0, 10)
	if page.Pending == nil || page.Shots == nil {
		t.Fatal("slices must serialize as [] not null so the UI needs no null checks")
	}
}

func TestAnalysisPageCarriesAPromptOnlyWhereTheShotHasReadings(t *testing.T) {
	a, segs := analysisFixture(2)
	// Shot 1 has what the model saw; shot 2 has only measurements.
	a.Shots[0].Dimensions["subject"] = types.VideoDimension{Seen: map[string]any{"type": "设置页开关"}}
	page := buildVideoAnalysisPage("run1", a, segs, nil, 0, 10)
	if page.Shots[0].Prompt != "设置页开关" {
		t.Fatalf("shot 1 prompt = %q", page.Shots[0].Prompt)
	}
	if page.Shots[1].Prompt != "" {
		t.Fatalf("a shot with no readings must not get an invented prompt: %q", page.Shots[1].Prompt)
	}
}

func TestExportFileBaseCannotBreakTheHeader(t *testing.T) {
	cases := map[string]string{
		"演示.mp4":                          "演示",
		"a\"b\r\nSet-Cookie: x=1.mp4":     "abSet-Cookie x=1",
		"../../etc/passwd.mp4":            "....etcpasswd",
		"":                                "video-analysis",
		"///.mp4":                         "video-analysis",
		strings.Repeat("长", 200) + ".mp4": strings.Repeat("长", 80),
	}
	for in, want := range cases {
		if got := exportFileBase(in); got != want {
			t.Errorf("exportFileBase(%q) = %q, want %q", in, got, want)
		}
	}
}
