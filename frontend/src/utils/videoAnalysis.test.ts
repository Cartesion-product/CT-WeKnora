import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  allPromptsText, exportFileName, shotForSegment,
  dimensionState, displayRows, filterShots, formatClock, normalizeDensity, pendingShotSet,
  productionColor, productionLabels, shotIndexAt,
  CAMERA_KINDS, PRODUCTION_METHODS, TRANSITION_KINDS, labelOf, productionHint,
} from './videoAnalysis'
import enUS from '../i18n/locales/en-US'
import jaJP from '../i18n/locales/ja-JP'
import koKR from '../i18n/locales/ko-KR'
import ruRU from '../i18n/locales/ru-RU'
import zhCN from '../i18n/locales/zh-CN'
import zhTW from '../i18n/locales/zh-TW'
import type { VideoAnalysisShot } from '../types/videoAnalysis'

const shot = (index: number, start_ms: number, end_ms: number, production?: string): VideoAnalysisShot =>
  ({ index, start_ms, end_ms, production, dimensions: {} })

test('formatClock', () => {
  assert.equal(formatClock(0), '0:00')
  assert.equal(formatClock(65_000), '1:05')
  assert.equal(formatClock(3_725_000), '1:02:05')
  assert.equal(formatClock(-1), '0:00')
  assert.equal(formatClock(NaN), '0:00')
})

test('shotIndexAt follows the player and returns -1 outside every shot', () => {
  const shots = [shot(1, 0, 1000), shot(2, 1000, 2500), shot(3, 3000, 4000)]
  assert.equal(shotIndexAt(shots, 0), 0)
  assert.equal(shotIndexAt(shots, 999), 0)
  assert.equal(shotIndexAt(shots, 1000), 1) // end is exclusive
  assert.equal(shotIndexAt(shots, 2700), -1) // gap between shots
  assert.equal(shotIndexAt(shots, 3999), 2)
  assert.equal(shotIndexAt(shots, 4000), -1)
  assert.equal(shotIndexAt([], 10), -1)
})

test('filters combine and "only pending" uses the whole-video pending list', () => {
  const shots = [shot(1, 0, 1, 'screen_capture'), shot(2, 1, 2, 'live_action'), shot(3, 2, 3, 'screen_capture')]
  const pending = [{ kind: 'dimension_unavailable', shot: 3, dimension: 'subject', reason: 'x' },
    { kind: 'overview', reason: 'no shot' }]
  assert.deepEqual([...pendingShotSet(pending)], [3])
  assert.deepEqual(filterShots(shots, pending, { production: 'screen_capture' }).map(s => s.index), [1, 3])
  assert.deepEqual(filterShots(shots, pending, { production: 'screen_capture', onlyPending: true }).map(s => s.index), [3])
  assert.deepEqual(filterShots(shots, pending, {}).map(s => s.index), [1, 2, 3])
  assert.deepEqual(productionLabels(shots), ['screen_capture', 'live_action'])
})

test('dimensionState never reports a silent blank as filled', () => {
  assert.equal(dimensionState(undefined), 'empty')
  assert.equal(dimensionState({}), 'empty')
  assert.equal(dimensionState({ measured: { a: 1 } }), 'measured')
  assert.equal(dimensionState({ seen: { a: 'x' } }), 'seen')
  assert.equal(dimensionState({ measured: { a: 1 }, seen: { a: 'x' } }), 'both')
  assert.equal(dimensionState({ not_applicable: 'pure graphic' }), 'not_applicable')
  assert.equal(dimensionState({ unavailable: 'call failed' }), 'unavailable')
  assert.equal(dimensionState({ not_applicable: '  ' }), 'empty')
})

test('displayRows drops empty values and formats numbers', () => {
  const rows = displayRows({ shot_size: '中景', area: 0.2012, n: 3, none: null, blank: '', tags: ['a', 'b'], ok: true })
  assert.deepEqual(rows, [
    { key: 'shot_size', value: '中景' }, { key: 'area', value: '0.2' }, { key: 'n', value: '3' },
    { key: 'tags', value: 'a、b' }, { key: 'ok', value: '✓' },
  ])
  assert.deepEqual(displayRows(undefined), [])
})

test('productionColor is stable and falls back for unknown labels', () => {
  const all = ['a', 'b']
  assert.equal(productionColor('a', all), productionColor('a', all))
  assert.notEqual(productionColor('a', all), productionColor('b', all))
  assert.equal(productionColor(undefined, all), productionColor('zzz', all))
})

test('normalizeDensity handles flat and empty input without NaN', () => {
  assert.deepEqual(normalizeDensity([0, 0, 0]), [0, 0, 0])
  assert.deepEqual(normalizeDensity([]), [])
  assert.deepEqual(normalizeDensity([1, 2, 4]), [0.25, 0.5, 1])
})

test('a citation maps to its shot by segment id, never by guessing', () => {
  const shots = [
    { index: 1, start_ms: 0, end_ms: 3000, segment_id: 's1', dimensions: {} },
    { index: 2, start_ms: 3000, end_ms: 7000, segment_id: 's2', production: 'screen_recording', dimensions: {} },
  ]
  assert.equal(shotForSegment(shots, 's2')?.index, 2)
  assert.equal(shotForSegment(shots, 'missing'), undefined)
  assert.equal(shotForSegment(shots, undefined), undefined)
  assert.equal(shotForSegment([], 's1'), undefined)
})

test('export names cannot carry a path or reserved character', () => {
  assert.equal(exportFileName('演示.mp4', 'zip'), '演示.zip')
  assert.equal(exportFileName('../../etc/passwd.mp4', 'md'), '....etcpasswd.md')
  assert.equal(exportFileName('a"b:c*.mp4', 'html'), 'abc.html')
  assert.equal(exportFileName('', 'json'), 'video-analysis.json')
  assert.equal(exportFileName('长'.repeat(200) + '.mp4', 'zip'), '长'.repeat(80) + '.zip')
})

test('the all-prompts block skips shots with no prompt and keeps order', () => {
  const shots = [
    { index: 1, start_ms: 0, end_ms: 3000, prompt: '设置页开关', dimensions: {} },
    { index: 2, start_ms: 3000, end_ms: 6000, dimensions: {} },
    { index: 3, start_ms: 6000, end_ms: 9000, prompt: '点击保存', dimensions: {} },
  ]
  const text = allPromptsText(shots)
  assert.ok(text.indexOf('设置页开关') < text.indexOf('点击保存'))
  assert.ok(!text.includes('#2'))
  assert.equal(allPromptsText([]), '')
})

// A tiny stand-in for vue-i18n over one locale's analysis block.
function i18nFor(locale: any) {
  const lookup = (key: string): unknown =>
    key.split('.').reduce<any>((node, part) => (node == null ? undefined : node[part]), locale)
  return { t: (key: string) => String(lookup(key) ?? key), te: (key: string) => typeof lookup(key) === 'string' }
}

test('an engine label shows its translated name; an unknown one is shown as it came, never dropped', () => {
  const { t, te } = i18nFor(zhCN)
  assert.equal(labelOf('production', 'stop_motion', t, te), '定格动画')
  assert.equal(labelOf('production', 'ai_video', t, te), 'AI 生成视频')
  assert.equal(labelOf('transition', 'flash', t, te), '闪白')
  assert.equal(labelOf('camera', 'planar_zoom_pan', t, te), '平面推拉摇移')
  assert.equal(labelOf('production', 'hologram_2030', t, te), 'hologram_2030')
  assert.equal(labelOf('production', undefined, t, te), '')
  assert.equal(productionHint('hologram_2030', t, te), '')
})

test('every method, transition and camera value has a name in all six languages, and every method has an explanation', () => {
  const locales = { zhCN, zhTW, enUS, jaJP, koKR, ruRU }
  for (const [name, locale] of Object.entries(locales)) {
    const { t, te } = i18nFor(locale)
    for (const v of PRODUCTION_METHODS) {
      assert.ok(te(`videoKnowledge.analysis.production.${v}`), `${name} production.${v}`)
      assert.ok(te(`videoKnowledge.analysis.productionHint.${v}`), `${name} productionHint.${v}`)
      assert.notEqual(labelOf('production', v, t, te), v, `${name} production.${v} was left untranslated`)
    }
    for (const v of TRANSITION_KINDS) assert.ok(te(`videoKnowledge.analysis.transition.${v}`), `${name} transition.${v}`)
    for (const v of CAMERA_KINDS) assert.ok(te(`videoKnowledge.analysis.camera.${v}`), `${name} camera.${v}`)
    for (const k of ['productionNote', 'pendingHint', 'pendingAction', 'checklistHint', 'legendTitle', 'legendToggle']) {
      assert.ok(te(`videoKnowledge.analysis.${k}`), `${name} ${k}`)
    }
  }
})

test('the pending explanation tells the reader there is nothing to click', () => {
  const { t } = i18nFor(zhCN)
  const text = t('videoKnowledge.analysis.pendingHint')
  assert.ok(text.includes('没有确认按钮'))
  assert.ok(text.includes('重新解析'))
})
