package service

import (
	"context"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/media"
	"github.com/Tencent/WeKnora/internal/types"
)

func deepKB(tenant uint64, withVision bool) *types.KnowledgeBase {
	kb := &types.KnowledgeBase{TenantID: tenant, VideoConfig: types.VideoProcessConfig{
		FrameIntervalSeconds: 15, MaxFrames: 120, OCRLanguage: "eng", ParseMode: types.VideoParseModeDeep}}
	if withVision {
		kb.VLMConfig = types.VLMConfig{Enabled: true, ModelID: "kb-vision"}
	}
	return kb
}

func tenantCtx(id uint64, deepModel string) context.Context {
	tenant := &types.Tenant{ID: id}
	if deepModel != "" {
		tenant.DefaultSettings = &types.DefaultSettings{DeepVisionModelID: deepModel}
	}
	return context.WithValue(context.Background(), types.TenantInfoContextKey, tenant)
}

func TestDeepNeedsAVisionModelBeforeItIsAccepted(t *testing.T) {
	media.SetDeepAnalysisEnabled(true)
	t.Cleanup(func() { media.SetDeepAnalysisEnabled(false) })

	cases := []struct {
		name    string
		ctx     context.Context
		kb      *types.KnowledgeBase
		wantErr string
	}{
		{"kb vision model is enough", tenantCtx(1, ""), deepKB(1, true), ""},
		{"workspace deep model is enough", tenantCtx(1, "deep-model"), deepKB(1, false), ""},
		{"nothing configured is refused with a reason", tenantCtx(1, ""), deepKB(1, false), "视觉模型"},
		// A shared library belongs to another workspace; this caller's default
		// says nothing about it, so the worker decides instead of a false refusal.
		{"another workspace's library is not guessed at", tenantCtx(2, ""), deepKB(1, false), ""},
		{"no tenant in context is not guessed at", context.Background(), deepKB(1, false), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mode, err := ValidateVideoParseModeAllowed(c.ctx, c.kb, nil)
			if c.wantErr == "" {
				if err != nil || mode != types.VideoParseModeDeep {
					t.Fatalf("want deep accepted, got mode=%q err=%v", mode, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("want error containing %q, got mode=%q err=%v", c.wantErr, mode, err)
			}
		})
	}
}

func TestExplicitStandardIsNeverBlockedByDeepRequirements(t *testing.T) {
	media.SetDeepAnalysisEnabled(false)
	std := types.VideoParseModeStandard
	mode, err := ValidateVideoParseModeAllowed(tenantCtx(1, ""), deepKB(1, false), &types.KnowledgeProcessOverrides{VideoParseMode: &std})
	if err != nil || mode != types.VideoParseModeStandard {
		t.Fatalf("explicit standard must pass with deep off and no model, got mode=%q err=%v", mode, err)
	}
}

func TestSwitchOffStillBeatsAnyModel(t *testing.T) {
	media.SetDeepAnalysisEnabled(false)
	_, err := ValidateVideoParseModeAllowed(tenantCtx(1, "deep-model"), deepKB(1, true), nil)
	if err == nil || !strings.Contains(err.Error(), "未启用") {
		t.Fatalf("want the switch-off error, got %v", err)
	}
}

func TestDeepVisionModelPrefersTheWorkspaceChoice(t *testing.T) {
	eff := ResolveProcessConfig(deepKB(1, true), nil)
	if got := eff.DeepVisionModelID("  ws-deep "); got != "ws-deep" {
		t.Fatalf("workspace deep model should win and be trimmed, got %q", got)
	}
	if got := eff.DeepVisionModelID(""); got != "kb-vision" {
		t.Fatalf("falls back to the library's vision model, got %q", got)
	}
	if got := ResolveProcessConfig(deepKB(1, false), nil).DeepVisionModelID(""); got != "" {
		t.Fatalf("no model anywhere must be empty, got %q", got)
	}
}
