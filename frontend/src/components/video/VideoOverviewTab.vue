<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { VideoAnalysis, VideoAnalysisShot } from '@/types/videoAnalysis'
import { formatClock, pendingShotSet } from '@/utils/videoAnalysis'
import VideoProvenanceTag from './VideoProvenanceTag.vue'
import VideoSegmentBar from './VideoSegmentBar.vue'

const props = defineProps<{ analysis: VideoAnalysis; shots: VideoAnalysisShot[]; currentMs: number }>()
const emit = defineEmits<{ (e: 'seek', ms: number, shotIndex: number): void; (e: 'open-shots', onlyPending: boolean): void }>()
const { t } = useI18n()

const pacing = computed(() => props.analysis.pacing)
const overview = computed(() => props.analysis.overview)
const pendingShots = computed(() => pendingShotSet(props.analysis.pending))
const budgetSeconds = computed(() => Math.round(props.analysis.budget.wall_ms / 1000))

function pendingText(p: VideoAnalysis['pending'][number]): string {
  const where = p.shot ? t('videoKnowledge.analysis.shotN', { index: p.shot }) : t('videoKnowledge.analysis.wholeVideo')
  const dim = p.dimension ? ` · ${t(`videoKnowledge.analysis.dimension.${p.dimension}`)}` : ''
  return `${where}${dim}：${p.reason}`
}
</script>

<template>
  <div class="video-ov">
    <section v-if="overview" class="video-ov__block" :aria-label="t('videoKnowledge.analysis.summary')">
      <div class="video-ov__head">
        <h4>{{ t('videoKnowledge.analysis.summary') }}</h4>
        <VideoProvenanceTag :provenance="overview.provenance as any" />
      </div>
      <p class="video-ov__text">{{ overview.summary }}</p>
      <dl class="video-ov__facts">
        <template v-if="overview.hook"><dt>{{ t('videoKnowledge.analysis.hook') }}</dt><dd>{{ overview.hook }}</dd></template>
        <template v-if="overview.style"><dt>{{ t('videoKnowledge.analysis.style') }}</dt><dd>{{ overview.style }}</dd></template>
      </dl>
      <ul v-if="overview.highlights?.length" class="video-ov__list">
        <li v-for="(h, i) in overview.highlights" :key="i">{{ h }}</li>
      </ul>
      <p v-if="overview.citations?.length" class="video-ov__cites">
        {{ t('videoKnowledge.analysis.basedOn') }}
        <button v-for="c in overview.citations" :key="c" type="button" class="video-ov__link"
          @click="shots[c - 1] && emit('seek', shots[c - 1].start_ms, c)">#{{ c }}</button>
      </p>
    </section>
    <section v-else class="video-ov__block video-ov__block--warn" role="status">
      {{ t('videoKnowledge.analysis.noOverview') }}
    </section>

    <section class="video-ov__block" :aria-label="t('videoKnowledge.analysis.pacing')">
      <div class="video-ov__head">
        <h4>{{ t('videoKnowledge.analysis.pacing') }}</h4>
        <VideoProvenanceTag provenance="measured" />
      </div>
      <dl class="video-ov__metrics">
        <div><dt>{{ t('videoKnowledge.analysis.shotCount') }}</dt><dd>{{ pacing.shot_count }}</dd></div>
        <div><dt>{{ t('videoKnowledge.analysis.avgShot') }}</dt><dd>{{ pacing.avg_shot_s.toFixed(1) }}s</dd></div>
        <div><dt>{{ t('videoKnowledge.analysis.cutsPerMinute') }}</dt><dd>{{ pacing.cuts_per_minute.toFixed(1) }}</dd></div>
        <div><dt>{{ t('videoKnowledge.analysis.pacingClass') }}</dt><dd>{{ t(`videoKnowledge.analysis.pacingClasses.${pacing.class}`) }}</dd></div>
      </dl>
      <VideoSegmentBar :shots="shots" :duration-ms="analysis.duration_ms" :current-ms="currentMs"
        :cut-density="pacing.cut_density" :window-seconds="pacing.window_s" :pending-shots="pendingShots"
        @seek="(ms, i) => emit('seek', ms, i)" />
    </section>

    <section class="video-ov__block" :class="{ 'video-ov__block--warn': analysis.pending.length }"
      :aria-label="t('videoKnowledge.analysis.pending')">
      <div class="video-ov__head">
        <h4>{{ t('videoKnowledge.analysis.pending') }} <span class="video-ov__count">{{ analysis.pending.length }}</span></h4>
        <button v-if="analysis.pending.some(p => p.shot)" type="button" class="video-ov__link" @click="emit('open-shots', true)">
          {{ t('videoKnowledge.analysis.viewPendingShots') }}
        </button>
      </div>
      <p v-if="!analysis.pending.length" class="video-ov__muted">{{ t('videoKnowledge.analysis.nothingPending') }}</p>
      <p v-else class="video-ov__muted">{{ t('videoKnowledge.analysis.pendingHint') }}</p>
      <ul v-else class="video-ov__list">
        <li v-for="(p, i) in analysis.pending" :key="i">
          <button v-if="p.shot && shots[p.shot - 1]" type="button" class="video-ov__link"
            @click="emit('seek', shots[p.shot - 1].start_ms, p.shot)">{{ formatClock(shots[p.shot - 1].start_ms) }}</button>
          {{ pendingText(p) }}
        </li>
      </ul>
    </section>

    <p class="video-ov__foot">
      {{ t('videoKnowledge.analysis.runInfo', { version: analysis.processor_version, model: analysis.model || '—', calls: analysis.budget.model_calls, seconds: budgetSeconds }) }}
      <span v-if="analysis.budget.exhausted" class="video-ov__warn">{{ t('videoKnowledge.analysis.budgetExhausted') }}</span>
    </p>
  </div>
</template>

<style scoped>
.video-ov { display: flex; flex-direction: column; gap: 12px; min-width: 0; }
.video-ov__block { padding: 12px 14px; border: 1px solid var(--td-component-stroke); border-radius: var(--app-radius-md); background: var(--td-bg-color-container); }
.video-ov__block--warn { border-color: var(--td-warning-color-3); }
.video-ov__head { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 8px; }
.video-ov__head h4 { margin: 0; font-size: var(--app-text-base); font-weight: 600; }
.video-ov__count { margin-left: 4px; color: var(--td-text-color-placeholder); font-weight: 400; }
.video-ov__text { margin: 0 0 8px; white-space: pre-wrap; overflow-wrap: anywhere; }
.video-ov__facts { display: grid; grid-template-columns: max-content 1fr; gap: 4px 12px; margin: 0 0 8px; font-size: var(--app-text-sm); }
.video-ov__facts dt { color: var(--td-text-color-placeholder); }
.video-ov__facts dd { margin: 0; overflow-wrap: anywhere; }
.video-ov__metrics { display: grid; grid-template-columns: repeat(auto-fit, minmax(96px, 1fr)); gap: 8px; margin: 0 0 12px; }
.video-ov__metrics div { padding: 8px 10px; background: var(--td-bg-color-secondarycontainer); border-radius: var(--app-radius-sm); }
.video-ov__metrics dt { font-size: var(--app-text-xs); color: var(--td-text-color-placeholder); }
.video-ov__metrics dd { margin: 2px 0 0; font-size: var(--app-text-xl); font-weight: 600; }
.video-ov__list { margin: 0; padding-left: 18px; font-size: var(--app-text-sm); overflow-wrap: anywhere; }
.video-ov__cites { margin: 8px 0 0; font-size: var(--app-text-sm); color: var(--td-text-color-secondary); }
.video-ov__link { border: 0; background: none; color: var(--td-brand-color); cursor: pointer; padding: 0 2px; font-size: inherit; }
.video-ov__link:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
.video-ov__muted { margin: 0; color: var(--td-text-color-placeholder); font-size: var(--app-text-sm); }
.video-ov__foot { margin: 0; font-size: var(--app-text-xs); color: var(--td-text-color-placeholder); }
.video-ov__warn { margin-left: 8px; color: var(--td-warning-color); }
</style>
