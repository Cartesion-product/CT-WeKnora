// Pure helpers for the deep video analysis views: mapping player time to a
// shot, filtering shots, and turning stored dimension values into display rows.
// No Vue or runtime app imports, so `tsx --test` can run them directly.

import type { VideoAnalysisPending, VideoAnalysisShot, VideoDimension, VideoProvenance } from '../types/videoAnalysis'

export function formatClock(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return '0:00'
  const total = Math.floor(ms / 1000)
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  const mm = h ? String(m).padStart(2, '0') : String(m)
  return `${h ? `${h}:` : ''}${mm}:${String(s).padStart(2, '0')}`
}

/** Index in `shots` of the shot playing at `ms`, or -1. Shots are sorted and non-overlapping. */
export function shotIndexAt(shots: Pick<VideoAnalysisShot, 'start_ms' | 'end_ms'>[], ms: number): number {
  let lo = 0
  let hi = shots.length - 1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    if (ms < shots[mid].start_ms) hi = mid - 1
    else if (ms >= shots[mid].end_ms) lo = mid + 1
    else return mid
  }
  return -1
}

/** Shot numbers (1-based) that have at least one pending item. */
export function pendingShotSet(pending: VideoAnalysisPending[]): Set<number> {
  const out = new Set<number>()
  for (const p of pending) if (p.shot) out.add(p.shot)
  return out
}

export interface ShotFilter {
  production?: string
  onlyPending?: boolean
}

export function filterShots(shots: VideoAnalysisShot[], pending: VideoAnalysisPending[], filter: ShotFilter): VideoAnalysisShot[] {
  const flagged = filter.onlyPending ? pendingShotSet(pending) : null
  return shots.filter(shot =>
    (!filter.production || shot.production === filter.production) &&
    (!flagged || flagged.has(shot.index)))
}

/**
 * The shot a chat citation points at, found by the segment it cites. A segment
 * belongs to one shot, so a missing or unknown id means there is nothing to say
 * rather than a guess at the nearest shot.
 */
export function shotForSegment(shots: VideoAnalysisShot[], segmentId?: string): VideoAnalysisShot | undefined {
  return segmentId ? shots.find((shot) => shot.segment_id === segmentId) : undefined
}

/** A download name that is safe on every OS: no path separators or reserved characters. */
export function exportFileName(videoName: string, format: string): string {
  const base = videoName.replace(/\.[^./\\]+$/, '').replace(/[\u0000-\u001f"\\/:*?<>|;,]/g, '').trim().slice(0, 80)
  return `${base || 'video-analysis'}.${format}`
}

/** Prompts for the shots that have one, in shot order, as a single copyable block. */
export function allPromptsText(shots: VideoAnalysisShot[]): string {
  return shots
    .filter((s) => s.prompt)
    .map((s) => `#${s.index}  ${formatClock(s.start_ms)}–${formatClock(s.end_ms)}\n${s.prompt}`)
    .join('\n\n')
}

/**
 * Production methods rea-video can report, in the order the legend explains
 * them. The raw value is an engine label such as `stop_motion`; the UI shows a
 * translated name and a one-line explanation from the locale files. A value not
 * in this list (a newer engine) is shown as it came, never dropped or guessed.
 */
export const PRODUCTION_METHODS = [
  'live_action', 'ai_video', 'avatar', 'cg_3d', 'code_render', 'screen_capture',
  'still_motion', 'static_hold', 'anim_2d', 'stop_motion', 'film_footage',
] as const

/** Transitions and camera movements the engine reports; same rule for unknown values. */
export const TRANSITION_KINDS = [
  'cut', 'jump', 'flash', 'fade', 'dissolve', 'wipe', 'slide', 'zoom', 'whip', 'spin', 'blur', 'glitch', 'shake', 'effect',
] as const
export const CAMERA_KINDS = [
  'static', 'static_with_subject_motion', 'planar_zoom_pan', 'handheld_like', 'smooth_move',
] as const

type Translate = (key: string) => string
type Exists = (key: string) => boolean

/**
 * `<group>.<value>` from the locale, or the raw value when the locale has no
 * entry for it, so a label the table does not know still reaches the reader.
 */
export function labelOf(group: 'production' | 'transition' | 'camera', value: string | undefined, t: Translate, te: Exists): string {
  if (!value) return ''
  const key = `videoKnowledge.analysis.${group}.${value}`
  return te(key) ? t(key) : value
}

/** The explanation line for a production method, or '' when there is none. */
export function productionHint(value: string | undefined, t: Translate, te: Exists): string {
  if (!value) return ''
  const key = `videoKnowledge.analysis.productionHint.${value}`
  return te(key) ? t(key) : ''
}

/** Distinct production labels in first-seen order, for the filter dropdown. */
export function productionLabels(shots: VideoAnalysisShot[]): string[] {
  const seen: string[] = []
  for (const s of shots) if (s.production && !seen.includes(s.production)) seen.push(s.production)
  return seen
}

/**
 * How a dimension should be shown. `unavailable` and `not_applicable` carry the
 * reason the reader needs; `both` means a measurement and a model reading exist
 * and are shown side by side rather than merged.
 */
export type DimensionState = 'both' | 'measured' | 'seen' | 'not_applicable' | 'unavailable' | 'empty'

export function dimensionState(d?: VideoDimension): DimensionState {
  if (!d) return 'empty'
  const hasSeen = !!d.seen && Object.keys(d.seen).length > 0
  const hasMeasured = !!d.measured && Object.keys(d.measured).length > 0
  if (hasSeen && hasMeasured) return 'both'
  if (hasSeen) return 'seen'
  if (hasMeasured) return 'measured'
  if (d.not_applicable?.trim()) return 'not_applicable'
  if (d.unavailable?.trim()) return 'unavailable'
  return 'empty'
}

export interface DisplayRow { key: string; value: string }

function show(v: unknown): string {
  if (v === null || v === undefined || v === '') return ''
  if (typeof v === 'number') return Number.isInteger(v) ? String(v) : String(Math.round(v * 100) / 100)
  if (typeof v === 'boolean') return v ? '✓' : '✗'
  if (Array.isArray(v)) return v.map(show).filter(Boolean).join('、')
  if (typeof v === 'object') return Object.entries(v as Record<string, unknown>).map(([k, x]) => `${k}: ${show(x)}`).filter(s => !s.endsWith(': ')).join('；')
  return String(v)
}

/** Key/value rows for a measured or seen map; empty values are dropped, never shown as blanks. */
export function displayRows(values?: Record<string, unknown>): DisplayRow[] {
  if (!values) return []
  const rows: DisplayRow[] = []
  for (const [key, raw] of Object.entries(values)) {
    const value = show(raw)
    if (value) rows.push({ key, value })
  }
  return rows
}

export function provenanceOf(d: DimensionState): VideoProvenance | null {
  if (d === 'seen') return 'seen'
  if (d === 'measured') return 'measured'
  return null
}

const PRODUCTION_HUES = [210, 28, 150, 330, 265, 55, 185, 0, 95, 300, 240]

/** Stable colour per production label; the label text is always shown beside it. */
export function productionColor(label: string | undefined, all: string[]): string {
  const i = label ? all.indexOf(label) : -1
  if (i < 0) return 'hsl(220 8% 62%)'
  return `hsl(${PRODUCTION_HUES[i % PRODUCTION_HUES.length]} 55% 48%)`
}

/** Bar heights (0..1) for the cut-density curve; flat input yields a flat curve, not NaN. */
export function normalizeDensity(values: number[]): number[] {
  const max = Math.max(0, ...values.filter(Number.isFinite))
  return values.map(v => (max > 0 && Number.isFinite(v) ? v / max : 0))
}
