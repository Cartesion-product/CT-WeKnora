package types

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
)

// KnowledgeProcessOverrides stores per-upload parse config overrides in knowledge metadata.
type KnowledgeProcessOverrides struct {
	// SummaryEnabled defaults to true when omitted for backward compatibility.
	SummaryEnabled           *bool                     `json:"summary_enabled,omitempty"`
	ParserEngineRules        []ParserEngineRule        `json:"parser_engine_rules,omitempty"`
	ChunkingConfig           *ChunkingConfig           `json:"chunking_config,omitempty"`
	EnableMultimodel         *bool                     `json:"enable_multimodel,omitempty"`
	VLMConfig                *VLMConfig                `json:"vlm_config,omitempty"`
	ASRConfig                *ASRConfig                `json:"asr_config,omitempty"`
	QuestionGenerationConfig *QuestionGenerationConfig `json:"question_generation_config,omitempty"`
	GraphEnabled             *bool                     `json:"graph_enabled,omitempty"`
	// ImageAttrsEnabled overrides the knowledge base's attribute-observed image
	// pipeline switch for this one document. nil keeps the knowledge base's
	// setting.
	ImageAttrsEnabled *bool `json:"image_attrs_enabled,omitempty"`
	// ImagePipelineID overrides which image pipeline runs for this one
	// document. nil keeps the knowledge base's resolved pipeline. When set,
	// ImagePipelineParams travels with it: the params of one pipeline are
	// meaningless to another, so the pair is replaced as a unit.
	ImagePipelineID *ImagePipelineID `json:"image_pipeline,omitempty"`
	// ImagePipelineParams are the overridden pipeline's private tunables. They
	// are only applied together with ImagePipelineID.
	ImagePipelineParams map[string]any `json:"image_pipeline_params,omitempty"`
	// ImageVectorEnabled overrides image vector indexing for this document.
	// It does not change the KB-wide retrieval setting or embedding model.
	ImageVectorEnabled *bool `json:"image_vector_enabled,omitempty"`
	// ImageActions overrides rows of the attribute->work table for this document
	// (merged per action key on top of the knowledge base's table).
	// nil keeps the knowledge base's setting.
	ImageActions  *ImageActionsConfig `json:"image_actions,omitempty"`
	ExtractConfig *ExtractConfig      `json:"extract_config,omitempty"`
	// ParserEngineOverrides passes key-value configuration to docreader parsers
	// (e.g. pdf_force_scanned=true). Merged with workspace-level overrides in the
	// parse pipeline; per-upload values take priority on conflict.
	ParserEngineOverrides map[string]string `json:"parser_engine_overrides,omitempty"`
	// VideoParseMode overrides which parse mode (standard or deep) this one
	// video upload or reparse uses. nil inherits the knowledge base's
	// VideoConfig.ParseMode; an explicit "standard" must still override a
	// knowledge base default of "deep" (and vice versa), so nil and an empty
	// choice cannot share one zero value here.
	VideoParseMode *string `json:"video_parse_mode,omitempty"`
}

// EffectiveProcessConfig is the merged view used by the parse pipeline.
type EffectiveProcessConfig struct {
	SummaryEnabled           bool
	ChunkingConfig           ChunkingConfig
	EnableMultimodel         bool
	VLMConfig                VLMConfig
	ASRConfig                ASRConfig
	VideoConfig              VideoProcessConfig
	QuestionGenerationConfig QuestionGenerationConfig
	GraphEnabled             bool
	ImageAttrsEnabled        bool
	ImageVectorEnabled       bool
	ImageActions             ImageActionsConfig
	ImagePipelineID          ImagePipelineID
	// ImagePipelineParams carries every setting that pipeline declares, each
	// under that pipeline's slot — including the ones this layer needs to read
	// (the page-straightening mode, the OCR fallback clause). There is no second
	// copy of them above: a run reads this map for them, and the trace echoes
	// the same map, so what ran and what was recorded cannot disagree.
	ImagePipelineParams map[string]any
	ExtractConfig       ExtractConfig
}

// VideoProcessConfig controls the bounded frame extraction and OCR pipeline.
type VideoProcessConfig struct {
	FrameIntervalSeconds int    `json:"frame_interval_seconds"`
	MaxFrames            int    `json:"max_frames"`
	OCRLanguage          string `json:"ocr_language"`
	// ParseMode is this knowledge base's default video parse mode: "standard"
	// or "deep". Empty reads as standard, which matches every row written
	// before this field existed, so no migration is needed for old data.
	ParseMode string `json:"parse_mode,omitempty"`
}

const (
	// VideoParseModeStandard runs the existing fixed-interval frame/OCR
	// pipeline. It is the default for new and historical knowledge bases.
	VideoParseModeStandard = "standard"
	// VideoParseModeDeep runs rea-video based shot detection, forensics and
	// per-shot analysis instead of the standard pipeline.
	VideoParseModeDeep = "deep"
)

// ResolveVideoParseMode applies the priority explicit per-upload/reparse
// choice -> knowledge base default -> standard. It does not know about the
// instance-wide master switch; callers with access to SystemSettingService
// gate that separately so a disabled switch returns an explicit error
// instead of silently resolving back to standard.
func ResolveVideoParseMode(kbDefault string, override *string) string {
	if override != nil {
		if *override == VideoParseModeDeep {
			return VideoParseModeDeep
		}
		return VideoParseModeStandard
	}
	if kbDefault == VideoParseModeDeep {
		return VideoParseModeDeep
	}
	return VideoParseModeStandard
}

// DeepVisionModelID is the model deep analysis calls: the workspace's deep
// vision model when one is set, otherwise this knowledge base's own vision model
// if image captions are on. Empty means deep cannot run.
func (c EffectiveProcessConfig) DeepVisionModelID(workspaceDeepModelID string) string {
	if id := strings.TrimSpace(workspaceDeepModelID); id != "" {
		return id
	}
	if c.VLMConfig.IsEnabled() {
		return c.VLMConfig.ModelID
	}
	return ""
}

func DefaultVideoProcessConfig() VideoProcessConfig {
	return VideoProcessConfig{FrameIntervalSeconds: 15, MaxFrames: 120, OCRLanguage: "chi_sim+eng"}
}

func (c VideoProcessConfig) Effective() VideoProcessConfig {
	if c == (VideoProcessConfig{}) {
		return DefaultVideoProcessConfig()
	}
	return c
}

func (c VideoProcessConfig) Validate() error {
	if c.FrameIntervalSeconds < 1 || c.FrameIntervalSeconds > 60 || c.MaxFrames < 1 || c.MaxFrames > 300 {
		return fmt.Errorf("视频抽帧间隔需为 1-60 秒，最大帧数需为 1-300")
	}
	switch c.OCRLanguage {
	case "eng", "chi_sim", "chi_sim+eng":
	default:
		return fmt.Errorf("不支持的视频 OCR 语言")
	}
	switch c.ParseMode {
	case "", VideoParseModeStandard, VideoParseModeDeep:
		return nil
	default:
		return fmt.Errorf("不支持的视频解析方式")
	}
}

func (c VideoProcessConfig) Value() (driver.Value, error) { return json.Marshal(c) }

func (c *VideoProcessConfig) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	switch b := value.(type) {
	case []byte:
		return json.Unmarshal(b, c)
	case string:
		return json.Unmarshal([]byte(b), c)
	default:
		return fmt.Errorf("invalid video config database value %T", value)
	}
}
