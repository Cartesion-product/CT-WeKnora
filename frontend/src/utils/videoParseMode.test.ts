import assert from 'node:assert/strict'
import { test } from 'node:test'
import { estimateDeepMinutes, parseModeForRequest, resolveModeCards } from './videoParseMode'

test('upload pre-selects the knowledge base default and tags it', () => {
  const deep = resolveModeCards({ context: 'upload', kbDefault: 'deep', deepEnabled: true })
  assert.equal(deep.selected, 'deep')
  assert.equal(deep.defaultMode, 'deep')
  assert.equal(deep.blocked, false)
  const std = resolveModeCards({ context: 'upload', kbDefault: '', deepEnabled: true })
  assert.equal(std.selected, 'standard')
  assert.equal(std.defaultMode, 'standard')
})

test('an explicit standard choice beats a deep default, and is what gets sent', () => {
  const state = resolveModeCards({ context: 'upload', kbDefault: 'deep', selected: 'standard', deepEnabled: true })
  assert.equal(state.selected, 'standard')
  assert.equal(parseModeForRequest(state, true), 'standard')
})

test('deep default with deep unavailable is blocked, never silently downgraded', () => {
  const state = resolveModeCards({ context: 'upload', kbDefault: 'deep', deepEnabled: false })
  assert.equal(state.selected, 'deep')
  assert.equal(state.blocked, true)
  assert.equal(state.blockedReason, 'switch_off')
  assert.equal(state.deepDisabled, true)
  // The user resolves it by choosing standard explicitly.
  const fixed = resolveModeCards({ context: 'upload', kbDefault: 'deep', selected: 'standard', deepEnabled: false })
  assert.equal(fixed.blocked, false)
  assert.equal(fixed.selected, 'standard')
})

test('a more specific reason from the server is kept', () => {
  const state = resolveModeCards({ context: 'upload', kbDefault: 'deep', deepEnabled: true, deepReasonKey: 'too_long' })
  assert.equal(state.blocked, true)
  assert.equal(state.blockedReason, 'too_long')
})

test('reparse pre-selects the last published mode, batch reparse the KB default', () => {
  assert.equal(resolveModeCards({ context: 'reparse', kbDefault: 'standard', lastPublished: 'deep', deepEnabled: true }).selected, 'deep')
  assert.equal(resolveModeCards({ context: 'reparse', kbDefault: 'deep', lastPublished: '', deepEnabled: true }).selected, 'deep')
  assert.equal(resolveModeCards({ context: 'batch_reparse', kbDefault: 'standard', lastPublished: 'deep', deepEnabled: true }).selected, 'standard')
})

test('the mode is only sent when the batch has a video', () => {
  const state = resolveModeCards({ context: 'upload', kbDefault: 'deep', deepEnabled: true })
  assert.equal(parseModeForRequest(state, false), undefined)
  assert.equal(parseModeForRequest(state, true), 'deep')
})

test('unknown stored values read as standard', () => {
  assert.equal(resolveModeCards({ context: 'upload', kbDefault: 'weird', deepEnabled: true }).selected, 'standard')
})

test('estimate is never zero and ranges widen with length', () => {
  assert.deepEqual(estimateDeepMinutes(0), { min: 1, max: 1 })
  const ten = estimateDeepMinutes(10 * 60000)
  assert.ok(ten.min >= 7 && ten.max >= 14 && ten.max > ten.min)
})
