package media

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Deployment settings for the deep parse mode. They describe the media image,
// not a tenant choice, so they are environment variables rather than system
// settings: they only change when the image does.
const (
	ReaVideoBinEnv     = "REA_VIDEO_BIN"            // default: rea-video on PATH
	ReaVideoModelsEnv  = "REA_VIDEO_MODELS_DIR"     // baked-in models, read-only
	ReaVideoTimeoutEnv = "VIDEO_DEEP_TIMEOUT_MIN"   // wall clock per video
	ReaVideoMaxCallEnv = "VIDEO_DEEP_MAX_VLM_CALLS" // model requests per video
	ReaVideoMaxShotEnv = "VIDEO_DEEP_MAX_SHOTS"     // analysed shots per video
	ReaVideoMaxMSEnv   = "VIDEO_DEEP_MAX_MINUTES"   // longest video accepted
	ReaVideoMinCoverEn = "VIDEO_DEEP_MIN_COVERAGE"  // share of runtime the model must have read
)

type DeepDeployment struct {
	Binary      string
	ModelsDir   string
	Timeout     time.Duration
	MaxVLMCalls int
	MaxShots    int
	MaxDuration time.Duration
	MinCoverage float64
}

// LoadDeepDeployment reads the deployment settings, with the pilot limits from
// the design doc (10 minutes of video, 120 analysed segments) as defaults.
func LoadDeepDeployment() DeepDeployment {
	return DeepDeployment{
		Binary:      strings.TrimSpace(os.Getenv(ReaVideoBinEnv)),
		ModelsDir:   envOr(ReaVideoModelsEnv, "/opt/rea-video/models"),
		Timeout:     time.Duration(envInt(ReaVideoTimeoutEnv, 40)) * time.Minute,
		MaxVLMCalls: envInt(ReaVideoMaxCallEnv, 240),
		MaxShots:    envInt(ReaVideoMaxShotEnv, 120),
		MaxDuration: time.Duration(envInt(ReaVideoMaxMSEnv, 10)) * time.Minute,
		MinCoverage: envFloat(ReaVideoMinCoverEn, 0.6),
	}
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key))); err == nil && n > 0 {
		return n
	}
	return def
}

func envFloat(key string, def float64) float64 {
	if f, err := strconv.ParseFloat(strings.TrimSpace(os.Getenv(key)), 64); err == nil && f > 0 && f <= 1 {
		return f
	}
	return def
}
