<script setup lang="ts">
// Remake tab: what is needed to redo this video, built only from what the
// analysis holds. The checklist is local (nothing is saved), the production
// methods come from the shots, and each shot's prompt is composed on the server
// from what the model saw. It adds no advice the analysis does not contain.
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { VideoAnalysis, VideoAnalysisShot } from '@/types/videoAnalysis'
import { allPromptsText, formatClock, labelOf, productionLabels } from '@/utils/videoAnalysis'
import VideoProductionLegend from './VideoProductionLegend.vue'

const props = defineProps<{ analysis: VideoAnalysis; shots: VideoAnalysisShot[] }>()
const emit = defineEmits<{ (e: 'seek', ms: number): void }>()
const { t, te } = useI18n()

const mode = ref<'faithful' | 'inspired'>('faithful')
const done = ref<Set<number>>(new Set())
const copied = ref('')
let copiedTimer: ReturnType<typeof setTimeout> | undefined

const methods = computed(() => productionLabels(props.shots))
const withPrompt = computed(() => props.shots.filter((s) => s.prompt))
const doneCount = computed(() => props.shots.filter((s) => done.value.has(s.index)).length)

function toggle(index: number) {
  const next = new Set(done.value)
  if (next.has(index)) next.delete(index)
  else next.add(index)
  done.value = next
}

async function copy(key: string, text: string) {
  try {
    await navigator.clipboard.writeText(text)
    copied.value = key
  } catch {
    copied.value = `failed:${key}`
  }
  if (copiedTimer) clearTimeout(copiedTimer)
  copiedTimer = setTimeout(() => { copied.value = '' }, 2000)
}
</script>

<template>
  <div class="video-remake">
    <div class="video-remake__modes" role="radiogroup" :aria-label="t('videoKnowledge.remake.modeLabel')">
      <button v-for="m in (['faithful', 'inspired'] as const)" :key="m" type="button" role="radio"
        class="video-remake__mode" :class="{ 'is-active': mode === m }" :aria-checked="mode === m" @click="mode = m">
        {{ t(`videoKnowledge.remake.mode.${m}`) }}
      </button>
    </div>
    <p class="video-remake__hint">{{ t(`videoKnowledge.remake.modeHint.${mode}`) }}</p>

    <section v-if="mode === 'faithful'" :aria-label="t('videoKnowledge.remake.steps')">
      <div class="video-remake__head">
        <h4>{{ t('videoKnowledge.remake.steps') }}</h4>
        <span class="video-remake__progress">{{ t('videoKnowledge.remake.progress', { done: doneCount, total: shots.length }) }}</span>
      </div>
      <p class="video-remake__note">{{ t('videoKnowledge.analysis.checklistHint') }}</p>
      <ul class="video-remake__steps">
        <li v-for="s in shots" :key="s.index">
          <label>
            <input type="checkbox" :checked="done.has(s.index)" @change="toggle(s.index)" />
            <span class="video-remake__step-main">
              <button type="button" class="video-remake__time" @click.prevent="emit('seek', s.start_ms)">
                {{ formatClock(s.start_ms) }}–{{ formatClock(s.end_ms) }}
              </button>
              <span v-if="s.production" class="video-remake__tag">{{ labelOf('production', s.production, t, te) }}</span>
              <span class="video-remake__step-text">{{ s.description || s.prompt || t('videoKnowledge.remake.noDescription') }}</span>
            </span>
          </label>
        </li>
      </ul>
    </section>

    <section v-else :aria-label="t('videoKnowledge.remake.keep')">
      <h4>{{ t('videoKnowledge.remake.keep') }}</h4>
      <dl class="video-remake__facts">
        <dt>{{ t('videoKnowledge.analysis.pacing') }}</dt>
        <dd>{{ t(`videoKnowledge.analysis.pacingClasses.${analysis.pacing.class}`) }}
          · {{ t('videoKnowledge.analysis.avgShot') }} {{ analysis.pacing.avg_shot_s.toFixed(1) }}s
          · {{ t('videoKnowledge.analysis.cutsPerMinute') }} {{ analysis.pacing.cuts_per_minute.toFixed(1) }}</dd>
        <template v-if="analysis.overview?.hook"><dt>{{ t('videoKnowledge.analysis.hook') }}</dt><dd>{{ analysis.overview.hook }}</dd></template>
        <template v-if="analysis.overview?.style"><dt>{{ t('videoKnowledge.analysis.style') }}</dt><dd>{{ analysis.overview.style }}</dd></template>
      </dl>
      <p class="video-remake__note">{{ t('videoKnowledge.remake.noAdvice') }}</p>
    </section>

    <section v-if="methods.length" :aria-label="t('videoKnowledge.remake.assets')">
      <h4>{{ t('videoKnowledge.remake.assets') }}</h4>
      <VideoProductionLegend :methods="methods" />
      <ul class="video-remake__chips">
        <li v-for="m in methods" :key="m">{{ labelOf('production', m, t, te) }}
          <span class="video-remake__count">{{ shots.filter((s) => s.production === m).length }}</span>
        </li>
      </ul>
    </section>

    <section :aria-label="t('videoKnowledge.remake.prompts')">
      <div class="video-remake__head">
        <h4>{{ t('videoKnowledge.remake.prompts') }}</h4>
        <t-button v-if="withPrompt.length" size="small" variant="outline" @click="copy('all', allPromptsText(shots))">
          {{ copied === 'all' ? t('videoKnowledge.remake.copied') : copied === 'failed:all' ? t('videoKnowledge.remake.copyFailed') : t('videoKnowledge.remake.copyAll') }}
        </t-button>
      </div>
      <p v-if="!withPrompt.length" class="video-remake__note">{{ t('videoKnowledge.remake.noPrompts') }}</p>
      <details v-for="s in withPrompt" :key="s.index" class="video-remake__prompt">
        <summary>{{ t('videoKnowledge.analysis.shotN', { index: s.index }) }} · {{ formatClock(s.start_ms) }}</summary>
        <p>{{ s.prompt }}</p>
        <t-button size="small" variant="text" @click="copy(String(s.index), s.prompt || '')">
          {{ copied === String(s.index) ? t('videoKnowledge.remake.copied') : copied === `failed:${s.index}` ? t('videoKnowledge.remake.copyFailed') : t('videoKnowledge.remake.copy') }}
        </t-button>
      </details>
    </section>
  </div>
</template>

<style scoped>
.video-remake { display: flex; flex-direction: column; gap: 16px; min-width: 0; }
.video-remake h4 { margin: 0; font-size: var(--app-text-md); }
.video-remake__modes { display: inline-flex; gap: 4px; padding: 2px; border-radius: var(--app-radius-md); background: var(--td-bg-color-secondarycontainer); align-self: flex-start; }
.video-remake__mode { border: 0; background: none; padding: 4px 12px; border-radius: var(--app-radius-sm); cursor: pointer; color: var(--td-text-color-secondary); font-size: var(--app-text-sm); }
.video-remake__mode.is-active { background: var(--td-bg-color-container); color: var(--td-brand-color); font-weight: 600; }
.video-remake__mode:focus-visible, .video-remake__time:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
.video-remake__hint, .video-remake__note { margin: 0; font-size: var(--app-text-sm); color: var(--td-text-color-secondary); }
.video-remake__head { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.video-remake__progress { font-size: var(--app-text-sm); color: var(--td-text-color-secondary); }
.video-remake__steps { list-style: none; margin: 8px 0 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
.video-remake__steps label { display: flex; gap: 8px; align-items: flex-start; cursor: pointer; }
.video-remake__step-main { display: flex; flex-wrap: wrap; gap: 4px 8px; align-items: baseline; min-width: 0; }
.video-remake__time { border: 0; background: none; padding: 0; color: var(--td-brand-color); cursor: pointer; font-variant-numeric: tabular-nums; font-size: var(--app-text-sm); }
.video-remake__tag, .video-remake__chips li { padding: 0 6px; border-radius: var(--app-radius-sm); font-size: var(--app-text-xs); background: var(--td-bg-color-secondarycontainer); color: var(--td-text-color-secondary); }
.video-remake__step-text { font-size: var(--app-text-sm); overflow-wrap: anywhere; }
.video-remake__facts { display: grid; grid-template-columns: max-content 1fr; gap: 4px 12px; margin: 8px 0 0; font-size: var(--app-text-sm); }
.video-remake__facts dt { color: var(--td-text-color-placeholder); }
.video-remake__facts dd { margin: 0; overflow-wrap: anywhere; }
.video-remake__chips { list-style: none; margin: 8px 0 0; padding: 0; display: flex; flex-wrap: wrap; gap: 6px; }
.video-remake__count { margin-left: 4px; color: var(--td-text-color-placeholder); }
.video-remake__prompt { border: 1px solid var(--td-component-stroke); border-radius: var(--app-radius-md); padding: 6px 10px; margin-top: 6px; }
.video-remake__prompt summary { cursor: pointer; font-size: var(--app-text-sm); }
.video-remake__prompt p { margin: 6px 0; font-size: var(--app-text-sm); overflow-wrap: anywhere; }
</style>
