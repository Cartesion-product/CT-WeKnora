import { get, post, put } from '@/utils/request'

// DefaultSettings is the workspace's default model choice per slot. An empty
// ID leaves the slot to the deployment default.
export interface DefaultSettings {
  chat_model_id: string
  utility_model_id: string
  embedding_model_id: string
  rerank_model_id: string
  vlm_model_id: string
  asr_model_id: string
  // The vision model video deep analysis calls. Empty uses each knowledge
  // base's own vision model.
  deep_vision_model_id: string
}

export type DeepVisionCheckStatus = 'ok' | 'warn' | 'fail'

export interface DeepVisionCheck {
  key: 'usable' | 'multi_image' | 'thinking_off'
  status: DeepVisionCheckStatus
  // A short note from the endpoint, or a code such as no_endpoint.
  detail?: string
}

export interface DeepVisionCheckResult {
  ready: boolean
  checks: DeepVisionCheck[]
  latency_ms: number
}

// Sends one real two-image request with thinking switched off, so it costs one
// model call. Admin only. It covers the model; the media worker's own tools
// are not visible from here.
export function checkDeepVisionModel(modelId: string) {
  return post<{ success: boolean; data: DeepVisionCheckResult }>(
    `/api/v1/models/${encodeURIComponent(modelId)}/deep-vision-check`,
    {},
  )
}

export function getTenantDefaultSettings() {
  return get<{ success: boolean; data: DefaultSettings }>('/api/v1/tenants/kv/default-settings')
}

export function updateTenantDefaultSettings(settings: DefaultSettings) {
  return put<{ success: boolean; data: DefaultSettings }>('/api/v1/tenants/kv/default-settings', settings)
}
