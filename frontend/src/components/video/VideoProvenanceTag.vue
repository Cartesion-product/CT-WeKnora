<script setup lang="ts">
// "测得 / 看图 / 汇总" label. The words always show; colour only reinforces them.
import { useI18n } from 'vue-i18n'
import type { VideoProvenance } from '@/types/videoAnalysis'

defineProps<{ provenance: VideoProvenance }>()
const { t } = useI18n()
</script>

<template>
  <span class="video-prov" :class="`video-prov--${provenance}`" :title="t(`videoKnowledge.analysis.provenanceHint.${provenance}`)">
    {{ t(`videoKnowledge.analysis.provenance.${provenance}`) }}
  </span>
</template>

<style scoped>
.video-prov {
  display: inline-block; padding: 0 6px; border-radius: var(--app-radius-sm);
  font-size: var(--app-text-xs); line-height: 18px; white-space: nowrap;
  background: var(--td-bg-color-secondarycontainer); color: var(--td-text-color-secondary);
}
.video-prov--measured { background: var(--td-brand-color-1); color: var(--td-brand-color); }
.video-prov--seen { background: var(--td-success-color-1); color: var(--td-success-color); }
.video-prov--summary { background: var(--td-warning-color-1); color: var(--td-warning-color); }
</style>
