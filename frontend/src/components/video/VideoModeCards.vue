<script setup lang="ts">
// Standard / deep parse-mode choice. Shared by the knowledge base settings, the
// upload confirmation, reparse and batch reparse so the wording and the
// "unavailable" states are defined once.
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { VideoParseMode } from '@/types/knowledgeProcess'
import type { DeepUnavailableReason } from '@/utils/videoParseMode'

const props = defineProps<{
  modelValue: VideoParseMode
  /** Which card carries the "本库默认" tag. */
  defaultMode: VideoParseMode
  /** Why deep cannot run right now; empty when it can. */
  deepReason?: DeepUnavailableReason
  /** Cost line under the deep card (video count, total length, estimate). */
  deepCost?: string
  /** Show a link to settings in the unavailable note (admins only). */
  canConfigure?: boolean
  disabled?: boolean
  /** Names the group for assistive tech when the surrounding heading is not enough. */
  label?: string
}>()
const emit = defineEmits<{
  (e: 'update:modelValue', value: VideoParseMode): void
  (e: 'configure'): void
}>()

const { t } = useI18n()
const cards: VideoParseMode[] = ['standard', 'deep']
const refs = ref<Record<string, HTMLElement | null>>({})

const deepUnavailable = computed(() => !!props.deepReason)
const reasonText = computed(() => props.deepReason ? t(`videoKnowledge.mode.reason.${props.deepReason}`) : '')

function pick(mode: VideoParseMode) {
  if (props.disabled) return
  emit('update:modelValue', mode)
}

// Deep stays focusable and selectable while unavailable: a deep-default library
// must show the reason and block submit, not hide the choice or quietly pick
// standard. Only the user's explicit pick of standard resolves it.
function onKey(event: KeyboardEvent, mode: VideoParseMode) {
  const index = cards.indexOf(mode)
  let next = -1
  if (event.key === 'ArrowRight' || event.key === 'ArrowDown') next = (index + 1) % cards.length
  else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') next = (index + cards.length - 1) % cards.length
  else if (event.key === ' ' || event.key === 'Enter') { event.preventDefault(); pick(mode); return }
  if (next < 0) return
  event.preventDefault()
  pick(cards[next])
  refs.value[cards[next]]?.focus()
}
</script>

<template>
  <div class="video-mode-cards">
    <div class="video-mode-cards__grid" role="radiogroup" :aria-label="label || t('videoKnowledge.mode.groupLabel')">
      <div v-for="mode in cards" :key="mode" :ref="el => (refs[mode] = el as HTMLElement | null)"
        class="video-mode-card" role="radio" :aria-checked="modelValue === mode"
        :aria-disabled="disabled || undefined" :aria-describedby="`video-mode-${mode}-desc`"
        :tabindex="modelValue === mode ? 0 : -1"
        :class="{ 'is-active': modelValue === mode, 'is-unavailable': mode === 'deep' && deepUnavailable }"
        @click="pick(mode)" @keydown="onKey($event, mode)">
        <div class="video-mode-card__head">
          <span class="video-mode-card__title">{{ t(`videoKnowledge.mode.${mode}.title`) }}</span>
          <span v-if="defaultMode === mode" class="video-mode-card__tag">{{ t('videoKnowledge.mode.libraryDefault') }}</span>
          <span v-if="mode === 'deep' && deepUnavailable" class="video-mode-card__tag video-mode-card__tag--warn">{{ t('videoKnowledge.mode.unavailable') }}</span>
          <span v-if="modelValue === mode" class="video-mode-card__tag video-mode-card__tag--selected">{{ t('videoKnowledge.mode.selected') }}</span>
        </div>
        <div :id="`video-mode-${mode}-desc`" class="video-mode-card__body">
          <p class="video-mode-card__summary">{{ t(`videoKnowledge.mode.${mode}.summary`) }}</p>
          <dl class="video-mode-card__facts">
            <dt>{{ t('videoKnowledge.mode.bestFor') }}</dt>
            <dd>{{ t(`videoKnowledge.mode.${mode}.bestFor`) }}</dd>
            <dt>{{ t('videoKnowledge.mode.youGet') }}</dt>
            <dd>{{ t(`videoKnowledge.mode.${mode}.youGet`) }}</dd>
            <dt>{{ t('videoKnowledge.mode.cost') }}</dt>
            <dd>{{ mode === 'deep' && deepCost ? deepCost : t(`videoKnowledge.mode.${mode}.cost`) }}</dd>
          </dl>
        </div>
      </div>
    </div>
    <p v-if="deepUnavailable" class="video-mode-cards__note" role="status">
      {{ reasonText }}
      <t-button v-if="canConfigure" size="small" variant="text" theme="primary" @click="emit('configure')">
        {{ t('videoKnowledge.mode.openSettings') }}
      </t-button>
    </p>
    <p v-if="deepUnavailable && modelValue === 'deep'" class="video-mode-cards__note video-mode-cards__note--block" role="alert">
      {{ t('videoKnowledge.mode.chooseStandard') }}
    </p>
  </div>
</template>

<style scoped lang="less">
.video-mode-cards { min-width: 0; container-type: inline-size; }
.video-mode-cards__grid { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
@container (max-width: 560px) { .video-mode-cards__grid { grid-template-columns: 1fr; } }

.video-mode-card {
  display: flex; flex-direction: column; gap: 8px; min-width: 0; padding: 14px 16px;
  border: 1px solid var(--td-component-stroke); border-radius: var(--app-radius-md);
  background: var(--td-bg-color-container); color: var(--td-text-color-primary); cursor: pointer;
  transition: border-color var(--app-motion-fast) ease, box-shadow var(--app-motion-fast) ease;

  &:hover:not(.is-active) { border-color: var(--td-brand-color-3); }
  &.is-active { border-color: var(--td-brand-color); box-shadow: 0 0 0 1px var(--td-brand-color); }
  &.is-unavailable:not(.is-active) { color: var(--td-text-color-placeholder); }
  &:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
}
.video-mode-card[aria-disabled='true'] { cursor: not-allowed; opacity: 0.6; }
.video-mode-card__head { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.video-mode-card__title { font-weight: 600; font-size: var(--app-text-md); }
.video-mode-card__tag {
  padding: 0 6px; border-radius: var(--app-radius-sm); font-size: var(--app-text-xs); line-height: 18px;
  background: var(--td-bg-color-secondarycontainer); color: var(--td-text-color-secondary);
}
.video-mode-card__tag--selected { background: var(--td-brand-color-1); color: var(--td-brand-color); }
.video-mode-card__tag--warn { background: var(--td-warning-color-1); color: var(--td-warning-color); }
.video-mode-card__summary { margin: 0; font-size: var(--app-text-sm); color: var(--td-text-color-secondary); overflow-wrap: anywhere; }
.video-mode-card__facts {
  display: grid; grid-template-columns: max-content 1fr; gap: 4px 10px; margin: 0; font-size: var(--app-text-sm);
  dt { color: var(--td-text-color-placeholder); white-space: nowrap; }
  dd { margin: 0; overflow-wrap: anywhere; }
}
.video-mode-cards__note {
  margin: 8px 0 0; font-size: var(--app-text-sm); color: var(--td-warning-color);
  &--block { color: var(--td-error-color); }
}
</style>
