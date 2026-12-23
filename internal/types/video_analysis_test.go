package types

import (
	"strings"
	"testing"
)

func okShot(i int, startMS, endMS int64) VideoAnalysisShot {
	dims := map[string]VideoDimension{}
	for _, d := range VideoShotDimensions {
		dims[d] = VideoDimension{Measured: map[string]any{"k": 1}, Seen: map[string]any{"k": "v"}}
	}
	return VideoAnalysisShot{Index: i, StartMS: startMS, EndMS: endMS, Dimensions: dims}
}

func okAnalysis() *VideoAnalysis {
	return &VideoAnalysis{Schema: VideoAnalysisSchema, DurationMS: 10000,
		Shots: []VideoAnalysisShot{okShot(1, 0, 4000), okShot(2, 4000, 10000)}}
}

func TestVideoAnalysisValidateAcceptsCompleteResult(t *testing.T) {
	if err := okAnalysis().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestVideoAnalysisValidateRejectsBlankDimension(t *testing.T) {
	a := okAnalysis()
	a.Shots[1].Dimensions["scene"] = VideoDimension{}
	err := a.Validate()
	if err == nil || !strings.Contains(err.Error(), `shot 2 dimension "scene" is blank`) {
		t.Fatalf("err = %v", err)
	}
	a.Shots[1].Dimensions["scene"] = VideoDimension{NotApplicable: "纯色背景，无场景可言"}
	if err := a.Validate(); err != nil {
		t.Fatalf("an explained not-applicable must pass: %v", err)
	}
}

func TestVideoAnalysisValidateReportsEveryProblem(t *testing.T) {
	a := okAnalysis()
	a.Schema = "old"
	a.Shots[0].Dimensions["camera"] = VideoDimension{}
	a.Shots[1].StartMS = 3000 // overlaps shot 1
	a.Overview = &VideoAnalysisOverview{Citations: []int{1, 7}}
	err := a.Validate()
	if err == nil {
		t.Fatal("expected a failure")
	}
	for _, want := range []string{`schema "old"`, `shot 1 dimension "camera"`, "shot 2 has an invalid range", "cites shot 7"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error is missing %q: %v", want, err)
		}
	}
}

func TestVideoAnalysisValidateRejectsShotsPastTheEnd(t *testing.T) {
	a := okAnalysis()
	a.Shots[1].EndMS = 10001
	if err := a.Validate(); err == nil {
		t.Fatal("a shot past the source duration must fail")
	}
}

func TestParseVideoAnalysisRoundTripAndSchemaGuard(t *testing.T) {
	raw, err := okAnalysis().Marshal()
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseVideoAnalysis(raw)
	if err != nil || len(got.Shots) != 2 {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if _, err := ParseVideoAnalysis(""); err == nil {
		t.Error("empty must fail")
	}
	if _, err := ParseVideoAnalysis(`{"schema":"video_analysis.v0"}`); err == nil {
		t.Error("unknown schema must fail")
	}
}

// A measurement is enough for the dimensions rea-video really measures
// (composition, camera) but not for subject, action and scene, which only the
// model can read: a bare number there would let an unanalysed shot through.
func TestMeasurementCountsOnlyForMeasuredDimensions(t *testing.T) {
	measured := VideoDimension{Measured: map[string]any{"shot_size": "中景"}}
	for _, dim := range []string{"composition", "camera"} {
		if !measured.Filled(VideoModelDimensions[dim]) {
			t.Errorf("%s: a measurement should fill a measured dimension", dim)
		}
	}
	for _, dim := range []string{"subject", "action", "scene"} {
		if measured.Filled(VideoModelDimensions[dim]) {
			t.Errorf("%s: a measurement alone must not fill a model-read dimension", dim)
		}
	}
	if !(VideoDimension{NotApplicable: "屏幕录制，无人物"}).Filled(true) {
		t.Error("an explained not-applicable must fill a model-read dimension")
	}
}
