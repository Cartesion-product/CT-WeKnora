package media

import (
	"os"
	"strconv"
	"strings"
	"sync/atomic"
)

// DeepAnalysisEnabledEnv is the process-level fallback for the video deep
// parse mode master switch. System Settings (video.deep_analysis_enabled)
// override it when a row has been pushed by SystemSettingService.
const DeepAnalysisEnabledEnv = "VIDEO_DEEP_ANALYSIS_ENABLED"

// DeepAnalysisEnabledSettingKey is the system_settings registry key.
const DeepAnalysisEnabledSettingKey = "video.deep_analysis_enabled"

// deepAnalysisEnabledOverride is the runtime-tunable source. Nil means
// "SystemSettingService has not pushed yet"; DeepAnalysisEnabled then reads
// the env, matching the preload window and tests that only Setenv.
var deepAnalysisEnabledOverride atomic.Pointer[bool]

// SetDeepAnalysisEnabled records the resolved 3-tier value (DB > env >
// false). Called at system_settings preload, Update, Reset, and pubsub reload.
func SetDeepAnalysisEnabled(enabled bool) {
	v := enabled
	deepAnalysisEnabledOverride.Store(&v)
}

// ClearDeepAnalysisEnabledOverride restores env-only resolution. Tests that
// construct SystemSettingService can otherwise leak a preload push into later
// Setenv-based cases in the same package.
func ClearDeepAnalysisEnabledOverride() {
	deepAnalysisEnabledOverride.Store(nil)
}

// DeepAnalysisEnabled reports whether this deployment allows the video deep
// parse mode to run at all. Off by default: a knowledge base can still carry
// "deep" as its default, but every request resolving to deep is rejected
// with an explicit error while this is off, never silently downgraded to
// standard. Empty or unparsable env values are false.
func DeepAnalysisEnabled() bool {
	if p := deepAnalysisEnabledOverride.Load(); p != nil {
		return *p
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(os.Getenv(DeepAnalysisEnabledEnv)))
	return err == nil && parsed
}
