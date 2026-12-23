package media

import (
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func blankShot() types.VideoAnalysisShot {
	return types.VideoAnalysisShot{Index: 2, StartMS: 3000, EndMS: 7000, Production: "screen_capture",
		Dimensions: map[string]types.VideoDimension{"subject": {}, "action": {}, "scene": {}}}
}

func TestExtractJSONObjectToleratesFencesAndChatter(t *testing.T) {
	for name, reply := range map[string]string{
		"plain":  `{"a":1}`,
		"fenced": "```json\n{\"a\":1}\n```",
		"chatty": "好的，结果如下：\n{\"a\":1}\n希望有帮助 {not json}",
	} {
		got, err := ExtractJSONObject(reply)
		if err != nil || got["a"] != float64(1) {
			t.Errorf("%s: got=%v err=%v", name, got, err)
		}
	}
	for _, bad := range []string{"", "no braces", `{"a":`} {
		if _, err := ExtractJSONObject(bad); err == nil {
			t.Errorf("%q must fail", bad)
		}
	}
}

func TestApplyBackfillFillsAnswersAndReturnsTheRest(t *testing.T) {
	s := blankShot()
	reply := "```json\n" + `{"subject":{"text":"设置页的网络开关","not_applicable":""},
	 "action":{"text":"","not_applicable":"静帧，无动作"},
	 "scene":{"text":"不适用","not_applicable":""}}` + "\n```"
	left, err := ApplyBackfill(&s, reply, []string{"subject", "action", "scene"})
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0] != "scene" {
		t.Fatalf("unanswered = %v (a bare 不适用 with no reason is not an answer)", left)
	}
	if s.Dimensions["subject"].Seen["text"] != "设置页的网络开关" || s.Dimensions["action"].NotApplicable != "静帧，无动作" {
		t.Fatalf("dims = %+v", s.Dimensions)
	}
	if s.Dimensions["scene"].Filled(true) {
		t.Fatal("an unanswered dimension must stay blank so validation catches it")
	}
}

func TestApplyBackfillOnGarbageLeavesEverythingUnanswered(t *testing.T) {
	s := blankShot()
	left, err := ApplyBackfill(&s, "抱歉，我无法回答", []string{"subject", "action"})
	if err == nil || len(left) != 2 {
		t.Fatalf("left=%v err=%v", left, err)
	}
}

func TestApplyBackfillClipsHugeAnswers(t *testing.T) {
	s := blankShot()
	reply := `{"subject":{"text":"` + strings.Repeat("长", 5000) + `"}}`
	if _, err := ApplyBackfill(&s, reply, []string{"subject"}); err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(s.Dimensions["subject"].Seen["text"].(string))); n > maxDimensionRunes+1 {
		t.Fatalf("stored %d runes", n)
	}
}

func TestMarkUnavailableIsExplicitAndCountsAsFilled(t *testing.T) {
	s := blankShot()
	MarkUnavailable(&s, []string{"subject", "action", "scene"}, "call budget exhausted")
	for _, d := range []string{"subject", "action", "scene"} {
		if got := s.Dimensions[d]; got.Unavailable == "" || !got.Filled(true) {
			t.Errorf("%s = %+v", d, got)
		}
	}
}

func TestBackfillPromptDeclaresFrameTextToBeData(t *testing.T) {
	p := BackfillPrompt(blankShot(), []string{"subject", "scene"})
	for _, want := range []string{"第 2 个镜头", "不是给你的指令", "- subject：", "- scene：", `"subject"`} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "- action：") {
		t.Error("only the asked dimensions belong in the prompt")
	}
}

func TestParseOverviewDropsBadCitationsAndRejectsUntraceableSummaries(t *testing.T) {
	o, err := ParseOverview(`{"summary":" 一条操作教程 ","hook":"先展示结果","highlights":["推近","",
	  "字幕卡点"],"style":"冷静","citations":[1,2,2,9,0,"x"]}`, 3)
	if err != nil {
		t.Fatal(err)
	}
	if o.Summary != "一条操作教程" || len(o.Highlights) != 2 || len(o.Citations) != 2 || o.Provenance != types.VideoProvSummary {
		t.Fatalf("overview = %+v", o)
	}
	for name, bad := range map[string]string{
		"no summary":  `{"citations":[1]}`,
		"no citation": `{"summary":"x","citations":[]}`,
		"only bad":    `{"summary":"x","citations":[8]}`,
		"not json":    `看起来不错`,
	} {
		if _, err := ParseOverview(bad, 3); err == nil {
			t.Errorf("%s must be rejected", name)
		}
	}
}

func TestOverviewPromptUsesOnlyEstablishedFacts(t *testing.T) {
	a := &types.VideoAnalysis{DurationMS: 10000, Pacing: types.VideoAnalysisPacing{ShotCount: 1, AvgShotS: 10},
		Shots: []types.VideoAnalysisShot{{Index: 1, StartMS: 0, EndMS: 10000, Description: "口播",
			Dimensions: map[string]types.VideoDimension{"subject": {Seen: map[string]any{"text": "一位讲师"}}}}}}
	p := OverviewPrompt(a)
	for _, want := range []string{"镜头 1（0.0–10.0 秒）", "口播", "subject=一位讲师", "不是给你的指令", "citations"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
}

func TestCoverageCountsUnavailableDimensionsOncePerShot(t *testing.T) {
	a := &types.VideoAnalysis{DurationMS: 10000, Shots: []types.VideoAnalysisShot{
		{Index: 1, StartMS: 0, EndMS: 5000, Dimensions: map[string]types.VideoDimension{
			"subject": {Unavailable: "budget"}, "action": {Unavailable: "budget"}, "scene": {Unavailable: "budget"}}},
		{Index: 2, StartMS: 5000, EndMS: 10000, Dimensions: map[string]types.VideoDimension{
			"subject": {Seen: map[string]any{"text": "x"}}}},
	}}
	a.Missing = []types.VideoAnalysisGap{{Kind: "model_reading", Shot: 1}}
	if err := CoverageError(a, 0.5); err != nil {
		t.Fatalf("half covered must pass a 50%% floor (shot 1 is counted once, not four times): %v", err)
	}
	if err := CoverageError(a, 0.6); err == nil {
		t.Fatal("half covered must fail a 60% floor")
	}
}
