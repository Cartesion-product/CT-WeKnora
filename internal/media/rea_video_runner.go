package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ReaVideoRunConfig is everything one rea-video child process needs.
type ReaVideoRunConfig struct {
	// Binary defaults to "rea-video" on PATH.
	Binary string
	// InputPath is the 720p working copy, OutDir an empty per-run directory.
	InputPath string
	OutDir    string
	// ModelsDir holds the models baked into the image (YuNet). The child must
	// never need to download anything at run time.
	ModelsDir string
	// VLMBaseURL and VLMToken point at the loopback VLMProxy, never at the real
	// endpoint, so the real API key never enters the child's environment.
	VLMBaseURL string
	VLMToken   string
	VLMModel   string
	Lang       string
	// MaxVLMShots caps per-shot model calls (rea-video's --max-vlm-shots).
	MaxVLMShots int
	Workers     int
	Timeout     time.Duration
}

// reaVideoEnv builds the child's whole environment from scratch. Inheriting
// the worker's environment is unsafe: GEMINI_API_KEY / GOOGLE_API_KEY would make
// rea-video fall back to sending the whole video to Google, and the worker's
// own secrets have no business in a third-party process.
func reaVideoEnv(cfg ReaVideoRunConfig) []string {
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + cfg.OutDir,
		"REA_VIDEO_MODELS=" + cfg.ModelsDir,
		"REA_VLM_BASE_URL=" + cfg.VLMBaseURL,
		"REA_VLM_API_KEY=" + cfg.VLMToken,
		"REA_VLM_MODEL=" + cfg.VLMModel,
		// The deployed vision model accepts images only (design doc section 8).
		"REA_VLM_MEDIA=frames",
		"REA_VLM_TIMEOUT=180",
		"PYTHONUNBUFFERED=1",
		"PYTHONDONTWRITEBYTECODE=1",
	}
	if v := os.Getenv("LANG"); v != "" {
		env = append(env, "LANG="+v)
	}
	return env
}

// reaVideoArgs pins every optional stage explicitly rather than trusting
// rea-video's defaults, which would download models from github.com (stems,
// ASR, speaker separation) or ask the model for video input it cannot take
// (whole-video analysis, special moments).
func reaVideoArgs(cfg ReaVideoRunConfig) []string {
	lang := cfg.Lang
	if lang != "en" {
		lang = "zh"
	}
	maxShots, workers := cfg.MaxVLMShots, cfg.Workers
	if maxShots <= 0 {
		maxShots = 60
	}
	if workers <= 0 {
		workers = 3
	}
	return []string{"decompose", cfg.InputPath, "-o", cfg.OutDir, "--vlm",
		"--no-whole", "--no-moments", "--no-stems", "--no-asr", "--no-speakers",
		"--lang", lang, "--workers", strconv.Itoa(workers), "--max-vlm-shots", strconv.Itoa(maxShots)}
}

// ErrReaVideoTimeout is returned when the child ran past its deadline.
var ErrReaVideoTimeout = errors.New("rea-video timed out")

// RunReaVideo runs one decompose and returns the path of breakdown.json. The
// context cancels the child; a hit deadline is reported as ErrReaVideoTimeout
// so the caller can tell "too slow for this video" from a crash.
func RunReaVideo(ctx context.Context, cfg ReaVideoRunConfig) (string, error) {
	if cfg.InputPath == "" || cfg.OutDir == "" || cfg.ModelsDir == "" {
		return "", errors.New("rea-video needs an input, an output directory and a models directory")
	}
	if cfg.VLMBaseURL == "" || cfg.VLMToken == "" || cfg.VLMModel == "" {
		return "", errors.New("rea-video needs a vision model endpoint")
	}
	if err := os.MkdirAll(cfg.OutDir, 0o755); err != nil {
		return "", err
	}
	runCtx := ctx
	if cfg.Timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, cfg.Timeout)
		defer cancel()
	}
	binary := cfg.Binary
	if binary == "" {
		binary = "rea-video"
	}
	cmd := exec.CommandContext(runCtx, binary, reaVideoArgs(cfg)...)
	cmd.Env = reaVideoEnv(cfg)
	cmd.Dir = cfg.OutDir
	var output bytes.Buffer
	cmd.Stdout = &limitedWriter{Writer: &output, remaining: 1 << 20}
	cmd.Stderr = &limitedWriter{Writer: &output, remaining: 1 << 20}
	if err := cmd.Run(); err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return "", ErrReaVideoTimeout
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("rea-video failed: %w: %s", err, tail(output.String(), 600))
	}
	path := filepath.Join(cfg.OutDir, "breakdown.json")
	if info, err := os.Stat(path); err != nil || info.Size() == 0 {
		return "", fmt.Errorf("rea-video finished without breakdown.json: %s", tail(output.String(), 600))
	}
	return path, nil
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return "..." + s[len(s)-n:]
	}
	return s
}
