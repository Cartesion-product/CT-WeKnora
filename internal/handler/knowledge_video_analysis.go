package handler

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	werrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/media"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const maxVideoAnalysisPage = 100

// videoAnalysisShot is one shot as the UI needs it: the stored analysis plus the
// segment and keyframe ids that tie it to the player, search hits and thumbnails.
type videoAnalysisShot struct {
	types.VideoAnalysisShot
	SegmentID   string `json:"segment_id,omitempty"`
	ThumbnailID string `json:"thumbnail_id,omitempty"`
	// Prompt is composed from the shot's own readings; the remake tab and the
	// export both show it, so it is built in one place.
	Prompt string `json:"prompt,omitempty"`
}

// videoAnalysisPending is something the reader should confirm by eye: evidence
// that is missing or a dimension the model could not read. It is computed over
// the whole video so the count is right even when shots are paged.
type videoAnalysisPending struct {
	Kind      string `json:"kind"`
	Shot      int    `json:"shot,omitempty"`
	Dimension string `json:"dimension,omitempty"`
	StartMS   int64  `json:"start_ms,omitempty"`
	EndMS     int64  `json:"end_ms,omitempty"`
	Reason    string `json:"reason"`
}

type videoAnalysisPage struct {
	Schema           string                       `json:"schema"`
	RunID            string                       `json:"run_id"`
	ProcessorVersion string                       `json:"processor_version"`
	PacingVersion    string                       `json:"pacing_version"`
	EngineCommit     string                       `json:"engine_commit"`
	Model            string                       `json:"model"`
	DurationMS       int64                        `json:"duration_ms"`
	ShotCount        int                          `json:"shot_count"`
	Pacing           types.VideoAnalysisPacing    `json:"pacing"`
	Overview         *types.VideoAnalysisOverview `json:"overview,omitempty"`
	Pending          []videoAnalysisPending       `json:"pending"`
	Budget           types.VideoAnalysisBudget    `json:"budget"`
	Shots            []videoAnalysisShot          `json:"shots"`
	NextOffset       *int                         `json:"next_offset"`
}

// buildVideoAnalysisPage turns a stored analysis into one response page. It is
// pure so the paging and pending rules can be tested without a database.
// segments are in shot order; thumbs maps segment id to its first keyframe id.
func buildVideoAnalysisPage(runID string, a *types.VideoAnalysis, segments []types.VideoSegment,
	thumbs map[string]string, offset, limit int) videoAnalysisPage {
	page := videoAnalysisPage{
		Schema: a.Schema, RunID: runID, ProcessorVersion: a.ProcessorVersion, PacingVersion: a.PacingVersion,
		EngineCommit: a.EngineCommit, Model: a.Model, DurationMS: a.DurationMS, ShotCount: len(a.Shots),
		Pacing: a.Pacing, Overview: a.Overview, Budget: a.Budget,
		Pending: []videoAnalysisPending{}, Shots: []videoAnalysisShot{},
	}
	for _, gap := range a.Missing {
		page.Pending = append(page.Pending, videoAnalysisPending{Kind: gap.Kind, Shot: gap.Shot,
			StartMS: gap.StartMS, EndMS: gap.EndMS, Reason: gap.Reason})
	}
	for _, shot := range a.Shots {
		for _, dim := range types.VideoShotDimensions {
			if reason := strings.TrimSpace(shot.Dimensions[dim].Unavailable); reason != "" {
				page.Pending = append(page.Pending, videoAnalysisPending{Kind: "dimension_unavailable", Shot: shot.Index,
					Dimension: dim, StartMS: shot.StartMS, EndMS: shot.EndMS, Reason: reason})
			}
		}
	}
	if offset < 0 {
		offset = 0
	}
	end := offset + limit
	if end > len(a.Shots) {
		end = len(a.Shots)
	}
	for i := offset; i < end; i++ {
		row := videoAnalysisShot{VideoAnalysisShot: a.Shots[i], Prompt: media.ShotPrompt(a.Shots[i])}
		if i < len(segments) {
			row.SegmentID = segments[i].ID
			row.ThumbnailID = thumbs[segments[i].ID]
		}
		page.Shots = append(page.Shots, row)
	}
	if end < len(a.Shots) {
		next := end
		page.NextOffset = &next
	}
	return page
}

// GetVideoAnalysis returns the published run's deep analysis: the overview in
// full on every page, and the per-shot results paged. A knowledge item whose
// published run is a standard parse has no analysis and gets a 404, which the
// UI uses to fall back to the standard detail.
// @Summary 读取已发布的深度视频解析
// @Description 按镜头分页。没有已发布的深度结果时返回 404。
// @Tags 视频上传与解析
// @Produce json
// @Param id path string true "视频知识条目 ID"
// @Param offset query int false "起始偏移" default(0) minimum(0)
// @Param limit query int false "每页镜头数" default(50) minimum(1) maximum(100)
// @Success 200 {object} handler.DataResponse{data=videoAnalysisPage}
// @Failure 400 {object} werrors.AppError "参数或配置错误"
// @Failure 401 {object} werrors.AppError "未认证"
// @Failure 403 {object} werrors.AppError "权限不足"
// @Failure 404 {object} werrors.AppError "资源不存在"
// @Security Bearer
// @Security ApiKeyAuth
// @Router /knowledge/{id}/video/analysis [get]
func (h *KnowledgeHandler) GetVideoAnalysis(c *gin.Context) {
	knowledge, _, err := h.resolveKnowledgeAndValidateKBAccess(c, c.Param("id"), types.OrgRoleViewer)
	if err != nil {
		videoError(c, err)
		return
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 {
		videoError(c, werrors.NewBadRequestError("Invalid analysis page offset"))
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || limit < 1 || limit > maxVideoAnalysisPage {
		videoError(c, werrors.NewBadRequestError("Analysis page limit must be between 1 and 100"))
		return
	}
	_, run, segments, thumbs, err := h.videoRepo.GetPublishedAnalysis(c.Request.Context(), knowledge.TenantID, knowledge.ID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		videoError(c, werrors.NewNotFoundError("Video analysis not found"))
		return
	}
	if err != nil {
		videoError(c, werrors.NewInternalServerError("Cannot read video analysis"))
		return
	}
	if strings.TrimSpace(run.AnalysisJSON) == "" {
		videoError(c, werrors.NewNotFoundError("Video analysis not found"))
		return
	}
	analysis, err := types.ParseVideoAnalysis(run.AnalysisJSON)
	if err != nil {
		videoError(c, werrors.NewInternalServerError("Cannot read video analysis"))
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": buildVideoAnalysisPage(run.ID, analysis, segments, thumbs, offset, limit)})
}

// ExportVideoAnalysis downloads the published deep analysis as a Markdown
// report, a standalone HTML report, the structured JSON, or a ZIP of those with
// the keyframes. It reads the published run only, with the same read permission
// as the analysis itself.
// @Summary 导出深度视频分析报告
// @Description ZIP、HTML、Markdown 文件或完整分析 JSON。
// @Tags 视频上传与解析
// @Produce application/zip,text/html,text/markdown,application/json
// @Param id path string true "视频知识条目 ID"
// @Param format query string false "导出格式" Enums(zip,html,md,json) default(zip)
// @Success 200 {file} file
// @Failure 400 {object} werrors.AppError "参数或配置错误"
// @Failure 401 {object} werrors.AppError "未认证"
// @Failure 403 {object} werrors.AppError "权限不足"
// @Failure 404 {object} werrors.AppError "资源不存在"
// @Security Bearer
// @Security ApiKeyAuth
// @Router /knowledge/{id}/video/analysis/export [get]
func (h *KnowledgeHandler) ExportVideoAnalysis(c *gin.Context) {
	format := c.DefaultQuery("format", "zip")
	if format != "zip" && format != "html" && format != "md" && format != "json" {
		videoError(c, werrors.NewBadRequestError("format must be zip, html, md or json"))
		return
	}
	knowledge, effCtx, err := h.resolveKnowledgeAndValidateKBAccess(c, c.Param("id"), types.OrgRoleViewer)
	if err != nil {
		videoError(c, err)
		return
	}
	_, run, segments, thumbs, err := h.videoRepo.GetPublishedAnalysis(effCtx, knowledge.TenantID, knowledge.ID)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && strings.TrimSpace(run.AnalysisJSON) == "") {
		videoError(c, werrors.NewNotFoundError("Video analysis not found"))
		return
	}
	if err != nil {
		videoError(c, werrors.NewInternalServerError("Cannot read video analysis"))
		return
	}
	analysis, err := types.ParseVideoAnalysis(run.AnalysisJSON)
	if err != nil {
		videoError(c, werrors.NewInternalServerError("Cannot read video analysis"))
		return
	}
	export := media.DeepExport{Title: knowledge.FileName, Analysis: analysis}
	base := exportFileBase(knowledge.FileName)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	switch format {
	case "md":
		c.Header("Content-Disposition", `attachment; filename="`+base+`.md"`)
		c.Data(http.StatusOK, "text/markdown; charset=utf-8", []byte(export.Markdown()))
	case "html":
		c.Header("Content-Disposition", `attachment; filename="`+base+`.html"`)
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(export.HTML()))
	case "json":
		c.Header("Content-Disposition", `attachment; filename="`+base+`.json"`)
		c.JSON(http.StatusOK, analysis)
	default:
		frames := h.exportFrames(c, effCtx, knowledge, segments, thumbs, analysis)
		var buf bytes.Buffer
		if err := export.Zip(&buf, frames); err != nil {
			videoError(c, werrors.NewInternalServerError("Cannot build the export"))
			return
		}
		c.Header("Content-Disposition", `attachment; filename="`+base+`.zip"`)
		c.Data(http.StatusOK, "application/zip", buf.Bytes())
	}
}

// exportFrames reads each shot's first keyframe. A frame that cannot be read is
// left out: the package is still useful without it, and the report does not
// depend on any image.
func (h *KnowledgeHandler) exportFrames(c *gin.Context, ctx context.Context, knowledge *types.Knowledge,
	segments []types.VideoSegment, thumbs map[string]string, analysis *types.VideoAnalysis) []media.Frame {
	kb, err := h.kbService.GetKnowledgeBaseByID(ctx, knowledge.KnowledgeBaseID)
	if err != nil || kb == nil {
		return nil
	}
	const maxFrameBytes = 5 << 20
	var out []media.Frame
	for i := range analysis.Shots {
		if i >= len(segments) || len(out) >= media.MaxExportFrames {
			break
		}
		frameID := thumbs[segments[i].ID]
		if frameID == "" {
			continue
		}
		frame, err := h.videoRepo.GetActiveKeyframe(ctx, knowledge.TenantID, knowledge.ID, frameID)
		if err != nil {
			continue
		}
		storage, err := h.videoFinalStorage(ctx, kb, knowledge.TenantID, frame.FilePath)
		if err != nil {
			continue
		}
		reader, err := storage.GetFile(ctx, frame.FilePath)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(reader, maxFrameBytes+1))
		reader.Close()
		if err != nil || len(data) > maxFrameBytes {
			continue
		}
		out = append(out, media.Frame{Shot: analysis.Shots[i].Index, Data: data})
		if c.Request.Context().Err() != nil {
			break
		}
	}
	return out
}

// exportFileBase is a download name that cannot break out of the header.
func exportFileBase(name string) string {
	name = strings.TrimSuffix(name, filepath.Ext(name))
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || strings.ContainsRune(`"\/:*?<>|;,`, r) {
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "video-analysis"
	}
	if r := []rune(out); len(r) > 80 {
		out = string(r[:80])
	}
	return out
}
