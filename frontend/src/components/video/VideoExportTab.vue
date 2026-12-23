<script setup lang="ts">
// Export tab: downloads of the published analysis and the version it came from.
import { ref } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { useI18n } from 'vue-i18n'
import { exportVideoAnalysis, type VideoExportFormat } from '@/api/knowledge-base/video'
import type { VideoAnalysis } from '@/types/videoAnalysis'
import { exportFileName } from '@/utils/videoAnalysis'

const props = defineProps<{ knowledgeId: string; videoName: string; analysis: VideoAnalysis }>()
const { t } = useI18n()

const formats: VideoExportFormat[] = ['zip', 'html', 'md', 'json']
const busy = ref<VideoExportFormat | ''>('')

async function download(format: VideoExportFormat) {
  if (busy.value) return
  busy.value = format
  try {
    const blob = await exportVideoAnalysis(props.knowledgeId, format)
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = exportFileName(props.videoName, format)
    document.body.appendChild(link)
    link.click()
    link.remove()
    // The browser has started the download by the next tick; release the blob after that.
    setTimeout(() => URL.revokeObjectURL(url), 10_000)
  } catch (cause: any) {
    MessagePlugin.error(t('videoKnowledge.export.failed', { message: cause?.message || '' }))
  } finally {
    busy.value = ''
  }
}
</script>

<template>
  <div class="video-export">
    <ul class="video-export__list">
      <li v-for="f in formats" :key="f" class="video-export__item">
        <div class="video-export__text">
          <strong>{{ t(`videoKnowledge.export.format.${f}.title`) }}</strong>
          <span>{{ t(`videoKnowledge.export.format.${f}.desc`) }}</span>
        </div>
        <t-button size="small" :variant="f === 'zip' ? 'base' : 'outline'" :theme="f === 'zip' ? 'primary' : 'default'"
          :loading="busy === f" :disabled="!!busy && busy !== f" @click="download(f)">
          {{ t('videoKnowledge.export.download') }}
        </t-button>
      </li>
    </ul>
    <p class="video-export__note">{{ t('videoKnowledge.export.noSubtitles') }}</p>
    <dl class="video-export__version">
      <dt>{{ t('videoKnowledge.export.schema') }}</dt><dd>{{ analysis.schema }}</dd>
      <dt>{{ t('videoKnowledge.export.processor') }}</dt><dd>{{ analysis.processor_version }}</dd>
      <dt>{{ t('videoKnowledge.export.model') }}</dt><dd>{{ analysis.model }}</dd>
      <dt>{{ t('videoKnowledge.export.engine') }}</dt><dd>{{ analysis.engine_commit.slice(0, 8) }}</dd>
    </dl>
  </div>
</template>

<style scoped>
.video-export { display: flex; flex-direction: column; gap: 12px; min-width: 0; }
.video-export__list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
.video-export__item { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 10px 12px; border: 1px solid var(--td-component-stroke); border-radius: var(--app-radius-md); }
.video-export__text { display: flex; flex-direction: column; gap: 2px; min-width: 0; font-size: var(--app-text-sm); }
.video-export__text span { color: var(--td-text-color-secondary); overflow-wrap: anywhere; }
.video-export__note { margin: 0; font-size: var(--app-text-sm); color: var(--td-text-color-secondary); }
.video-export__version { display: grid; grid-template-columns: max-content 1fr; gap: 4px 12px; margin: 0; font-size: var(--app-text-sm); }
.video-export__version dt { color: var(--td-text-color-placeholder); }
.video-export__version dd { margin: 0; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
</style>
