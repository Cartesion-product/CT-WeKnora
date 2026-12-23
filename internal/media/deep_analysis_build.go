package media

import (
	"fmt"
	"math"
	"strings"

	"github.com/Tencent/WeKnora/internal/types"
)

// DeepProcessorVersion is stored on every deep run. Bump it when this mapping,
// the pacing buckets or the pinned rea-video commit change, so old results are
// never mistaken for new ones.
const DeepProcessorVersion = "video-deep-v1"

// ReaVideoCommit is the pinned upstream revision this adapter was written
// against (Apache-2.0).
const ReaVideoCommit = "c11f1bd8fd3edd26a40e8f45be828be685417700"

func ms(sec float64) int64 { return int64(math.Round(sec * 1000)) }

// BuildAnalysis maps rea-video's breakdown into the stored analysis. It never
// invents content: a dimension the upstream measured but the model did not
// read is kept as measured-only, and one with neither is left blank so
// Validate rejects it rather than the report quietly dropping it.
func BuildAnalysis(b *ReaBreakdown, model string) *types.VideoAnalysis {
	durMS := ms(b.Source.Duration)
	pacing := ComputePacing(b.Shots, b.Source.Duration)
	a := &types.VideoAnalysis{
		Schema: types.VideoAnalysisSchema, ProcessorVersion: DeepProcessorVersion,
		PacingVersion: PacingThresholdVersion, EngineCommit: ReaVideoCommit, Model: model,
		DurationMS: durMS,
		Pacing: types.VideoAnalysisPacing{ShotCount: pacing.ShotCount, AvgShotS: pacing.AvgShotS,
			MedianShotS: pacing.MedianShotS, MinShotS: pacing.MinShotS, MaxShotS: pacing.MaxShotS,
			CutsPerMinute: pacing.CutsPerMinute, Class: string(pacing.Class),
			WindowS: pacing.DensityWindowS, CutDensity: pacing.CutDensityCurve},
	}
	for i, s := range b.Shots {
		start, end := ms(s.Start), ms(s.End)
		if i == len(b.Shots)-1 && end > durMS {
			end = durMS // upstream rounds the last cut slightly past the probed end
		}
		shot := types.VideoAnalysisShot{Index: i + 1, StartMS: start, EndMS: end,
			Transition: s.TransitionIn, Production: s.Base.Label, Camera: s.Features.Camera,
			Dimensions: map[string]types.VideoDimension{}}
		for _, k := range s.Keyframes {
			if t := ms(k.T); t >= start && t < end {
				shot.Keyframes = append(shot.Keyframes, t)
			}
		}
		seen := seenAspects(s.VLM)
		// Upstream's aspect keys map onto the design doc's dimensions: framing
		// is composition, camera is camera. Lighting and grade are style-card
		// inputs, not required dimensions. Subject, action and scene have no
		// upstream field; they stay empty until the backfill question fills
		// them (or marks them not applicable), and Validate rejects them if not.
		shot.Dimensions["composition"] = buildDimension(s.Aspects["framing"].Measured, seen["framing"], s.VLM, "shot_size")
		shot.Dimensions["camera"] = buildDimension(s.Aspects["camera"].Measured, seen["camera"], s.VLM, "camera_move")
		for _, dim := range types.VideoModelDimensionKeys() {
			shot.Dimensions[dim] = types.VideoDimension{}
		}
		shot.Style = map[string]types.VideoDimension{
			"lighting": buildDimension(s.Aspects["lighting"].Measured, seen["lighting"], nil, ""),
			"grade":    buildDimension(s.Aspects["grade"].Measured, seen["grade"], nil, ""),
		}
		if desc, _ := s.VLM["description"].(string); strings.TrimSpace(desc) != "" {
			shot.Description, shot.Provenance = strings.TrimSpace(desc), types.VideoProvSeen
		}
		a.Shots = append(a.Shots, shot)
	}
	return a
}

// buildDimension merges rea-video's measurement with the model's reading. The
// model's top-level answer (for example shot_size) is folded into Seen when the
// per-aspect answer did not already carry it.
func buildDimension(measured map[string]any, seen map[string]any, vlm map[string]any, topKey string) types.VideoDimension {
	d := types.VideoDimension{}
	if len(measured) > 0 {
		d.Measured = compactMeasured(measured)
	}
	if len(seen) > 0 {
		d.Seen = seen
	}
	if topKey != "" {
		if v, _ := vlm[topKey].(string); strings.TrimSpace(v) != "" {
			if d.Seen == nil {
				d.Seen = map[string]any{}
			}
			if _, has := d.Seen[topKey]; !has {
				d.Seen[topKey] = strings.TrimSpace(v)
			}
		}
	}
	return d
}

// seenAspects reads the model's per-aspect answers, keeping only non-empty
// string values: rea-video asks for free-text fields.
func seenAspects(vlm map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	raw, _ := vlm["aspects"].(map[string]any)
	for dim, v := range raw {
		fields, _ := v.(map[string]any)
		clean := map[string]any{}
		for k, val := range fields {
			if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
				clean[k] = strings.TrimSpace(s)
			}
		}
		if len(clean) > 0 {
			out[dim] = clean
		}
	}
	return out
}

// compactMeasured drops bulky numeric arrays (for example the editing
// background signature, 64+ floats) that are useful to rea-video internally but
// would bloat the stored JSON without helping any report.
func compactMeasured(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if arr, ok := v.([]any); ok && len(arr) > 8 {
			continue
		}
		out[k] = v
	}
	return out
}

// MarkMissingModelReadings records every shot the model did not describe, so a
// run where the vision model was partly down says so instead of presenting
// measurement-only shots as fully analysed.
func MarkMissingModelReadings(a *types.VideoAnalysis, b *ReaBreakdown) {
	for i, s := range b.Shots {
		if len(s.VLM) > 0 {
			continue
		}
		reason := "vision model returned nothing for this shot"
		if len(b.Analysis.VLM.Errors) > 0 {
			reason = "vision model: " + trimTo(b.Analysis.VLM.Errors[0], 160)
		}
		a.Missing = append(a.Missing, types.VideoAnalysisGap{Kind: "model_reading", Shot: i + 1,
			StartMS: a.Shots[i].StartMS, EndMS: a.Shots[i].EndMS, Reason: reason})
	}
}

func trimTo(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// CoverageError reports whether too much of the video lacks a model reading to
// publish as a completed deep result. A shot is uncovered when the model gave
// no per-shot reading, or when any of the dimensions only it can read was
// marked unavailable. The design doc requires that a run whose core segments
// are uncovered is not published as complete.
func CoverageError(a *types.VideoAnalysis, minShare float64) error {
	if len(a.Shots) == 0 || a.DurationMS <= 0 {
		return fmt.Errorf("no shots to cover")
	}
	uncovered := map[int]bool{}
	for _, g := range a.Missing {
		if g.Kind == "model_reading" {
			uncovered[g.Shot] = true
		}
	}
	var missing int64
	for _, s := range a.Shots {
		for _, dim := range types.VideoModelDimensionKeys() {
			if s.Dimensions[dim].Unavailable != "" {
				uncovered[s.Index] = true
			}
		}
		if uncovered[s.Index] {
			missing += s.EndMS - s.StartMS
		}
	}
	covered := 1 - float64(missing)/float64(a.DurationMS)
	if covered < minShare {
		return fmt.Errorf("vision model covered only %.0f%% of the video (need %.0f%%)", covered*100, minShare*100)
	}
	return nil
}

// AlignToProbe pins the analysis to the source's probed duration. rea-video
// measures the 720p working copy, whose length can differ from the original by
// a few frames; evidence coordinates must stay inside the original. A larger
// gap means the conversion dropped or stretched content (variable frame rate,
// a broken stream), and positions can no longer be trusted, so it is an error.
func AlignToProbe(a *types.VideoAnalysis, probedMS int64) error {
	const tolerance = 1000
	if probedMS <= 0 {
		return fmt.Errorf("probed duration is not positive")
	}
	if diff := a.DurationMS - probedMS; diff > tolerance || diff < -tolerance {
		return fmt.Errorf("working copy is %d ms but the source is %d ms", a.DurationMS, probedMS)
	}
	a.DurationMS = probedMS
	for i := range a.Shots {
		if a.Shots[i].EndMS > probedMS {
			a.Shots[i].EndMS = probedMS
		}
		if a.Shots[i].StartMS >= a.Shots[i].EndMS {
			return fmt.Errorf("shot %d falls outside the source after alignment", i+1)
		}
		kept := a.Shots[i].Keyframes[:0]
		for _, k := range a.Shots[i].Keyframes {
			if k < a.Shots[i].EndMS {
				kept = append(kept, k)
			}
		}
		a.Shots[i].Keyframes = kept
	}
	return nil
}
