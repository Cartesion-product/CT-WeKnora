// Decides what the video parse-mode cards show. Kept free of Vue so the rules in
// the design doc (never silently downgrade deep to standard, explicit standard
// beats a deep default) can be tested directly.

import type { VideoParseMode } from '../types/knowledgeProcess'

export type DeepUnavailableReason = 'switch_off' | 'too_long' | 'no_model' | ''

export interface ModeCardInput {
  /** The knowledge base's own default. Empty or unknown reads as standard. */
  kbDefault?: string
  /** Mode the user picked earlier in this dialog, if any. */
  selected?: VideoParseMode
  /** Mode of the last published run; reparse pre-selects this. */
  lastPublished?: string
  /** What the dialog was opened for. Upload and batch reparse pre-select the KB default. */
  context: 'upload' | 'reparse' | 'batch_reparse' | 'kb_settings'
  /** Instance master switch (capability `video.deep_analysis`). */
  deepEnabled: boolean
  deepReasonKey?: DeepUnavailableReason
}

export interface ModeCardState {
  selected: VideoParseMode
  /** True when the selection is deep but deep cannot run: the dialog must block submit. */
  blocked: boolean
  blockedReason: DeepUnavailableReason
  deepDisabled: boolean
  deepReason: DeepUnavailableReason
  /** Which card carries the "本库默认" tag. */
  defaultMode: VideoParseMode
}

const norm = (m?: string): VideoParseMode => (m === 'deep' ? 'deep' : 'standard')

export function resolveModeCards(input: ModeCardInput): ModeCardState {
  const defaultMode = norm(input.kbDefault)
  const deepReason: DeepUnavailableReason = input.deepEnabled ? (input.deepReasonKey || '') : (input.deepReasonKey || 'switch_off')
  const deepDisabled = deepReason !== ''

  // An explicit choice made in this dialog always wins; otherwise the context
  // decides what is pre-selected.
  let selected: VideoParseMode
  if (input.selected) selected = input.selected
  else if (input.context === 'reparse') selected = norm(input.lastPublished || input.kbDefault)
  else selected = defaultMode

  // Never fall back to standard on the user's behalf. A deep selection that
  // cannot run stays selected and blocks submit, so the user must pick standard.
  const blocked = selected === 'deep' && deepDisabled
  return { selected, blocked, blockedReason: blocked ? deepReason : '', deepDisabled, deepReason, defaultMode }
}

/**
 * The value to put in `process_config.video_parse_mode`. The upload and reparse
 * dialogs always send what they show, so a default that changes while the
 * dialog is open cannot change what runs. Returns undefined only when there is
 * no video in the batch (the field must not be sent for other file types).
 */
export function parseModeForRequest(state: ModeCardState, batchHasVideo: boolean): VideoParseMode | undefined {
  return batchHasVideo ? state.selected : undefined
}

export interface DeepEstimate { videos: number; totalMs: number; overLimit: number }

/** Rough wall-clock for the cost line: deep runs take about 0.7–1.4x the video length plus model calls. */
export function estimateDeepMinutes(totalMs: number): { min: number; max: number } {
  const minutes = totalMs / 60000
  return { min: Math.max(1, Math.round(minutes * 0.7)), max: Math.max(1, Math.round(minutes * 1.4 + 1)) }
}
