package service

import (
	"github.com/Tencent/WeKnora/internal/models/api"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

// thinkingOffFields returns the request fields that switch thinking off for
// this model, spelled the way its vendor expects, or nil when the model cannot
// be switched off (or has no thinking control at all). rea-video builds its own
// requests and only knows reasoning_effort, so the proxy adds these.
//
// This follows the model's resolved catalog settings rather than hard-coding
// one vendor's field: DashScope takes enable_thinking, DeepSeek and Zhipu take
// thinking.type, vLLM-style servers take chat_template_kwargs, and sending the
// wrong one is silently ignored by some endpoints and rejected by others.
func thinkingOffFields(model *types.Model) map[string]any {
	resolved, err := chat.Resolve(chat.ConfigFromModel(model, "", ""))
	if err != nil || resolved == nil || resolved.API != api.APIOpenAICompletions {
		return nil
	}
	if !resolved.ThinkingLevels.Supports(api.ReasoningOff) {
		return nil
	}
	switch resolved.OpenAICompletions.ThinkingFormat {
	case api.ThinkingFormatEnableThinking:
		return map[string]any{"enable_thinking": false}
	case api.ThinkingFormatThinkingType:
		return map[string]any{"thinking": map[string]any{"type": "disabled"}}
	case api.ThinkingFormatChatTemplateKwargs:
		return map[string]any{"chat_template_kwargs": map[string]any{"enable_thinking": false}}
	default:
		return nil
	}
}
