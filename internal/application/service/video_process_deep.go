package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/media"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/hibiken/asynq"
)

// Failure codes for deep runs. They are stable strings the UI can map to
// actionable messages; the free-text detail goes to the log and error_message.
const (
	videoFailDeepModel    = "VIDEO_DEEP_MODEL_UNAVAILABLE"
	videoFailDeepTooLong  = "VIDEO_DEEP_TOO_LONG"
	videoFailDeepEngine   = "VIDEO_DEEP_ENGINE_FAILED"
	videoFailDeepTimeout  = "VIDEO_DEEP_TIMEOUT"
	videoFailDeepCoverage = "VIDEO_DEEP_LOW_COVERAGE"
	videoFailDeepInvalid  = "VIDEO_DEEP_INVALID_RESULT"
)

// deepFailure ends a deep run with a specific code and no retry: every cause
// here (no model, video too long, invalid result) is something another
// attempt with the same inputs cannot fix. It writes the same three rows the
// generic failure handler does, then returns a SkipRetry error so that handler
// stays out of the way.
func (p *VideoProcessor) deepFailure(ctx context.Context, run *types.VideoRun, asset *types.VideoAsset,
	knowledge *types.Knowledge, firstRun bool, code string, cause error) error {
	failureCtx := context.WithoutCancel(ctx)
	p.db.WithContext(failureCtx).Model(&types.VideoRun{}).
		Where("id = ? AND status <> ?", run.ID, "cancelled").
		Updates(map[string]any{"status": "failed", "failure_code": code})
	p.db.WithContext(failureCtx).Model(&types.VideoAsset{}).
		Where("knowledge_id = ? AND current_run_id = ? AND status <> ?", knowledge.ID, run.ID, "cancelled").
		Updates(map[string]any{"status": "failed", "failure_code": code})
	if firstRun {
		p.db.WithContext(failureCtx).Model(&types.Knowledge{}).
			Where("id = ? AND tenant_id = ? AND parse_status NOT IN ?", knowledge.ID, run.TenantID,
				[]string{types.ParseStatusDeleting, types.ParseStatusCancelled}).
			Updates(map[string]any{"parse_status": types.ParseStatusFailed, "error_message": code + ": " + cause.Error()})
	}
	logger.Warnf(ctx, "Deep video run %s failed (%s): %v", run.ID, code, cause)
	return fmt.Errorf("%s: %w: %w", code, cause, asynq.SkipRetry)
}

// processDeep runs one deep-mode video. The standard pipeline's frame OCR and
// captions are not run at all: rea-video owns the visual analysis, and the
// frames, evidence and chunks come from its result.
func (p *VideoProcessor) processDeep(ctx context.Context, fileSvc interfaces.FileService, sourcePath string,
	meta media.VideoMetadata, run *types.VideoRun, asset *types.VideoAsset, knowledge *types.Knowledge,
	kb *types.KnowledgeBase, effective types.EffectiveProcessConfig) error {
	firstRun := asset.ActiveRunID == ""
	fail := func(code string, cause error) error {
		return p.deepFailure(ctx, run, asset, knowledge, firstRun, code, cause)
	}
	deploy := media.LoadDeepDeployment()
	if max := deploy.MaxDuration.Milliseconds(); meta.DurationMS > max {
		return fail(videoFailDeepTooLong, fmt.Errorf("video is %d s, deep analysis accepts up to %d s",
			meta.DurationMS/1000, max/1000))
	}
	workspaceModel := ""
	if tenant, ok := types.TenantInfoFromContext(ctx); ok && tenant.DefaultSettings != nil {
		workspaceModel = tenant.DefaultSettings.DeepVisionModelID
	}
	modelID := effective.DeepVisionModelID(workspaceModel)
	if modelID == "" {
		return fail(videoFailDeepModel, errors.New("this knowledge base has no vision model configured for deep analysis"))
	}
	model, err := p.models.GetModelByID(ctx, modelID)
	if err != nil || model == nil || model.Parameters.BaseURL == "" || model.Parameters.APIKey == "" {
		return fail(videoFailDeepModel, errors.New("the configured vision model has no usable endpoint or key"))
	}

	if err := p.setStage(ctx, run, "deep_prepare"); err != nil {
		return err
	}
	workDir, err := os.MkdirTemp("", "weknora-deep-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workDir)
	working := filepath.Join(workDir, "work.mp4")
	if err := makeWorkingCopy(ctx, sourcePath, working); err != nil {
		return fail(videoFailDeepEngine, err)
	}

	// The proxy carries rea-video's calls; ours (below) are counted against the
	// same total, so rea-video gets what is left after reserving them.
	reserved := deploy.MaxShots + 1
	upstreamBudget := deploy.MaxVLMCalls - reserved
	if upstreamBudget < 1 {
		return fail(videoFailDeepModel, fmt.Errorf("call budget %d is too small for %d reserved follow-up calls",
			deploy.MaxVLMCalls, reserved))
	}
	proxy, err := media.StartVLMProxy(media.VLMProxyConfig{
		UpstreamBaseURL: model.Parameters.BaseURL, APIKey: model.Parameters.APIKey,
		Inject:   thinkingOffFields(model),
		MaxCalls: upstreamBudget,
	})
	if err != nil {
		return err
	}
	defer proxy.Close()

	if err := p.setStage(ctx, run, "deep_analyze"); err != nil {
		return err
	}
	started := time.Now()
	outDir := filepath.Join(workDir, "out")
	breakdownPath, err := media.RunReaVideo(ctx, media.ReaVideoRunConfig{
		Binary: deploy.Binary, InputPath: working, OutDir: outDir, ModelsDir: deploy.ModelsDir,
		VLMBaseURL: proxy.URL(), VLMToken: proxy.Token(), VLMModel: model.Name,
		Lang: "zh", Timeout: deploy.Timeout,
	})
	if err != nil {
		switch {
		case errors.Is(err, media.ErrReaVideoTimeout):
			return fail(videoFailDeepTimeout, err)
		case ctx.Err() != nil:
			return err // cancelled: the generic handler leaves a cancelled run alone
		default:
			return fail(videoFailDeepEngine, err)
		}
	}
	raw, err := os.ReadFile(breakdownPath)
	if err != nil {
		return fail(videoFailDeepEngine, err)
	}
	breakdown, err := media.ParseReaBreakdown(raw)
	if err != nil {
		return fail(videoFailDeepInvalid, err)
	}

	if len(breakdown.Shots) > deploy.MaxShots {
		return fail(videoFailDeepTooLong, fmt.Errorf("video has %d shots, deep analysis accepts up to %d",
			len(breakdown.Shots), deploy.MaxShots))
	}
	analysis := media.BuildAnalysis(breakdown, model.Name)
	if err := media.AlignToProbe(analysis, meta.DurationMS); err != nil {
		return fail(videoFailDeepInvalid, err)
	}
	media.MarkMissingModelReadings(analysis, breakdown)
	vision, err := p.models.GetVLMModel(ctx, modelID)
	if err != nil {
		return fail(videoFailDeepModel, fmt.Errorf("vision model cannot be loaded: %w", err))
	}
	if err := p.setStage(ctx, run, "deep_followup"); err != nil {
		return err
	}
	followups := newCallBudget(int64(reserved))
	backfillDeep(ctx, vision, outDir, analysis, breakdown, followups,
		func() error { return p.ensureRunCurrent(ctx, run) })
	if ctx.Err() != nil {
		return ctx.Err()
	}
	stats := proxy.Stats()
	analysis.Budget = types.VideoAnalysisBudget{ModelCalls: stats.Calls + followups.Used(),
		RequestBytes: stats.RequestBytes, WallMS: time.Since(started).Milliseconds(),
		Exhausted: stats.BudgetExceeded}
	if err := media.CoverageError(analysis, deploy.MinCoverage); err != nil {
		return fail(videoFailDeepCoverage, err)
	}
	if err := analysis.Validate(); err != nil {
		return fail(videoFailDeepInvalid, err)
	}
	return p.publishDeep(ctx, fileSvc, outDir, run, analysis, breakdown, asset, knowledge, kb)
}

// deepWorkingScale caps the short side at 720 px and never upscales, for both
// landscape and portrait. Capping the width alone (min(1280,iw)) would leave a
// 1080x1920 portrait clip untouched, which the design doc measured at about ten
// times the cost of 720p with the same cuts and subtitles.
const deepWorkingScale = "scale=w=if(gt(iw\\,ih)\\,-2\\,min(720\\,iw)):h=if(gt(iw\\,ih)\\,min(720\\,ih)\\,-2),fps=30"

func makeWorkingCopy(ctx context.Context, src, dst string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-y", "-i", src,
		"-vf", deepWorkingScale, "-c:v", "libx264", "-preset", "veryfast", "-crf", "23",
		"-c:a", "aac", "-b:a", "96k", dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("convert to 720p working copy: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
