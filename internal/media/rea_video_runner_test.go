package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestReaVideoEnvIsAWhitelist(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "leak-me")
	t.Setenv("GOOGLE_API_KEY", "leak-me-too")
	t.Setenv("REA_GEMINI_MODEL", "x")
	t.Setenv("DB_PASSWORD", "secret")
	t.Setenv("PATH", "/usr/bin")
	env := strings.Join(reaVideoEnv(ReaVideoRunConfig{OutDir: "/out", ModelsDir: "/models",
		VLMBaseURL: "http://127.0.0.1:1", VLMToken: "tok", VLMModel: "m"}), "\n")
	for _, bad := range []string{"GEMINI", "GOOGLE", "DB_PASSWORD", "leak-me", "secret"} {
		if strings.Contains(env, bad) {
			t.Errorf("child env must not contain %q:\n%s", bad, env)
		}
	}
	for _, want := range []string{"REA_VIDEO_MODELS=/models", "REA_VLM_BASE_URL=http://127.0.0.1:1",
		"REA_VLM_API_KEY=tok", "REA_VLM_MODEL=m", "REA_VLM_MEDIA=frames", "PATH=/usr/bin"} {
		if !strings.Contains(env, want) {
			t.Errorf("child env is missing %q", want)
		}
	}
}

func TestReaVideoArgsDisableDownloadingAndVideoOnlyStages(t *testing.T) {
	args := strings.Join(reaVideoArgs(ReaVideoRunConfig{InputPath: "in.mp4", OutDir: "out", Lang: "fr"}), " ")
	for _, want := range []string{"decompose in.mp4 -o out", "--vlm", "--no-whole", "--no-moments",
		"--no-stems", "--no-asr", "--no-speakers", "--lang zh", "--workers 3", "--max-vlm-shots 60"} {
		if !strings.Contains(args, want) {
			t.Errorf("args missing %q: %s", want, args)
		}
	}
	if en := strings.Join(reaVideoArgs(ReaVideoRunConfig{Lang: "en", MaxVLMShots: 12, Workers: 2}), " "); !strings.Contains(en, "--lang en") ||
		!strings.Contains(en, "--max-vlm-shots 12") || !strings.Contains(en, "--workers 2") {
		t.Errorf("explicit values were not used: %s", en)
	}
}

func fakeBinary(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell stub")
	}
	p := filepath.Join(t.TempDir(), "rea-video")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func baseCfg(t *testing.T, bin string) ReaVideoRunConfig {
	return ReaVideoRunConfig{Binary: bin, InputPath: "in.mp4", OutDir: filepath.Join(t.TempDir(), "run"),
		ModelsDir: "/models", VLMBaseURL: "http://127.0.0.1:1", VLMToken: "t", VLMModel: "m"}
}

func TestRunReaVideoSuccessReturnsBreakdownPath(t *testing.T) {
	cfg := baseCfg(t, fakeBinary(t, `echo '{}' > "$PWD/breakdown.json"`))
	path, err := RunReaVideo(context.Background(), cfg)
	if err != nil || filepath.Base(path) != "breakdown.json" {
		t.Fatalf("path=%q err=%v", path, err)
	}
}

func TestRunReaVideoFailureIncludesOutputTail(t *testing.T) {
	cfg := baseCfg(t, fakeBinary(t, `echo "boom: no ffmpeg" >&2; exit 3`))
	_, err := RunReaVideo(context.Background(), cfg)
	if err == nil || !strings.Contains(err.Error(), "boom: no ffmpeg") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunReaVideoMissingBreakdownIsAnError(t *testing.T) {
	cfg := baseCfg(t, fakeBinary(t, `exit 0`))
	if _, err := RunReaVideo(context.Background(), cfg); err == nil {
		t.Fatal("exit 0 without breakdown.json must fail")
	}
}

func TestRunReaVideoTimeoutIsDistinctFromCancel(t *testing.T) {
	cfg := baseCfg(t, fakeBinary(t, `exec sleep 30`))
	cfg.Timeout = 200 * time.Millisecond
	if _, err := RunReaVideo(context.Background(), cfg); !errors.Is(err, ErrReaVideoTimeout) {
		t.Fatalf("deadline err = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(200 * time.Millisecond); cancel() }()
	cfg.Timeout = 10 * time.Second
	if _, err := RunReaVideo(ctx, cfg); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel err = %v", err)
	}
}

func TestRunReaVideoRequiresInputs(t *testing.T) {
	if _, err := RunReaVideo(context.Background(), ReaVideoRunConfig{}); err == nil {
		t.Fatal("expected an error for an empty config")
	}
	cfg := baseCfg(t, "")
	cfg.VLMToken = ""
	if _, err := RunReaVideo(context.Background(), cfg); err == nil {
		t.Fatal("expected an error without a model endpoint")
	}
}
