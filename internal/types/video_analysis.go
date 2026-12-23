package types

import (
	"encoding/json"
	"fmt"
	"strings"
)

// VideoAnalysisSchema versions the JSON stored in VideoRun.AnalysisJSON. Bump it
// when the shape changes so old rows can be recognised instead of misread.
const VideoAnalysisSchema = "video_analysis.v1"

// Where a statement in the report came from. The UI labels these, and a model
// result may never overwrite a measured one.
const (
	VideoProvMeasured = "measured" // 测得: deterministic forensics or arithmetic on it
	VideoProvSeen     = "seen"     // 看图: the vision model read the keyframes
	VideoProvSummary  = "summary"  // 汇总: the adapter's whole-video pass over the above
)

// NotApplicable is the explicit value for a dimension that cannot apply to a
// shot (for example lighting on a pure graphic). It must carry a reason.
const VideoNotApplicable = "n/a"

// The five analysis dimensions every shot must cover (design doc section 4):
// subject, subject action, scene, spatial composition and camera. A dimension
// left blank is a validation failure, never a silent omission.
var VideoShotDimensions = []string{"subject", "action", "scene", "composition", "camera"}

// VideoModelDimensions are the dimensions rea-video does not measure as
// structured data (upstream gives one free-text description per shot). They
// only count as filled once the model has read them, or they are explicitly
// marked not applicable with a reason; a bare measurement is not enough.
var VideoModelDimensions = map[string]bool{"subject": true, "action": true, "scene": true}

// VideoModelDimensionKeys lists the model-read dimensions in a stable order.
func VideoModelDimensionKeys() []string { return []string{"subject", "action", "scene"} }

// VideoStyleKeys are optional per-shot style readings that feed the style card
// (lighting, grade) rather than the five required dimensions.
var VideoStyleKeys = []string{"lighting", "grade"}

type VideoAnalysis struct {
	Schema           string                 `json:"schema"`
	ProcessorVersion string                 `json:"processor_version"`
	PacingVersion    string                 `json:"pacing_version"`
	EngineCommit     string                 `json:"engine_commit"`
	Model            string                 `json:"model"`
	DurationMS       int64                  `json:"duration_ms"`
	Pacing           VideoAnalysisPacing    `json:"pacing"`
	Shots            []VideoAnalysisShot    `json:"shots"`
	Overview         *VideoAnalysisOverview `json:"overview,omitempty"`
	Missing          []VideoAnalysisGap     `json:"missing,omitempty"`
	Budget           VideoAnalysisBudget    `json:"budget"`
}

type VideoAnalysisPacing struct {
	ShotCount     int       `json:"shot_count"`
	AvgShotS      float64   `json:"avg_shot_s"`
	MedianShotS   float64   `json:"median_shot_s"`
	MinShotS      float64   `json:"min_shot_s"`
	MaxShotS      float64   `json:"max_shot_s"`
	CutsPerMinute float64   `json:"cuts_per_minute"`
	Class         string    `json:"class"`
	WindowS       float64   `json:"window_s"`
	CutDensity    []float64 `json:"cut_density"`
}

type VideoAnalysisBudget struct {
	ModelCalls   int64 `json:"model_calls"`
	RequestBytes int64 `json:"request_bytes"`
	WallMS       int64 `json:"wall_ms"`
	Exhausted    bool  `json:"exhausted"`
}

// VideoAnalysisGap names evidence that is missing and which time range it
// affects, so a partial result says so instead of looking complete.
type VideoAnalysisGap struct {
	Kind    string `json:"kind"`
	Shot    int    `json:"shot,omitempty"`
	StartMS int64  `json:"start_ms,omitempty"`
	EndMS   int64  `json:"end_ms,omitempty"`
	Reason  string `json:"reason"`
}

// VideoDimension is one of the five shot dimensions. Measured values come from
// rea-video's forensics; Seen is the model's reading. Both are kept so the UI
// can show them side by side with their provenance.
type VideoDimension struct {
	Measured map[string]any `json:"measured,omitempty"`
	Seen     map[string]any `json:"seen,omitempty"`
	// NotApplicable is set instead of leaving the dimension empty.
	NotApplicable string `json:"not_applicable,omitempty"`
	// Unavailable records that the model was asked and gave no usable answer
	// (call failed, budget spent, no keyframe). It is an explicit state, not a
	// silent hole; the coverage gate decides whether the run still publishes.
	Unavailable string `json:"unavailable,omitempty"`
}

// Filled reports whether the dimension is complete. When needsSeen is true a
// measurement alone does not count: the model must have read it, or it must be
// marked not applicable.
func (d VideoDimension) Filled(needsSeen bool) bool {
	if strings.TrimSpace(d.NotApplicable) != "" || strings.TrimSpace(d.Unavailable) != "" || len(d.Seen) > 0 {
		return true
	}
	return !needsSeen && len(d.Measured) > 0
}

type VideoAnalysisShot struct {
	Index      int                       `json:"index"`
	StartMS    int64                     `json:"start_ms"`
	EndMS      int64                     `json:"end_ms"`
	Transition string                    `json:"transition,omitempty"`
	Production string                    `json:"production,omitempty"`
	Camera     string                    `json:"camera_motion,omitempty"`
	Keyframes  []int64                   `json:"keyframe_ms,omitempty"`
	Dimensions map[string]VideoDimension `json:"dimensions"`
	// Style holds optional lighting and grade readings for the style card.
	Style map[string]VideoDimension `json:"style,omitempty"`
	// Description is the model's shot description. Empty when the model gave
	// none; Provenance says which it is.
	Description string `json:"description,omitempty"`
	Provenance  string `json:"description_provenance,omitempty"`
}

type VideoAnalysisOverview struct {
	Summary    string   `json:"summary"`
	Hook       string   `json:"hook,omitempty"`
	Highlights []string `json:"highlights,omitempty"`
	Style      string   `json:"style,omitempty"`
	Provenance string   `json:"provenance"`
	// Citations are shot indexes the summary relies on; an overview that cites
	// a shot that does not exist is rejected.
	Citations []int `json:"citations,omitempty"`
}

// Validate is the gate before anything is published. It checks structure and
// the "every dimension filled or explained" rule, and returns every problem at
// once so a failed run reports all of them.
func (a *VideoAnalysis) Validate() error {
	var problems []string
	if a.Schema != VideoAnalysisSchema {
		problems = append(problems, fmt.Sprintf("unexpected schema %q", a.Schema))
	}
	if a.DurationMS <= 0 || len(a.Shots) == 0 {
		problems = append(problems, "no duration or no shots")
	}
	prevEnd := int64(0)
	for i, s := range a.Shots {
		if s.Index != i+1 || s.EndMS <= s.StartMS || s.StartMS < prevEnd || s.EndMS > a.DurationMS {
			problems = append(problems, fmt.Sprintf("shot %d has an invalid range or order", i+1))
		}
		prevEnd = s.EndMS
		for _, dim := range VideoShotDimensions {
			if !s.Dimensions[dim].Filled(VideoModelDimensions[dim]) {
				problems = append(problems, fmt.Sprintf("shot %d dimension %q is blank (fill it or mark it not applicable with a reason)", i+1, dim))
			}
		}
	}
	if a.Overview != nil {
		for _, c := range a.Overview.Citations {
			if c < 1 || c > len(a.Shots) {
				problems = append(problems, fmt.Sprintf("overview cites shot %d which does not exist", c))
			}
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("video analysis failed validation: %s", strings.Join(problems, "; "))
	}
	return nil
}

func (a *VideoAnalysis) Marshal() (string, error) {
	data, err := json.Marshal(a)
	return string(data), err
}

// ParseVideoAnalysis reads stored JSON and rejects a schema it does not know.
func ParseVideoAnalysis(raw string) (*VideoAnalysis, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, fmt.Errorf("run has no deep analysis")
	}
	var a VideoAnalysis
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return nil, fmt.Errorf("invalid stored video analysis: %w", err)
	}
	if a.Schema != VideoAnalysisSchema {
		return nil, fmt.Errorf("unsupported stored video analysis schema %q", a.Schema)
	}
	return &a, nil
}
