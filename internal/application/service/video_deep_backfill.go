package service

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/media"
	"github.com/Tencent/WeKnora/internal/models/vlm"
	"github.com/Tencent/WeKnora/internal/types"
)

// callBudget is shared by everything that asks the vision model for one run, so
// rea-video's own per-shot calls (counted by the proxy) and ours draw from one
// pool. Take never goes negative, so concurrent callers cannot overspend.
type callBudget struct{ left, used atomic.Int64 }

func newCallBudget(n int64) *callBudget {
	b := &callBudget{}
	b.left.Store(n)
	return b
}

// Used is how many calls were actually taken, for the run's recorded budget.
func (b *callBudget) Used() int64 { return b.used.Load() }

func (b *callBudget) Take() bool {
	for {
		cur := b.left.Load()
		if cur <= 0 {
			return false
		}
		if b.left.CompareAndSwap(cur, cur-1) {
			b.used.Add(1)
			return true
		}
	}
}

// deepImages reads a shot's first frame and keyframe strip from the run
// directory. rea-video wrote the paths into breakdown.json, so each is checked
// to stay inside that directory.
func deepImages(runDir string, rels ...string) [][]byte {
	var out [][]byte
	for _, rel := range rels {
		if rel == "" {
			continue
		}
		path, err := media.SafeJoin(runDir, rel)
		if err != nil {
			continue
		}
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			out = append(out, data)
		}
	}
	return out
}

// backfillDeep asks the vision model for the dimensions rea-video has no field
// for (subject, action, scene), once per shot, then for the whole-video
// overview. Anything it cannot get is recorded as unavailable with a reason;
// nothing is filled in on the model's behalf.
func backfillDeep(ctx context.Context, vision vlm.VLM, runDir string, a *types.VideoAnalysis,
	b *media.ReaBreakdown, budget *callBudget, current func() error) {
	off := false
	opts := &vlm.PredictOptions{Thinking: &off}
	dims := types.VideoModelDimensionKeys()
	for i := range a.Shots {
		if err := current(); err != nil || ctx.Err() != nil {
			media.MarkUnavailable(&a.Shots[i], dims, "run stopped before this shot was read")
			continue
		}
		shot := &a.Shots[i]
		var ask []string
		for _, d := range dims {
			if !shot.Dimensions[d].Filled(true) {
				ask = append(ask, d)
			}
		}
		if len(ask) == 0 {
			continue
		}
		imgs := deepImages(runDir, b.Shots[i].Assets.FirstFrame, b.Shots[i].Assets.Strip)
		switch {
		case len(imgs) == 0:
			media.MarkUnavailable(shot, ask, "no keyframe was extracted for this shot")
			continue
		case !budget.Take():
			media.MarkUnavailable(shot, ask, "vision model call budget exhausted")
			continue
		}
		reply, err := vision.PredictWithOptions(ctx, imgs, media.BackfillPrompt(*shot, ask), opts)
		if err != nil {
			logger.Warnf(ctx, "Deep video backfill failed for shot %d: %v", shot.Index, err)
			media.MarkUnavailable(shot, ask, "vision model call failed")
			continue
		}
		left, err := media.ApplyBackfill(shot, reply, ask)
		if err != nil {
			logger.Warnf(ctx, "Deep video backfill reply for shot %d unusable: %v", shot.Index, err)
		}
		if len(left) > 0 {
			media.MarkUnavailable(shot, left, "vision model gave no usable answer")
		}
	}
	overviewDeep(ctx, vision, opts, runDir, a, b, budget)
}

func overviewDeep(ctx context.Context, vision vlm.VLM, opts *vlm.PredictOptions, runDir string,
	a *types.VideoAnalysis, b *media.ReaBreakdown, budget *callBudget) {
	gap := func(reason string) {
		a.Missing = append(a.Missing, types.VideoAnalysisGap{Kind: "overview", Reason: reason})
	}
	imgs := deepImages(runDir, b.Assets.Storyboard)
	switch {
	case len(imgs) == 0:
		gap("no storyboard image was produced")
		return
	case !budget.Take():
		gap("vision model call budget exhausted")
		return
	}
	reply, err := vision.PredictWithOptions(ctx, imgs, media.OverviewPrompt(a), opts)
	if err != nil {
		logger.Warnf(ctx, "Deep video overview failed: %v", err)
		gap("vision model call failed")
		return
	}
	overview, err := media.ParseOverview(reply, len(a.Shots))
	if err != nil {
		gap(fmt.Sprintf("overview unusable: %v", err))
		return
	}
	a.Overview = overview
}
