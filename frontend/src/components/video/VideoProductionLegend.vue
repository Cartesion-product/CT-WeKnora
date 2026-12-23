<script setup lang="ts">
// Explains the production-method names shown on shots and in the legend. The
// raw engine value (stop_motion, ai_video, ...) means nothing to most readers,
// so every name that occurs in this video is listed with a one-line meaning.
// Only methods present in the video are listed, in the order they first appear.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { labelOf, productionHint } from '@/utils/videoAnalysis'

const props = defineProps<{ methods: string[] }>()
const { t, te } = useI18n()

const rows = computed(() => props.methods.map((value) => ({
  value,
  name: labelOf('production', value, t, te),
  hint: productionHint(value, t, te),
})))
</script>

<template>
  <details v-if="rows.length" class="video-legend">
    <summary>{{ t('videoKnowledge.analysis.legendToggle') }}</summary>
    <dl class="video-legend__list" :aria-label="t('videoKnowledge.analysis.legendTitle')">
      <template v-for="row in rows" :key="row.value">
        <dt>{{ row.name }}</dt>
        <dd>{{ row.hint || row.value }}</dd>
      </template>
    </dl>
    <p class="video-legend__note">{{ t('videoKnowledge.analysis.productionNote') }}</p>
  </details>
</template>

<style scoped>
.video-legend { font-size: var(--app-text-sm); margin: 0 0 10px; }
.video-legend summary { cursor: pointer; color: var(--td-brand-color); width: fit-content; }
.video-legend summary:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
.video-legend__list { display: grid; grid-template-columns: max-content 1fr; gap: 4px 12px; margin: 8px 0 6px; }
.video-legend__list dt { font-weight: 500; }
.video-legend__list dd { margin: 0; color: var(--td-text-color-secondary); overflow-wrap: anywhere; }
.video-legend__note { margin: 0; color: var(--td-text-color-placeholder); font-size: var(--app-text-xs); }
</style>
