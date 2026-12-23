package media

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
)

// ReaBreakdownSchema is the only breakdown.json schema this adapter reads. A
// different schema means the pinned rea-video version changed, which must be a
// deliberate upgrade rather than a silent misread.
const ReaBreakdownSchema = "rea_video.breakdown.v1"

// ReaBreakdown holds only the fields the deep-analysis adapter consumes; the
// rest of rea-video's output is ignored so upstream additions do not break us.
type ReaBreakdown struct {
	Schema string `json:"schema"`
	Source struct {
		Width     int     `json:"width"`
		Height    int     `json:"height"`
		FPS       float64 `json:"fps"`
		Duration  float64 `json:"duration"`
		HasAudio  bool    `json:"has_audio"`
		AspectRat string  `json:"aspect_ratio"`
	} `json:"source"`
	Shots  []ReaShot `json:"shots"`
	Assets struct {
		Storyboard string `json:"storyboard"`
	} `json:"assets"`
	Analysis struct {
		VLM struct {
			Status     string   `json:"status"`
			OKShots    int      `json:"ok_shots"`
			AskedShots int      `json:"asked_shots"`
			Errors     []string `json:"errors"`
		} `json:"vlm"`
	} `json:"analysis"`
}

type ReaShot struct {
	ID           string  `json:"id"`
	Index        int     `json:"index"`
	Start        float64 `json:"start"`
	End          float64 `json:"end"`
	Duration     float64 `json:"duration"`
	TransitionIn string  `json:"transition_in"`
	Keyframes    []struct {
		T     float64 `json:"t"`
		Frame int     `json:"frame"`
		Role  string  `json:"role"`
	} `json:"keyframes"`
	Features struct {
		Camera string `json:"camera"`
	} `json:"features"`
	Base struct {
		Label      string  `json:"label"`
		LabelZH    string  `json:"label_zh"`
		Confidence float64 `json:"confidence"`
	} `json:"base"`
	Aspects map[string]struct {
		Measured map[string]any `json:"measured"`
	} `json:"aspects"`
	// VLM is the model's per-shot reading; nil when the model gave none.
	VLM    map[string]any `json:"vlm"`
	Assets struct {
		FirstFrame string `json:"first_frame"`
		Strip      string `json:"strip"`
	} `json:"assets"`
	Text struct {
		Items []struct {
			T    float64 `json:"t"`
			Text string  `json:"text"`
			Conf float64 `json:"conf"`
		} `json:"items"`
	} `json:"text"`
}

// ParseReaBreakdown decodes and sanity-checks one breakdown.json. Shots must be
// ordered, non-overlapping and inside the source duration: every later step
// (evidence coordinates, segments, pacing) relies on that.
func ParseReaBreakdown(data []byte) (*ReaBreakdown, error) {
	var b ReaBreakdown
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("invalid rea-video breakdown JSON: %w", err)
	}
	if b.Schema != ReaBreakdownSchema {
		return nil, fmt.Errorf("unsupported rea-video breakdown schema %q", b.Schema)
	}
	if b.Source.Duration <= 0 || len(b.Shots) == 0 {
		return nil, fmt.Errorf("rea-video breakdown has no shots or duration")
	}
	prevEnd := 0.0
	for i, s := range b.Shots {
		if s.End <= s.Start || s.Start < prevEnd-1e-3 || s.End > b.Source.Duration+0.5 {
			return nil, fmt.Errorf("rea-video shot %d has an invalid time range", i+1)
		}
		prevEnd = s.End
	}
	return &b, nil
}

// PacingClass is the tempo bucket from the design doc section 4. The
// thresholds are versioned with the processor and are calibrated against
// annotated pilot samples, so treat them as provisional.
type PacingClass string

const (
	PacingCalm             PacingClass = "calm"      // 舒缓
	PacingSteady           PacingClass = "steady"    // 平稳讲解
	PacingDynamic          PacingClass = "dynamic"   // 动感
	PacingFast             PacingClass = "fast"      // 快切
	PacingVariable         PacingClass = "variable"  // 变速
	PacingThresholdVersion             = "pacing-v1" // bump when the buckets below change
)

type Pacing struct {
	ShotCount       int         `json:"shot_count"`
	AvgShotS        float64     `json:"avg_shot_s"`
	MedianShotS     float64     `json:"median_shot_s"`
	MinShotS        float64     `json:"min_shot_s"`
	MaxShotS        float64     `json:"max_shot_s"`
	CutsPerMinute   float64     `json:"cuts_per_minute"`
	Class           PacingClass `json:"class"`
	ThresholdsVer   string      `json:"thresholds_version"`
	DensityWindowS  float64     `json:"density_window_s"`
	CutDensityCurve []float64   `json:"cut_density_curve"`
}

// ComputePacing derives the measured rhythm metrics from the shot list. These
// are computed here, not by a model, so the report can label them as measured.
func ComputePacing(shots []ReaShot, durationS float64) Pacing {
	p := Pacing{ShotCount: len(shots), ThresholdsVer: PacingThresholdVersion}
	if len(shots) == 0 || durationS <= 0 {
		return p
	}
	lens := make([]float64, len(shots))
	sum := 0.0
	for i, s := range shots {
		lens[i] = s.End - s.Start
		sum += lens[i]
	}
	sorted := append([]float64(nil), lens...)
	sort.Float64s(sorted)
	p.AvgShotS = round2(sum / float64(len(lens)))
	p.MinShotS, p.MaxShotS = round2(sorted[0]), round2(sorted[len(sorted)-1])
	if n := len(sorted); n%2 == 1 {
		p.MedianShotS = round2(sorted[n/2])
	} else {
		p.MedianShotS = round2((sorted[n/2-1] + sorted[n/2]) / 2)
	}
	p.CutsPerMinute = round2(float64(len(shots)-1) / durationS * 60)
	p.Class = classifyPacing(p.AvgShotS, lens)

	// Cut density per window: how many cuts land in each window, for the
	// rhythm curve. Windows are 5s, or the whole video if it is shorter.
	p.DensityWindowS = 5
	if durationS < p.DensityWindowS {
		p.DensityWindowS = durationS
	}
	windows := int(math.Ceil(durationS / p.DensityWindowS))
	p.CutDensityCurve = make([]float64, windows)
	for _, s := range shots[1:] {
		w := int(s.Start / p.DensityWindowS)
		if w >= windows {
			w = windows - 1
		}
		p.CutDensityCurve[w]++
	}
	return p
}

func classifyPacing(avg float64, lens []float64) PacingClass {
	if len(lens) >= 4 {
		var variance float64
		for _, l := range lens {
			variance += (l - avg) * (l - avg)
		}
		if std := math.Sqrt(variance / float64(len(lens))); avg > 0 && std/avg > 0.9 {
			return PacingVariable
		}
	}
	switch {
	case avg >= 6:
		return PacingCalm
	case avg >= 3:
		return PacingSteady
	case avg >= 1.5:
		return PacingDynamic
	default:
		return PacingFast
	}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// SafeJoin resolves an asset path from breakdown.json under the run directory
// and refuses anything that escapes it. The file is written by a third-party
// process, so its paths are untrusted.
func SafeJoin(root, rel string) (string, error) {
	if rel == "" {
		return "", fmt.Errorf("empty asset path")
	}
	// Join would quietly turn "/etc/passwd" into root/etc/passwd. rea-video
	// writes relative paths only, so an absolute one means the file is wrong.
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) {
		return "", fmt.Errorf("asset path %q must be relative", rel)
	}
	clean := filepath.Clean(filepath.Join(root, rel))
	base := filepath.Clean(root) + string(filepath.Separator)
	if !strings.HasPrefix(clean, base) {
		return "", fmt.Errorf("asset path %q escapes the run directory", rel)
	}
	return clean, nil
}
