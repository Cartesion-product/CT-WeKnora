package media

import (
	"os"
	"strings"
	"testing"
)

func TestParseReaBreakdownRealFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/rea_breakdown_3shots.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseReaBreakdown(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Shots) != 3 || b.Source.Duration != 10 {
		t.Fatalf("shots=%d duration=%v", len(b.Shots), b.Source.Duration)
	}
	s := b.Shots[1]
	if s.Start != 3 || s.End != 7 || s.TransitionIn != "cut" {
		t.Fatalf("shot 2 = %+v", s)
	}
	if s.Base.Label != "code_render" || s.Features.Camera != "static_with_subject_motion" {
		t.Fatalf("label=%q camera=%q", s.Base.Label, s.Features.Camera)
	}
	if got := s.Aspects["framing"].Measured["shot_size"]; got != "中景" {
		t.Fatalf("framing shot_size = %v", got)
	}
	p := ComputePacing(b.Shots, b.Source.Duration)
	if p.ShotCount != 3 || p.AvgShotS != 3.33 || p.MedianShotS != 3 ||
		p.MinShotS != 3 || p.MaxShotS != 4 || p.CutsPerMinute != 12 || p.Class != PacingSteady {
		t.Fatalf("pacing = %+v", p)
	}
	if len(p.CutDensityCurve) != 2 || p.CutDensityCurve[0] != 1 || p.CutDensityCurve[1] != 1 {
		t.Fatalf("density = %v", p.CutDensityCurve)
	}
}

func TestParseReaBreakdownRejectsBadInput(t *testing.T) {
	cases := map[string]string{
		"not json":      `{`,
		"other schema":  `{"schema":"rea_video.breakdown.v2","source":{"duration":5},"shots":[{"start":0,"end":5}]}`,
		"no shots":      `{"schema":"rea_video.breakdown.v1","source":{"duration":5},"shots":[]}`,
		"overlap":       `{"schema":"rea_video.breakdown.v1","source":{"duration":9},"shots":[{"start":0,"end":5},{"start":4,"end":9}]}`,
		"past the end":  `{"schema":"rea_video.breakdown.v1","source":{"duration":5},"shots":[{"start":0,"end":9}]}`,
		"empty range":   `{"schema":"rea_video.breakdown.v1","source":{"duration":5},"shots":[{"start":2,"end":2}]}`,
		"zero duration": `{"schema":"rea_video.breakdown.v1","source":{"duration":0},"shots":[{"start":0,"end":1}]}`,
	}
	for name, doc := range cases {
		if _, err := ParseReaBreakdown([]byte(doc)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestClassifyPacing(t *testing.T) {
	cases := []struct {
		name string
		lens []float64
		want PacingClass
	}{
		{"calm", []float64{8, 7, 9}, PacingCalm},
		{"steady", []float64{4, 3, 5}, PacingSteady},
		{"dynamic", []float64{2, 1.6, 2.4}, PacingDynamic},
		{"fast", []float64{0.5, 0.8, 0.7, 0.6}, PacingFast},
		{"variable", []float64{0.4, 0.4, 0.4, 20}, PacingVariable},
	}
	for _, c := range cases {
		sum := 0.0
		for _, l := range c.lens {
			sum += l
		}
		if got := classifyPacing(sum/float64(len(c.lens)), c.lens); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

func TestSafeJoinRejectsEscapes(t *testing.T) {
	root := t.TempDir()
	if p, err := SafeJoin(root, "shots/shot_001.jpg"); err != nil || !strings.HasPrefix(p, root) {
		t.Fatalf("inside path: %q %v", p, err)
	}
	for _, bad := range []string{"../etc/passwd", "shots/../../x", "/etc/passwd", ""} {
		if _, err := SafeJoin(root, bad); err == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
}

func TestReaFixtureAssetsAreReadable(t *testing.T) {
	data, _ := os.ReadFile("testdata/rea_breakdown_3shots.json")
	b, err := ParseReaBreakdown(data)
	if err != nil {
		t.Fatal(err)
	}
	if b.Assets.Storyboard != "storyboard.jpg" || b.Shots[0].Assets.FirstFrame != "shots/shot_001_first.jpg" {
		t.Fatalf("assets = %+v / %+v", b.Assets, b.Shots[0].Assets)
	}
}
