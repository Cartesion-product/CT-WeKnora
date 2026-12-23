<script setup lang="ts">
// Timeline of shots (click to jump, current shot highlighted) with the
// cut-density curve underneath on the same time axis. Plain SVG/CSS; no chart lib.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { VideoAnalysisShot } from '@/types/videoAnalysis'
import { formatClock, labelOf, normalizeDensity, productionColor, productionLabels } from '@/utils/videoAnalysis'

const props = defineProps<{
  shots: VideoAnalysisShot[]
  durationMs: number
  currentMs: number
  cutDensity: number[]
  windowSeconds: number
  /** Indexes (1-based) of shots with something to confirm. */
  pendingShots?: Set<number>
}>()
const emit = defineEmits<{ (e: 'seek', ms: number, shotIndex: number): void }>()
const { t, te } = useI18n()

const labels = computed(() => productionLabels(props.shots))
const safeDuration = computed(() => Math.max(1, props.durationMs))
const bars = computed(() => normalizeDensity(props.cutDensity))
const cursor = computed(() => `${Math.min(100, Math.max(0, (props.currentMs / safeDuration.value) * 100))}%`)

function style(shot: VideoAnalysisShot) {
  return {
    left: `${(shot.start_ms / safeDuration.value) * 100}%`,
    width: `${Math.max(0.4, ((shot.end_ms - shot.start_ms) / safeDuration.value) * 100)}%`,
    background: productionColor(shot.production, labels.value),
  }
}
function label(shot: VideoAnalysisShot) {
  return t('videoKnowledge.analysis.shotBarLabel', { index: shot.index, start: formatClock(shot.start_ms), end: formatClock(shot.end_ms) })
}
</script>

<template>
  <div class="video-seg">
    <div class="video-seg__track" role="group" :aria-label="t('videoKnowledge.analysis.segmentBar')">
      <button v-for="shot in shots" :key="shot.index" type="button" class="video-seg__shot"
        :class="{ 'is-current': currentMs >= shot.start_ms && currentMs < shot.end_ms, 'is-pending': pendingShots?.has(shot.index) }"
        :style="style(shot)" :title="`${label(shot)}${shot.production ? ' · ' + labelOf('production', shot.production, t, te) : ''}`"
        :aria-label="label(shot)" @click="emit('seek', shot.start_ms, shot.index)" />
      <span class="video-seg__cursor" :style="{ left: cursor }" aria-hidden="true" />
    </div>
    <div v-if="bars.length" class="video-seg__density" role="img"
      :aria-label="t('videoKnowledge.analysis.cutDensity', { seconds: windowSeconds })">
      <span v-for="(h, i) in bars" :key="i" class="video-seg__bar" :style="{ height: `${Math.max(2, h * 100)}%` }" />
    </div>
    <div class="video-seg__axis"><span>0:00</span><span>{{ formatClock(durationMs) }}</span></div>
    <ul v-if="labels.length" class="video-seg__legend">
      <li v-for="name in labels" :key="name"><i :style="{ background: productionColor(name, labels) }" />{{ labelOf('production', name, t, te) }}</li>
    </ul>
  </div>
</template>

<style scoped>
.video-seg { min-width: 0; }
.video-seg__track { position: relative; height: 28px; background: var(--td-bg-color-secondarycontainer); border-radius: var(--app-radius-sm); overflow: hidden; }
.video-seg__shot { position: absolute; top: 0; bottom: 0; border: 0; border-right: 1px solid var(--td-bg-color-container); cursor: pointer; opacity: 0.75; padding: 0; }
.video-seg__shot:hover, .video-seg__shot.is-current { opacity: 1; }
.video-seg__shot.is-pending { box-shadow: inset 0 -4px 0 var(--td-warning-color); }
.video-seg__shot:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: -2px; z-index: 1; }
.video-seg__cursor { position: absolute; top: 0; bottom: 0; width: 2px; background: var(--td-text-color-primary); pointer-events: none; }
.video-seg__density { display: flex; align-items: flex-end; gap: 1px; height: 36px; margin-top: 6px; }
.video-seg__bar { flex: 1; min-width: 1px; background: var(--td-brand-color-4); }
.video-seg__axis { display: flex; justify-content: space-between; font-size: var(--app-text-xs); color: var(--td-text-color-placeholder); margin-top: 2px; }
.video-seg__legend { display: flex; flex-wrap: wrap; gap: 4px 12px; list-style: none; margin: 8px 0 0; padding: 0; font-size: var(--app-text-xs); color: var(--td-text-color-secondary); }
.video-seg__legend i { display: inline-block; width: 8px; height: 8px; border-radius: var(--app-radius-xs); margin-right: 4px; }
</style>
