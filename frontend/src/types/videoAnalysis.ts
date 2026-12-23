// Deep video analysis payload (GET /api/v1/knowledge/:id/video/analysis).
// Kept free of runtime imports so pure helpers and node tests can use it.

/** Where a statement came from. The UI must label it in words, not just colour. */
export type VideoProvenance = 'measured' | 'seen' | 'summary'

export interface VideoDimension {
  measured?: Record<string, unknown>
  seen?: Record<string, unknown>
  not_applicable?: string
  unavailable?: string
}

export const VIDEO_SHOT_DIMENSIONS = ['subject', 'action', 'scene', 'composition', 'camera'] as const
export type VideoShotDimension = typeof VIDEO_SHOT_DIMENSIONS[number]

export interface VideoAnalysisShot {
  index: number
  start_ms: number
  end_ms: number
  transition?: string
  production?: string
  camera_motion?: string
  keyframe_ms?: number[]
  dimensions: Partial<Record<VideoShotDimension, VideoDimension>>
  style?: Record<string, VideoDimension>
  description?: string
  description_provenance?: VideoProvenance
  segment_id?: string
  thumbnail_id?: string
  // Suggested prompt composed on the server from this shot's own readings; absent when it has none.
  prompt?: string
}

export interface VideoAnalysisPacing {
  shot_count: number
  avg_shot_s: number
  median_shot_s: number
  min_shot_s: number
  max_shot_s: number
  cuts_per_minute: number
  class: string
  window_s: number
  cut_density: number[]
}

export interface VideoAnalysisOverview {
  summary: string
  hook?: string
  highlights?: string[]
  style?: string
  provenance: VideoProvenance
  citations?: number[]
}

export interface VideoAnalysisPending {
  kind: string
  shot?: number
  dimension?: string
  start_ms?: number
  end_ms?: number
  reason: string
}

export interface VideoAnalysis {
  schema: string
  run_id: string
  processor_version: string
  pacing_version: string
  engine_commit: string
  model: string
  duration_ms: number
  shot_count: number
  pacing: VideoAnalysisPacing
  overview?: VideoAnalysisOverview
  pending: VideoAnalysisPending[]
  budget: { model_calls: number; request_bytes: number; wall_ms: number; exhausted: boolean }
  shots: VideoAnalysisShot[]
  next_offset: number | null
}
