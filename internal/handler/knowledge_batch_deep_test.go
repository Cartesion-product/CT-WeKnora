package handler

import (
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
)

func TestPlanDeepBatchSkipsOverLimitVideosAndReportsThem(t *testing.T) {
	items := []*types.Knowledge{
		{ID: "short", FileType: "mp4"},
		{ID: "long", FileType: "mp4"},
		{ID: "doc", FileType: "pdf"},
		{ID: "noasset", FileType: "mp4"},
		nil,
	}
	assets := map[string]types.VideoAsset{
		"short": {KnowledgeID: "short", DurationMS: 60_000},
		"long":  {KnowledgeID: "long", DurationMS: 11 * 60_000},
	}
	keep, skipped := planDeepBatch(items, assets, 10*time.Minute)

	want := []string{"short", "doc", "noasset"}
	if len(keep) != len(want) {
		t.Fatalf("keep = %v, want %v", keep, want)
	}
	for i := range want {
		if keep[i] != want[i] {
			t.Fatalf("keep = %v, want %v", keep, want)
		}
	}
	if len(skipped) != 1 || skipped[0].ID != "long" || skipped[0].Reason != "too_long" || skipped[0].DurationMS != 11*60_000 {
		t.Fatalf("skipped = %+v", skipped)
	}
}

func TestPlanDeepBatchLimitIsInclusiveAndNeverNil(t *testing.T) {
	items := []*types.Knowledge{{ID: "edge", FileType: "mp4"}}
	assets := map[string]types.VideoAsset{"edge": {DurationMS: 10 * 60_000}}
	keep, skipped := planDeepBatch(items, assets, 10*time.Minute)
	if len(keep) != 1 || skipped == nil || len(skipped) != 0 {
		t.Fatalf("a video exactly at the limit must be kept; keep=%v skipped=%v", keep, skipped)
	}
}
