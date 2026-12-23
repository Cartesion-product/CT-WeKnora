package service

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/media"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// deepSegmentText renders one shot as the text that gets chunked, embedded and
// searched. Measured facts come first and are labelled, so a retrieved chunk
// tells the reader (and the answering model) which statements are measurements
// and which are the vision model's reading.
func deepSegmentText(s types.VideoAnalysisShot) (measured, seen []string) {
	measured = append(measured, fmt.Sprintf("镜头 %d，%.1f–%.1f 秒", s.Index, float64(s.StartMS)/1000, float64(s.EndMS)/1000))
	if s.Transition != "" {
		measured = append(measured, "转场："+s.Transition)
	}
	if s.Production != "" {
		measured = append(measured, "制作方式："+s.Production)
	}
	if s.Camera != "" {
		measured = append(measured, "运镜："+s.Camera)
	}
	if s.Description != "" {
		seen = append(seen, s.Description)
	}
	for _, dim := range types.VideoShotDimensions {
		d := s.Dimensions[dim]
		if text := flattenSeen(d.Seen); text != "" {
			seen = append(seen, dim+"："+text)
		} else if d.NotApplicable != "" {
			seen = append(seen, dim+"：不适用（"+d.NotApplicable+"）")
		}
	}
	return measured, seen
}

func flattenSeen(m map[string]any) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sortStrings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, "；")
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// publishDeep stores a validated analysis and its per-shot segments, evidence
// and keyframes under the run, then hands off to the same publish path the
// standard mode uses (index, atomic switch of the active run, old-run cleanup).
// Nothing becomes searchable until publish switches the active run.
func (p *VideoProcessor) publishDeep(ctx context.Context, fileSvc interfaces.FileService, runDir string,
	run *types.VideoRun, analysis *types.VideoAnalysis, breakdown *media.ReaBreakdown,
	asset *types.VideoAsset, knowledge *types.Knowledge, kb *types.KnowledgeBase) error {
	if err := p.setStage(ctx, run, "deep_store"); err != nil {
		return err
	}
	rawAnalysis, err := analysis.Marshal()
	if err != nil {
		return err
	}
	var savedFiles []string
	cleanupFiles := func() {
		for _, f := range savedFiles {
			_ = fileSvc.DeleteFile(ctx, f)
		}
	}

	err = p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// A retry after a partial write must not duplicate rows or leave files
		// behind from the failed attempt.
		for _, table := range []any{&types.VideoKeyframe{}, &types.VideoEvidence{}, &types.VideoSegment{}} {
			if err := tx.Where("run_id = ?", run.ID).Delete(table).Error; err != nil {
				return err
			}
		}
		for i, shot := range analysis.Shots {
			segment := types.VideoSegment{ID: uuid.NewString(), TenantID: run.TenantID,
				KnowledgeID: run.KnowledgeID, RunID: run.ID, StartMS: shot.StartMS, EndMS: shot.EndMS}
			if err := segment.Validate(analysis.DurationMS); err != nil {
				return err
			}
			if err := tx.Create(&segment).Error; err != nil {
				return err
			}
			measured, seen := deepSegmentText(shot)
			for _, ev := range []struct{ modality, text string }{
				{types.VideoModalityVLM, strings.Join(seen, "\n")},
			} {
				if strings.TrimSpace(ev.text) == "" {
					continue
				}
				frameMS := shot.StartMS
				evidence := types.VideoEvidence{ID: uuid.NewString(), TenantID: run.TenantID,
					KnowledgeID: run.KnowledgeID, RunID: run.ID, SegmentID: segment.ID,
					Modality: ev.modality, FrameMS: &frameMS, Text: ev.text,
					ModelVersion: analysis.Model, ConfigJSON: "{}"}
				if err := evidence.Validate(analysis.DurationMS); err != nil {
					return err
				}
				if err := tx.Create(&evidence).Error; err != nil {
					return err
				}
			}
			// Measured facts are stored as OCR-free text evidence on the same
			// frame so retrieval can match "快切" or "手持" queries; they are
			// labelled in the text itself and again in the stored analysis.
			if len(measured) > 0 {
				frameMS := shot.StartMS
				evidence := types.VideoEvidence{ID: uuid.NewString(), TenantID: run.TenantID,
					KnowledgeID: run.KnowledgeID, RunID: run.ID, SegmentID: segment.ID,
					Modality: types.VideoModalityVLM, FrameMS: &frameMS,
					Text: "【测得】" + strings.Join(measured, "；"), ModelVersion: media.ReaVideoCommit, ConfigJSON: "{}"}
				if err := tx.Create(&evidence).Error; err != nil {
					return err
				}
			}
			// One keyframe per shot is what the existing player and search
			// result UI render; the shot's first frame is the representative.
			if rel := breakdown.Shots[i].Assets.FirstFrame; rel != "" {
				path, err := media.SafeJoin(runDir, rel)
				if err != nil {
					return err
				}
				data, err := os.ReadFile(path)
				if err != nil {
					return fmt.Errorf("read keyframe of shot %d: %w", shot.Index, err)
				}
				saved, err := fileSvc.SaveBytes(ctx, data, run.TenantID,
					"video-"+run.KnowledgeID+"-deep-"+strconv.Itoa(shot.Index)+".jpg", false)
				if err != nil {
					return err
				}
				savedFiles = append(savedFiles, saved)
				if err := tx.Create(&types.VideoKeyframe{ID: uuid.NewString(), TenantID: run.TenantID,
					KnowledgeID: run.KnowledgeID, RunID: run.ID, SegmentID: segment.ID,
					FrameMS: shot.StartMS, FilePath: saved}).Error; err != nil {
					return err
				}
			}
		}
		return tx.Model(&types.VideoRun{}).Where("id = ?", run.ID).
			Updates(map[string]any{"analysis_json": rawAnalysis, "processor_version": media.DeepProcessorVersion,
				"total_windows": len(analysis.Shots), "completed_windows": len(analysis.Shots)}).Error
	})
	if err != nil {
		cleanupFiles()
		return err
	}
	if err := p.setStage(ctx, run, "index"); err != nil {
		return err
	}
	return p.publish(ctx, asset, run, knowledge, kb, analysis.DurationMS)
}
