package media

import (
	"os"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func loadFixture(t *testing.T) *ReaBreakdown {
	t.Helper()
	data, err := os.ReadFile("testdata/rea_breakdown_3shots.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseReaBreakdown(data)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBuildAnalysisFromRealFixture(t *testing.T) {
	b := loadFixture(t)
	a := BuildAnalysis(b, "deepseek-v4.1-flash")
	if a.Schema != types.VideoAnalysisSchema || a.ProcessorVersion != DeepProcessorVersion ||
		a.EngineCommit != ReaVideoCommit || a.DurationMS != 10000 || len(a.Shots) != 3 {
		t.Fatalf("analysis = %+v", a)
	}
	if a.Pacing.Class != "steady" || a.Pacing.ShotCount != 3 {
		t.Fatalf("pacing = %+v", a.Pacing)
	}
	s := a.Shots[1]
	if s.StartMS != 3000 || s.EndMS != 7000 || s.Production != "code_render" ||
		s.Camera != "static_with_subject_motion" || s.Transition != "cut" {
		t.Fatalf("shot 2 = %+v", s)
	}
	if got := s.Dimensions["composition"].Measured["shot_size"]; got != "中景" {
		t.Fatalf("measured composition = %v", got)
	}
	if got := s.Dimensions["camera"].Measured["trajectory"]; got != "static" {
		t.Fatalf("measured camera trajectory = %v", got)
	}
	for _, k := range s.Keyframes {
		if k < s.StartMS || k >= s.EndMS {
			t.Fatalf("keyframe %d outside shot [%d,%d)", k, s.StartMS, s.EndMS)
		}
	}
}

func TestBuildAnalysisDropsBulkyArrays(t *testing.T) {
	a := BuildAnalysis(loadFixture(t), "m")
	check := func(where string, d types.VideoDimension) {
		for k, v := range d.Measured {
			if arr, ok := v.([]any); ok && len(arr) > 8 {
				t.Errorf("%s.%s stores a %d-element array", where, k, len(arr))
			}
		}
	}
	for _, s := range a.Shots {
		for k, d := range s.Dimensions {
			check(k, d)
		}
		for k, d := range s.Style {
			check(k, d)
		}
	}
}

// The fixture was produced without a vision model, so subject, action and
// scene are empty and Validate must refuse it rather than publish a report with
// silent holes, while the two measured dimensions are already complete.
func TestMeasurementOnlyResultFailsValidationUntilExplained(t *testing.T) {
	a := BuildAnalysis(loadFixture(t), "m")
	err := a.Validate()
	if err == nil {
		t.Fatal("a result with no model reading must not validate")
	}
	for _, dim := range []string{"subject", "action", "scene"} {
		if !strings.Contains(err.Error(), `dimension "`+dim+`" is blank`) {
			t.Errorf("expected %s to be reported blank: %v", dim, err)
		}
	}
	for _, dim := range []string{"composition", "camera"} {
		if strings.Contains(err.Error(), `dimension "`+dim+`"`) {
			t.Errorf("%s is measured and must not be reported: %v", dim, err)
		}
	}
}

func TestMarkMissingModelReadingsAndCoverage(t *testing.T) {
	b := loadFixture(t)
	b.Analysis.VLM.Errors = []string{"HTTP 429 budget"}
	a := BuildAnalysis(b, "m")
	MarkMissingModelReadings(a, b)
	if len(a.Missing) != 3 || a.Missing[0].Kind != "model_reading" || !strings.Contains(a.Missing[0].Reason, "429") {
		t.Fatalf("missing = %+v", a.Missing)
	}
	if err := CoverageError(a, 0.6); err == nil {
		t.Fatal("0% coverage must fail a 60% floor")
	}
	b.Shots[0].VLM = map[string]any{"description": "x"}
	b.Shots[1].VLM = map[string]any{"description": "y"}
	a = BuildAnalysis(b, "m")
	MarkMissingModelReadings(a, b)
	if err := CoverageError(a, 0.6); err != nil {
		t.Fatalf("70%% covered must pass a 60%% floor: %v", err)
	}
	if a.Shots[0].Description != "x" || a.Shots[0].Provenance != types.VideoProvSeen {
		t.Fatalf("description/provenance = %q/%q", a.Shots[0].Description, a.Shots[0].Provenance)
	}
}

func TestSeenAspectsKeepsOnlyNonEmptyText(t *testing.T) {
	got := seenAspects(map[string]any{"aspects": map[string]any{
		"lighting": map[string]any{"key_light": " 左前方 ", "fill_light": "", "n": 3.0},
		"grade":    map[string]any{"color_grade": ""},
	}})
	if len(got) != 1 || got["lighting"]["key_light"] != "左前方" || len(got["lighting"]) != 1 {
		t.Fatalf("got = %v", got)
	}
}

func TestAlignToProbe(t *testing.T) {
	a := BuildAnalysis(loadFixture(t), "m")
	if err := AlignToProbe(a, 9800); err != nil {
		t.Fatal(err)
	}
	if a.DurationMS != 9800 || a.Shots[2].EndMS != 9800 {
		t.Fatalf("duration=%d last end=%d", a.DurationMS, a.Shots[2].EndMS)
	}
	if err := AlignToProbe(BuildAnalysis(loadFixture(t), "m"), 12500); err == nil {
		t.Error("a 2.5 s gap must be rejected")
	}
	if err := AlignToProbe(BuildAnalysis(loadFixture(t), "m"), 0); err == nil {
		t.Error("a zero probe must be rejected")
	}
	// the last shot starts at 7000: a probe shorter than that leaves no shot
	short := BuildAnalysis(loadFixture(t), "m")
	short.DurationMS = 7500
	if err := AlignToProbe(short, 6600); err == nil {
		t.Error("a shot pushed outside the source must be rejected")
	}
}
