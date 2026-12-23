<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getVideoKeyframeUrl } from '@/api/knowledge-base/video'
import { VIDEO_SHOT_DIMENSIONS, type VideoAnalysis, type VideoAnalysisShot } from '@/types/videoAnalysis'
import {
  dimensionState, displayRows, filterShots, formatClock, labelOf, pendingShotSet, productionColor, productionLabels, shotIndexAt,
} from '@/utils/videoAnalysis'
import VideoProductionLegend from './VideoProductionLegend.vue'
import VideoProvenanceTag from './VideoProvenanceTag.vue'

const props = defineProps<{
  knowledgeId: string
  analysis: VideoAnalysis
  shots: VideoAnalysisShot[]
  currentMs: number
  playbackToken: string
  /** Open this shot expanded (1-based), for links from chat references and the overview. */
  focusShot?: number
  onlyPending?: boolean
}>()
const emit = defineEmits<{ (e: 'seek', ms: number, shotIndex: number): void }>()
const { t, te } = useI18n()

const production = ref('')
const onlyPending = ref(!!props.onlyPending)
const follow = ref(true)
const expanded = ref<Set<number>>(new Set(props.focusShot ? [props.focusShot] : []))
const itemRefs = new Map<number, HTMLElement>()

const labels = computed(() => productionLabels(props.shots))
const visible = computed(() => filterShots(props.shots, props.analysis.pending, { production: production.value, onlyPending: onlyPending.value }))
const flagged = computed(() => pendingShotSet(props.analysis.pending))
const currentIndex = computed(() => {
  const i = shotIndexAt(props.shots, props.currentMs)
  return i < 0 ? 0 : props.shots[i].index
})

function toggle(index: number) {
  const next = new Set(expanded.value)
  if (next.has(index)) next.delete(index); else next.add(index)
  expanded.value = next
}
function thumb(shot: VideoAnalysisShot): string {
  return shot.thumbnail_id && props.playbackToken ? getVideoKeyframeUrl(props.knowledgeId, shot.thumbnail_id, props.playbackToken) : ''
}
function pendingReasons(shot: VideoAnalysisShot): string[] {
  return props.analysis.pending.filter(p => p.shot === shot.index).map(p =>
    p.dimension ? `${t(`videoKnowledge.analysis.dimension.${p.dimension}`)}：${p.reason}` : p.reason)
}
function setRef(index: number, el: unknown) {
  if (el) itemRefs.set(index, el as HTMLElement); else itemRefs.delete(index)
}
async function reveal(index: number) {
  await nextTick()
  itemRefs.get(index)?.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
}

// Follow the player, but never while the reader is interacting with a filter
// that hides the current shot, and never into a shot they have not asked for.
watch(currentIndex, (index) => { if (follow.value && index && visible.value.some(s => s.index === index)) void reveal(index) })
watch(() => props.focusShot, (index) => {
  if (!index) return
  production.value = ''
  onlyPending.value = false
  expanded.value = new Set([...expanded.value, index])
  void reveal(index)
}, { immediate: true })
watch(() => props.onlyPending, (v) => { onlyPending.value = !!v })
</script>

<template>
  <div class="video-shots">
    <div class="video-shots__bar">
      <label class="video-shots__field">
        <span>{{ t('videoKnowledge.analysis.filterProduction') }}</span>
        <select v-model="production">
          <option value="">{{ t('videoKnowledge.analysis.all') }}</option>
          <option v-for="name in labels" :key="name" :value="name">{{ labelOf('production', name, t, te) }}</option>
        </select>
      </label>
      <label class="video-shots__check"><input v-model="onlyPending" type="checkbox"> {{ t('videoKnowledge.analysis.onlyPending') }} ({{ flagged.size }})</label>
      <label class="video-shots__check"><input v-model="follow" type="checkbox"> {{ t('videoKnowledge.analysis.followPlayback') }}</label>
    </div>
    <VideoProductionLegend :methods="labels" />
    <p v-if="!visible.length" class="video-shots__empty" role="status">{{ t('videoKnowledge.analysis.noShots') }}</p>
    <ol v-else class="video-shots__list">
      <li v-for="shot in visible" :key="shot.index" :ref="el => setRef(shot.index, el)" class="video-shot"
        :class="{ 'is-current': shot.index === currentIndex, 'is-pending': flagged.has(shot.index) }">
        <div class="video-shot__row">
          <button type="button" class="video-shot__thumb" :aria-label="t('videoKnowledge.seek')" @click="emit('seek', shot.start_ms, shot.index)">
            <img v-if="thumb(shot)" :src="thumb(shot)" alt="" loading="lazy">
            <span v-else>#{{ shot.index }}</span>
          </button>
          <div class="video-shot__main">
            <div class="video-shot__meta">
              <button type="button" class="video-shot__time" @click="emit('seek', shot.start_ms, shot.index)">
                #{{ shot.index }} · {{ formatClock(shot.start_ms) }}–{{ formatClock(shot.end_ms) }}
              </button>
              <span v-if="shot.production" class="video-shot__tag">
                <i :style="{ background: productionColor(shot.production, labels) }" />{{ labelOf('production', shot.production, t, te) }}
              </span>
              <span v-if="shot.transition && shot.transition !== 'start'" class="video-shot__tag">{{ labelOf('transition', shot.transition, t, te) }}</span>
              <span v-if="flagged.has(shot.index)" class="video-shot__tag video-shot__tag--warn">{{ t('videoKnowledge.analysis.toConfirm') }}</span>
            </div>
            <p v-if="shot.description" class="video-shot__desc">
              {{ shot.description }} <VideoProvenanceTag v-if="shot.description_provenance" :provenance="shot.description_provenance" />
            </p>
            <button type="button" class="video-shot__toggle" :aria-expanded="expanded.has(shot.index)" @click="toggle(shot.index)">
              {{ expanded.has(shot.index) ? t('videoKnowledge.analysis.collapse') : t('videoKnowledge.analysis.expand') }}
            </button>
          </div>
        </div>
        <div v-if="expanded.has(shot.index)" class="video-shot__detail">
          <div v-if="pendingReasons(shot).length" class="video-shot__pending">
            <ul>
              <li v-for="(r, i) in pendingReasons(shot)" :key="i">{{ r }}</li>
            </ul>
            <p class="video-shot__pending-hint">{{ t('videoKnowledge.analysis.pendingHint') }}</p>
          </div>
          <table class="video-shot__dims">
            <caption class="sr-only">{{ t('videoKnowledge.analysis.fiveDimensions') }}</caption>
            <tbody>
              <tr v-for="dim in VIDEO_SHOT_DIMENSIONS" :key="dim">
                <th scope="row">{{ t(`videoKnowledge.analysis.dimension.${dim}`) }}</th>
                <td>
                  <template v-for="state in [dimensionState(shot.dimensions[dim])]" :key="state">
                    <p v-if="state === 'not_applicable'" class="video-shot__na">
                      {{ t('videoKnowledge.analysis.notApplicable') }}：{{ shot.dimensions[dim]?.not_applicable }}
                    </p>
                    <p v-else-if="state === 'unavailable'" class="video-shot__unavailable">
                      {{ t('videoKnowledge.analysis.unavailable') }}：{{ shot.dimensions[dim]?.unavailable }}
                    </p>
                    <p v-else-if="state === 'empty'" class="video-shot__unavailable">{{ t('videoKnowledge.analysis.unavailable') }}</p>
                    <div v-else class="video-shot__values" :class="{ 'is-both': state === 'both' }">
                      <div v-if="state === 'measured' || state === 'both'">
                        <VideoProvenanceTag provenance="measured" />
                        <span v-for="row in displayRows(shot.dimensions[dim]?.measured)" :key="row.key" class="video-shot__kv"><b>{{ row.key }}</b> {{ row.value }}</span>
                      </div>
                      <div v-if="state === 'seen' || state === 'both'">
                        <VideoProvenanceTag provenance="seen" />
                        <span v-for="row in displayRows(shot.dimensions[dim]?.seen)" :key="row.key" class="video-shot__kv"><b>{{ row.key }}</b> {{ row.value }}</span>
                      </div>
                    </div>
                  </template>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </li>
    </ol>
  </div>
</template>

<style scoped>
.video-shots { min-width: 0; }
.video-shots__bar { display: flex; flex-wrap: wrap; gap: 8px 16px; align-items: center; margin-bottom: 10px; font-size: var(--app-text-sm); }
.video-shots__field { display: inline-flex; align-items: center; gap: 6px; }
.video-shots__field select { padding: 2px 6px; border: 1px solid var(--td-component-border); border-radius: var(--app-radius-sm); background: var(--td-bg-color-container); color: inherit; }
.video-shots__check { display: inline-flex; align-items: center; gap: 4px; cursor: pointer; }
.video-shots__empty { color: var(--td-text-color-placeholder); padding: 12px 0; }
.video-shots__list { list-style: none; margin: 0; padding: 0; }
.video-shot { border-top: 1px solid var(--td-component-stroke); padding: 10px 0; }
.video-shot.is-current { border-left: 3px solid var(--td-brand-color); padding-left: 9px; }
.video-shot__row { display: flex; gap: 10px; min-width: 0; }
.video-shot__thumb { flex: none; width: 112px; height: 63px; border: 0; padding: 0; background: #111; color: #fff; cursor: pointer; border-radius: var(--app-radius-sm); overflow: hidden; display: grid; place-items: center; }
.video-shot__thumb img { width: 100%; height: 100%; object-fit: cover; }
.video-shot__main { min-width: 0; flex: 1; }
.video-shot__meta { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.video-shot__time { border: 0; background: none; color: var(--td-brand-color); font-weight: 600; cursor: pointer; padding: 0; }
.video-shot__tag { display: inline-flex; align-items: center; gap: 4px; padding: 0 6px; font-size: var(--app-text-xs); line-height: 18px; border-radius: var(--app-radius-sm); background: var(--td-bg-color-secondarycontainer); color: var(--td-text-color-secondary); }
.video-shot__tag i { width: 8px; height: 8px; border-radius: var(--app-radius-xs); }
.video-shot__tag--warn { background: var(--td-warning-color-1); color: var(--td-warning-color); }
.video-shot__desc { margin: 6px 0 4px; overflow-wrap: anywhere; font-size: var(--app-text-sm); }
.video-shot__toggle { border: 0; background: none; color: var(--td-text-color-secondary); cursor: pointer; padding: 0; font-size: var(--app-text-xs); }
.video-shot__thumb:focus-visible, .video-shot__time:focus-visible, .video-shot__toggle:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
.video-shot__detail { margin-top: 8px; }
.video-shot__pending { margin: 0 0 8px; padding: 6px 10px; background: var(--td-warning-color-1); border-radius: var(--app-radius-sm); font-size: var(--app-text-sm); }
.video-shot__pending ul { margin: 0; padding-left: 16px; }
.video-shot__pending-hint { margin: 6px 0 0; color: var(--td-text-color-secondary); font-size: var(--app-text-xs); }
.video-shot__dims { width: 100%; border-collapse: collapse; font-size: var(--app-text-sm); }
.video-shot__dims th { text-align: left; vertical-align: top; width: 64px; padding: 4px 8px 4px 0; color: var(--td-text-color-placeholder); font-weight: 500; white-space: nowrap; }
.video-shot__dims td { padding: 4px 0; }
.video-shot__dims p { margin: 0; }
.video-shot__values > div { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 10px; }
.video-shot__values.is-both > div + div { margin-top: 4px; padding-top: 4px; border-top: 1px dashed var(--td-component-stroke); }
.video-shot__kv { overflow-wrap: anywhere; }
.video-shot__kv b { font-weight: 500; color: var(--td-text-color-placeholder); margin-right: 2px; }
.video-shot__na { color: var(--td-text-color-secondary); }
.video-shot__unavailable { color: var(--td-warning-color); }
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
</style>
