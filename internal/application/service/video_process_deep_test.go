package service

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/hibiken/asynq"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func deepTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "deep.db")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&types.VideoRun{}, &types.VideoAsset{}, &types.Knowledge{},
		&types.VideoSegment{}, &types.VideoEvidence{}, &types.VideoKeyframe{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestDeepSegmentTextSeparatesMeasuredFromSeen(t *testing.T) {
	shot := types.VideoAnalysisShot{Index: 2, StartMS: 3000, EndMS: 7500, Transition: "cut",
		Production: "code_render", Camera: "static", Description: "界面里点击设置开关",
		Dimensions: map[string]types.VideoDimension{
			"subject": {Seen: map[string]any{"type": "设置页开关"}},
			"scene":   {NotApplicable: "纯界面"},
			"camera":  {Measured: map[string]any{"support": "fixed"}},
		}}
	measured, seen := deepSegmentText(shot)
	m := strings.Join(measured, "|")
	for _, want := range []string{"镜头 2，3.0–7.5 秒", "转场：cut", "制作方式：code_render", "运镜：static"} {
		if !strings.Contains(m, want) {
			t.Errorf("measured text missing %q: %s", want, m)
		}
	}
	s := strings.Join(seen, "|")
	for _, want := range []string{"界面里点击设置开关", "subject：设置页开关", "scene：不适用（纯界面）"} {
		if !strings.Contains(s, want) {
			t.Errorf("seen text missing %q: %s", want, s)
		}
	}
	if strings.Contains(s, "fixed") {
		t.Errorf("a bare measurement must not appear as a model reading: %s", s)
	}
}

func TestDeepFailureWritesCodeOnAllRowsAndSkipsRetry(t *testing.T) {
	db := deepTestDB(t)
	run := types.VideoRun{ID: "r1", TenantID: 1, KnowledgeID: "k1", Status: "processing", ParseMode: types.VideoParseModeDeep}
	asset := types.VideoAsset{KnowledgeID: "k1", TenantID: 1, CurrentRunID: "r1", Status: "processing"}
	knowledge := types.Knowledge{ID: "k1", TenantID: 1, ParseStatus: types.ParseStatusProcessing}
	for _, row := range []any{&run, &asset, &knowledge} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	p := &VideoProcessor{db: db}
	err := p.deepFailure(context.Background(), &run, &asset, &knowledge, true, videoFailDeepTooLong, errors.New("video is 700 s"))
	if !errors.Is(err, asynq.SkipRetry) {
		t.Fatalf("err must wrap SkipRetry: %v", err)
	}
	if !strings.Contains(err.Error(), videoFailDeepTooLong) || !strings.Contains(err.Error(), "video is 700 s") {
		t.Fatalf("err = %v", err)
	}
	var gotRun types.VideoRun
	var gotAsset types.VideoAsset
	var gotKnowledge types.Knowledge
	db.First(&gotRun, "id = ?", "r1")
	db.First(&gotAsset, "knowledge_id = ?", "k1")
	db.First(&gotKnowledge, "id = ?", "k1")
	if gotRun.Status != "failed" || gotRun.FailureCode != videoFailDeepTooLong ||
		gotAsset.Status != "failed" || gotAsset.FailureCode != videoFailDeepTooLong ||
		gotKnowledge.ParseStatus != types.ParseStatusFailed || !strings.Contains(gotKnowledge.ErrorMessage, videoFailDeepTooLong) {
		t.Fatalf("run=%+v asset=%+v knowledge=%+v", gotRun, gotAsset, gotKnowledge)
	}
}

// A reparse of an already published video fails without touching the
// knowledge's own status: the previously published version stays searchable.
func TestDeepFailureOfAReparseKeepsKnowledgeStatus(t *testing.T) {
	db := deepTestDB(t)
	run := types.VideoRun{ID: "r2", TenantID: 1, KnowledgeID: "k1", Status: "processing"}
	asset := types.VideoAsset{KnowledgeID: "k1", TenantID: 1, CurrentRunID: "r2", ActiveRunID: "r1", Status: "processing"}
	knowledge := types.Knowledge{ID: "k1", TenantID: 1, ParseStatus: types.ParseStatusCompleted}
	for _, row := range []any{&run, &asset, &knowledge} {
		db.Create(row)
	}
	p := &VideoProcessor{db: db}
	_ = p.deepFailure(context.Background(), &run, &asset, &knowledge, false, videoFailDeepCoverage, errors.New("30% covered"))
	var got types.Knowledge
	db.First(&got, "id = ?", "k1")
	if got.ParseStatus != types.ParseStatusCompleted {
		t.Fatalf("a failed reparse must not mark the published knowledge failed: %s", got.ParseStatus)
	}
}

func TestDeepWorkingScaleFilterIsValidForBothOrientations(t *testing.T) {
	// The filter must cap the SHORT side, not only the width: a 1080x1920
	// portrait clip is the common case for the short videos this mode targets.
	for _, want := range []string{"min(720", "gt(iw", "fps=30"} {
		if !strings.Contains(deepWorkingScale, want) {
			t.Errorf("scale filter lost %q: %s", want, deepWorkingScale)
		}
	}
	if strings.Contains(deepWorkingScale, "1280") {
		t.Error("capping only the width (1280) leaves portrait clips at full size")
	}
}

func TestFinalProcessorVersionFollowsParseMode(t *testing.T) {
	p := &VideoProcessor{}
	if got := p.finalProcessorVersion(&types.VideoRun{ParseMode: types.VideoParseModeDeep}); got == videoProcessorVersion {
		t.Fatalf("a deep run must not report the standard version: %s", got)
	}
	for _, mode := range []string{"", types.VideoParseModeStandard} {
		if got := p.finalProcessorVersion(&types.VideoRun{ParseMode: mode}); got != videoProcessorVersion {
			t.Fatalf("mode %q = %s", mode, got)
		}
	}
}

func TestCallBudgetNeverOverspendsUnderConcurrency(t *testing.T) {
	b := newCallBudget(50)
	var granted atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b.Take() {
				granted.Add(1)
			}
		}()
	}
	wg.Wait()
	if granted.Load() != 50 || b.Used() != 50 {
		t.Fatalf("granted=%d used=%d, want exactly 50", granted.Load(), b.Used())
	}
}

func TestThinkingOffFollowsTheModelsOwnSpelling(t *testing.T) {
	cases := []struct {
		name     string
		model    types.Model
		wantKey  string
		wantNone bool
	}{
		{"dashscope", types.Model{Name: "qwen3-vl-plus", Source: types.ModelSourceRemote,
			Parameters: types.ModelParameters{BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", Provider: "aliyun"}}, "enable_thinking", false},
		{"deepseek", types.Model{Name: "deepseek-v4", Source: types.ModelSourceRemote,
			Parameters: types.ModelParameters{BaseURL: "https://api.deepseek.com/v1", Provider: "deepseek"}}, "thinking", false},
	}
	for _, c := range cases {
		got := thinkingOffFields(&c.model)
		if c.wantNone {
			if got != nil {
				t.Errorf("%s: want no fields, got %v", c.name, got)
			}
			continue
		}
		if _, ok := got[c.wantKey]; !ok {
			t.Errorf("%s: want field %q, got %v", c.name, c.wantKey, got)
		}
	}
	// A model with no known vendor resolves to the generic OpenAI-compatible
	// baseline, which spells thinking-off as chat_template_kwargs (vLLM/SGLang).
	generic := thinkingOffFields(&types.Model{Name: "x", Source: types.ModelSourceRemote,
		Parameters: types.ModelParameters{BaseURL: "http://gpu-box:8000/v1"}})
	if _, ok := generic["chat_template_kwargs"]; !ok {
		t.Errorf("a generic endpoint should get chat_template_kwargs, got %v", generic)
	}
	// An always-on reasoning model declares off as null: there is nothing to
	// switch off, and sending the field would make the vendor reject the call.
	alwaysOn := thinkingOffFields(&types.Model{Name: "x", Source: types.ModelSourceRemote,
		Parameters: types.ModelParameters{BaseURL: "http://gpu-box:8000/v1",
			Spec: &types.ModelSpecOverride{ThinkingLevels: map[string]*string{"off": nil}}}})
	if alwaysOn != nil {
		t.Errorf("a model that cannot be switched off must get no fields, got %v", alwaysOn)
	}
}
