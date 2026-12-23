<script setup lang="ts">
// Asks how the videos in a batch reparse should be parsed. Only opened when the
// selection contains videos; a selection without videos is submitted directly.
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import VideoModeCards from '@/components/video/VideoModeCards.vue'
import { formatVideoDuration } from '@/api/knowledge-base/video'
import { useAuthStore } from '@/stores/auth'
import { useDeploymentCapabilitiesStore } from '@/stores/deploymentCapabilities'
import { useUIStore } from '@/stores/ui'
import type { VideoParseMode } from '@/types/knowledgeProcess'
import { estimateDeepMinutes, resolveModeCards } from '@/utils/videoParseMode'

const props = defineProps<{
  visible: boolean
  /** Videos in the batch. */
  videoCount: number
  /** Everything else in the batch; the choice does not affect these. */
  otherCount: number
  totalDurationMs: number
  /** The knowledge base's default parse mode. */
  kbDefault?: string
  loading?: boolean
}>()
const emit = defineEmits<{
  (e: 'update:visible', value: boolean): void
  (e: 'confirm', mode: VideoParseMode): void
}>()

const { t } = useI18n()
const capabilities = useDeploymentCapabilitiesStore()
const authStore = useAuthStore()
const uiStore = useUIStore()

// Only set once the user clicks a card, and cleared on every open, so a previous
// batch's pick never carries over.
const choice = ref<VideoParseMode | undefined>(undefined)
watch(() => props.visible, (open) => {
  if (!open) return
  choice.value = undefined
  void capabilities.ensureLoaded(true)
})

const state = computed(() => {
  const cap = capabilities.capabilities['video.deep_analysis']
  return resolveModeCards({
    context: 'batch_reparse',
    kbDefault: props.kbDefault,
    selected: choice.value,
    // Fail open until the probe answers; the server still refuses a deep batch
    // it cannot run, and the user sees that error.
    deepEnabled: cap ? cap.supported : true,
  })
})
const model = computed<VideoParseMode>({
  get: () => state.value.selected,
  set: (mode) => { choice.value = mode },
})

const deepCost = computed(() => {
  const est = estimateDeepMinutes(props.totalDurationMs)
  return t('videoKnowledge.mode.batchReparse.deepCost', {
    count: props.videoCount,
    duration: formatVideoDuration(props.totalDurationMs) || '0:00',
    min: est.min,
    max: est.max,
  })
})

function close() {
  if (props.loading) return
  emit('update:visible', false)
}
function submit() {
  if (props.loading || state.value.blocked) return
  emit('confirm', state.value.selected)
}
function openSettings() {
  uiStore.openSettings('system')
}
</script>

<template>
  <t-dialog :visible="visible" :footer="false" width="720px" dialog-class-name="batch-reparse-mode-dialog"
    :close-on-overlay-click="false" destroy-on-close @close="close">
    <template #header>
      <div class="batch-reparse-mode__heading">
        <span class="batch-reparse-mode__title">{{ t('videoKnowledge.mode.batchReparse.title') }}</span>
        <p class="batch-reparse-mode__subtitle">{{ t('videoKnowledge.mode.batchReparse.subtitle', { count: videoCount }) }}</p>
      </div>
    </template>

    <VideoModeCards v-model="model" :default-mode="state.defaultMode" :deep-reason="state.deepReason"
      :deep-cost="deepCost" :can-configure="authStore.isSystemAdmin" :disabled="loading"
      :label="t('videoKnowledge.mode.batchReparse.groupLabel')" @configure="openSettings" />

    <p v-if="otherCount > 0" class="batch-reparse-mode__note">
      {{ t('videoKnowledge.mode.batchReparse.otherNote', { count: otherCount }) }}
    </p>
    <p v-if="model === 'deep'" class="batch-reparse-mode__note">
      {{ t('videoKnowledge.mode.batchReparse.tooLongNote') }}
    </p>

    <div class="batch-reparse-mode__footer">
      <t-button variant="outline" size="small" :disabled="loading" @click="close">{{ t('common.cancel') }}</t-button>
      <t-button theme="primary" size="small" :loading="loading" :disabled="state.blocked" @click="submit">
        {{ t('videoKnowledge.mode.batchReparse.confirm', { count: videoCount + otherCount }) }}
      </t-button>
    </div>
  </t-dialog>
</template>

<style scoped lang="less">
.batch-reparse-mode__heading { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.batch-reparse-mode__title { font-size: var(--app-text-lg); font-weight: 600; color: var(--td-text-color-primary); }
.batch-reparse-mode__subtitle { margin: 0; font-size: var(--app-text-sm); color: var(--td-text-color-secondary); }
.batch-reparse-mode__note { margin: 12px 0 0; font-size: var(--app-text-sm); color: var(--td-text-color-secondary); }
.batch-reparse-mode__footer { display: flex; justify-content: flex-end; gap: 8px; margin-top: 20px; }
</style>
