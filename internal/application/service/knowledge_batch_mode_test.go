package service

import (
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func TestWithVideoParseModeKeepsTheVideosOwnSettings(t *testing.T) {
	k := &types.Knowledge{ID: "v1", FileType: "mp4"}
	stored := false
	if err := k.SetProcessOverrides(&types.KnowledgeProcessOverrides{SummaryEnabled: &stored}); err != nil {
		t.Fatal(err)
	}

	out := withVideoParseMode(k, nil, types.VideoParseModeDeep)
	if out.VideoParseMode == nil || *out.VideoParseMode != types.VideoParseModeDeep {
		t.Fatalf("mode not set: %+v", out)
	}
	if out.SummaryEnabled == nil || *out.SummaryEnabled != false {
		t.Fatalf("the video's stored settings must survive the batch mode switch: %+v", out)
	}
	// The stored overrides on the knowledge must not be mutated.
	again, _ := k.ProcessOverrides()
	if again.VideoParseMode != nil {
		t.Fatalf("input was mutated: %+v", again)
	}
}

func TestWithVideoParseModeWorksWithNothingStoredAndPrefersBatchConfig(t *testing.T) {
	k := &types.Knowledge{ID: "v1", FileType: "mp4"}
	out := withVideoParseMode(k, nil, types.VideoParseModeStandard)
	if out.VideoParseMode == nil || *out.VideoParseMode != types.VideoParseModeStandard {
		t.Fatalf("explicit standard must be sent, not dropped: %+v", out)
	}

	on := true
	base := &types.KnowledgeProcessOverrides{SummaryEnabled: &on}
	out = withVideoParseMode(k, base, types.VideoParseModeDeep)
	if out.SummaryEnabled == nil || !*out.SummaryEnabled || *out.VideoParseMode != types.VideoParseModeDeep {
		t.Fatalf("batch config should win over stored: %+v", out)
	}
	if base.VideoParseMode != nil {
		t.Fatal("batch config was mutated")
	}
}
