<template>
  <div class="default-settings">
    <div class="section-header">
      <h2>{{ t('defaultSettings.title') }}</h2>
      <p class="section-description">{{ t('defaultSettings.description') }}</p>
    </div>

    <div class="intro">
      <t-icon name="info-circle" class="intro-icon" />
      <div>
        <p class="intro-title">{{ t('defaultSettings.introTitle') }}</p>
        <p class="intro-desc">{{ t('defaultSettings.introDescription') }}</p>
        <p v-if="!canEdit" class="intro-desc readonly">{{ t('defaultSettings.readOnly') }}</p>
      </div>
    </div>

    <h3 class="group-title">{{ t('defaultSettings.modelGroup') }}</h3>
    <t-alert v-if="settingsLoadFailed" theme="error" :message="t('defaultSettings.loadFailed')">
      <template #operation>
        <t-button variant="text" @click="loadSettings">{{ t('common.retry') }}</t-button>
      </template>
    </t-alert>
    <div class="settings-group">
      <div v-for="slot in modelSlots" :key="slot.field" class="setting-row">
        <div class="setting-info">
          <label>{{ t(`defaultSettings.slots.${slot.key}.label`) }}</label>
          <p class="desc">{{ t(`defaultSettings.slots.${slot.key}.description`) }}</p>
          <p v-if="settingsLoaded" class="desc hint" :class="{ warn: effective[slot.field].stale || (slot.field !== DEEP_FIELD && effective[slot.field].source === 'none') }">
            {{ effectiveHint(slot, effective[slot.field]) }}
          </p>
          <div v-if="slot.field === DEEP_FIELD" class="deep-check">
            <t-button size="small" variant="outline" :loading="deepChecking"
              :disabled="!canEdit || !settingsLoaded || !settings.deep_vision_model_id || saving"
              @click="runDeepCheck">
              {{ t('defaultSettings.deepCheck.button') }}
            </t-button>
            <span v-if="!settings.deep_vision_model_id" class="desc hint">{{ t('defaultSettings.deepCheck.needsModel') }}</span>
            <ul v-if="deepCheckResult" class="deep-check-list" role="status">
              <li v-for="c in deepCheckResult.checks" :key="c.key" :class="`is-${c.status}`">
                <strong>{{ t(`defaultSettings.deepCheck.checks.${c.key}`) }}</strong>
                <span>{{ t(`defaultSettings.deepCheck.status.${c.status}`) }}</span>
                <span v-if="c.detail" class="deep-check-detail">{{ deepDetail(c.detail) }}</span>
              </li>
              <li class="deep-check-note">{{ t('defaultSettings.deepCheck.scope') }}</li>
            </ul>
            <p v-if="deepCheckError" class="desc hint warn" role="alert">{{ deepCheckError }}</p>
          </div>
        </div>
        <div class="setting-control model-control">
          <ModelSelector
            :model-type="slot.type"
            :selected-model-id="settings[slot.field]"
            :disabled="!canEdit || saving || !settingsLoaded"
            :all-models="models"
            :clearable="true"
            :placeholder="slotPlaceholder(slot)"
            @update:selected-model-id="(id: string) => onModelChange(slot.field, id)"
            @add-model="openModels(slot.type)"
          />
        </div>
      </div>
    </div>

    <template v-if="webSearchSupported">
      <h3 class="group-title">{{ t('defaultSettings.webSearchGroup') }}</h3>
      <div class="settings-group">
        <div class="setting-row">
          <div class="setting-info">
            <label>{{ t('defaultSettings.webSearch.label') }}</label>
            <p class="desc">{{ t('defaultSettings.webSearch.description') }}</p>
            <p v-if="!webSearchDefaultId" class="desc hint warn">{{ t('defaultSettings.webSearch.unset') }}</p>
          </div>
          <div class="setting-control model-control">
            <t-select
              :value="webSearchDefaultId"
              :options="webSearchOptions"
              :disabled="!canEdit || saving || webSearchLoading"
              :loading="webSearchLoading"
              :placeholder="t('defaultSettings.webSearch.placeholder')"
              clearable
              style="width: 100%"
              @change="onWebSearchChange"
            />
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { useI18n } from 'vue-i18n'
import ModelSelector from '@/components/ModelSelector.vue'
import type { ModelConfig } from '@/api/model'
import {
  checkDeepVisionModel,
  getTenantDefaultSettings,
  updateTenantDefaultSettings,
  type DeepVisionCheckResult,
  type DefaultSettings,
} from '@/api/default-settings'
import { patchWebSearchProvider } from '@/api/web-search-provider'
import { useAuthStore } from '@/stores/auth'
import { useUIStore } from '@/stores/ui'
import { useChatResourcesStore } from '@/stores/chatResources'
import { useDeploymentCapabilitiesStore } from '@/stores/deploymentCapabilities'
import {
  effectiveDeepVisionDefault,
  effectiveModelDefault,
  effectiveUtilityDefault,
  type DefaultModelType,
  type EffectiveDefault,
} from './defaultSettingsState'

type ModelField = keyof DefaultSettings

interface ModelSlot {
  field: ModelField
  key: string
  type: DefaultModelType
}

const modelSlots: ModelSlot[] = [
  { field: 'chat_model_id', key: 'chat', type: 'KnowledgeQA' },
  { field: 'utility_model_id', key: 'utility', type: 'KnowledgeQA' },
  { field: 'embedding_model_id', key: 'embedding', type: 'Embedding' },
  { field: 'rerank_model_id', key: 'rerank', type: 'Rerank' },
  { field: 'vlm_model_id', key: 'vlm', type: 'VLLM' },
  { field: 'asr_model_id', key: 'asr', type: 'ASR' },
  { field: 'deep_vision_model_id', key: 'deepVision', type: 'VLLM' },
]

// Shares the VLLM type with the vision slot but has a different fallback: an
// empty value means each knowledge base's own vision model, not a workspace or
// system default, so the generic "effective default" text would mislead.
const DEEP_FIELD: ModelField = 'deep_vision_model_id'

const { t } = useI18n()
const authStore = useAuthStore()
const uiStore = useUIStore()
const chatResources = useChatResourcesStore()
const deploymentCapabilities = useDeploymentCapabilitiesStore()

const canEdit = computed(() => authStore.hasRole('admin'))
const saving = ref(false)
const settingsLoaded = ref(false)
const settingsLoadFailed = ref(false)

const settings = reactive<DefaultSettings>({
  chat_model_id: '',
  utility_model_id: '',
  embedding_model_id: '',
  rerank_model_id: '',
  vlm_model_id: '',
  asr_model_id: '',
  deep_vision_model_id: '',
})

const models = computed<ModelConfig[]>(() => chatResources.allModels.filter((m) => m.status === 'active'))

const effective = computed(() => {
  const out = {} as Record<ModelField, EffectiveDefault<ModelConfig>>
  for (const slot of modelSlots) {
    out[slot.field] = slot.field === 'utility_model_id'
      ? effectiveUtilityDefault(models.value, settings.utility_model_id, settings.chat_model_id)
      : slot.field === DEEP_FIELD
        ? effectiveDeepVisionDefault(models.value, settings[DEEP_FIELD])
        : effectiveModelDefault(models.value, slot.type, settings[slot.field])
  }
  return out
})

const modelName = (model: ModelConfig | null) => model?.display_name?.trim() || model?.name || ''

const effectiveHint = (slot: ModelSlot, state: EffectiveDefault<ModelConfig>) => {
  const name = modelName(state.model)
  if (slot.field === DEEP_FIELD) {
    return state.stale
      ? t('defaultSettings.hints.deepStale')
      : state.source === 'workspace'
        ? t('defaultSettings.hints.workspace')
        : t('defaultSettings.hints.deepFollowsKnowledgeBase')
  }
  if (state.stale) {
    return state.model
      ? t('defaultSettings.hints.staleFallback', { name })
      : t('defaultSettings.hints.staleNone')
  }
  switch (state.source) {
    case 'workspace':
      return t('defaultSettings.hints.workspace')
    case 'system':
      return t('defaultSettings.hints.system', { name })
    case 'auto':
      return t('defaultSettings.hints.auto', { name })
    case 'chat':
      return t('defaultSettings.hints.followChat', { name })
    default:
      return t(`defaultSettings.slots.${slot.key}.none`)
  }
}

const slotPlaceholder = (slot: ModelSlot) =>
  slot.field === 'utility_model_id'
    ? t('defaultSettings.followChatPlaceholder')
    : slot.field === DEEP_FIELD
      ? t('defaultSettings.deepCheck.placeholder')
      : t('defaultSettings.unsetPlaceholder')

// One check, one model: a result for a model that is no longer selected must not
// stay on screen, or it would read as the verdict for the new choice.
const deepChecking = ref(false)
const deepCheckResult = ref<DeepVisionCheckResult | null>(null)
const deepCheckError = ref('')
watch(() => settings[DEEP_FIELD], () => {
  deepCheckResult.value = null
  deepCheckError.value = ''
})

const DEEP_DETAIL_CODES = ['no_endpoint', 'unreachable', 'bad_endpoint', 'empty_answer', 'no_switch', 'still_thinking'] as const
const deepDetail = (detail: string) =>
  (DEEP_DETAIL_CODES as readonly string[]).includes(detail) ? t(`defaultSettings.deepCheck.detail.${detail}`) : detail

const runDeepCheck = async () => {
  const id = settings[DEEP_FIELD]
  if (!canEdit.value || !id || deepChecking.value) return
  deepChecking.value = true
  deepCheckResult.value = null
  deepCheckError.value = ''
  try {
    const response = await checkDeepVisionModel(id)
    // The selection may have changed while the request ran.
    if (settings[DEEP_FIELD] !== id) return
    deepCheckResult.value = response.data
  } catch (error: any) {
    if (settings[DEEP_FIELD] === id) {
      deepCheckError.value = t('defaultSettings.deepCheck.failed', { message: error?.message || '' })
    }
  } finally {
    deepChecking.value = false
  }
}

const loadSettings = async () => {
  settingsLoaded.value = false
  settingsLoadFailed.value = false
  try {
    const response = await getTenantDefaultSettings()
    if (!response.data) throw new Error('Default settings response is missing data')
    for (const slot of modelSlots) {
      settings[slot.field] = response.data[slot.field] || ''
    }
    settingsLoaded.value = true
  } catch (error) {
    settingsLoadFailed.value = true
    console.error('Failed to load default settings:', error)
  }
}

const onModelChange = async (field: ModelField, id: string) => {
  if (!canEdit.value || !settingsLoaded.value || saving.value || settings[field] === (id || '')) return
  const previous = settings[field]
  settings[field] = id || ''
  saving.value = true
  try {
    await updateTenantDefaultSettings({ ...settings })
    // Refresh every picker. A failed refresh must not undo an already saved choice.
    await chatResources.ensureModels(true).catch((error) => {
      console.error('Failed to refresh models after saving defaults:', error)
    })
    MessagePlugin.success(t('defaultSettings.toasts.saveSuccess'))
  } catch (error: any) {
    settings[field] = previous
    MessagePlugin.error(t('defaultSettings.toasts.saveFailed', { message: error?.message || '' }))
  } finally {
    saving.value = false
  }
}

const webSearchSupported = computed(() => deploymentCapabilities.isSupported('settings.websearch'))
const webSearchProviders = computed(() => chatResources.webSearchProviders)
const webSearchLoading = ref(false)

const webSearchDefaultId = computed(() => webSearchProviders.value.find((p) => p.is_default)?.id || '')
const webSearchOptions = computed(() =>
  webSearchProviders.value
    .filter((p) => p.id)
    .map((p) => ({ label: p.name, value: p.id as string })),
)

const loadWebSearchProviders = async () => {
  webSearchLoading.value = true
  try {
    await chatResources.ensureWebSearchProviders(true)
  } catch (error) {
    console.error('Failed to load web search providers:', error)
  } finally {
    webSearchLoading.value = false
  }
}

// Providers keep their own is_default flag; setting one clears the others
// on the server, so clearing is the only case that targets the old default.
const onWebSearchChange = async (value: unknown) => {
  const id = typeof value === 'string' ? value : ''
  const current = webSearchDefaultId.value
  if (!canEdit.value || saving.value || webSearchLoading.value || id === current) return
  saving.value = true
  try {
    if (id) {
      await patchWebSearchProvider(id, { is_default: true })
    } else if (current) {
      await patchWebSearchProvider(current, { is_default: false })
    }
    for (const provider of webSearchProviders.value) {
      provider.is_default = provider.id === id
    }
    await loadWebSearchProviders()
    MessagePlugin.success(t('defaultSettings.toasts.saveSuccess'))
  } catch (error: any) {
    MessagePlugin.error(t('defaultSettings.toasts.saveFailed', { message: error?.message || '' }))
  } finally {
    saving.value = false
  }
}

const openModels = (type: DefaultModelType) => {
  const subsection = type === 'KnowledgeQA' ? 'chat' : type === 'VLLM' ? 'vllm' : type.toLowerCase()
  uiStore.openSettings('models', subsection)
  window.dispatchEvent(
    new CustomEvent('settings-nav', { detail: { section: 'models', subsection } }),
  )
}

onMounted(() => {
  void chatResources.ensureModels(true).catch(() => {})
  void loadSettings()
  if (webSearchSupported.value) void loadWebSearchProviders()
})
</script>

<style lang="less" scoped>
@import (reference) '@/components/css/settings-section.less';

.default-settings {
  width: 100%;
}

.section-header {
  .settings-section-header();
}

.intro {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 14px 16px;
  margin-bottom: 8px;
  border-radius: var(--app-radius-md);
  background: var(--td-bg-color-secondarycontainer);
}

.intro-icon {
  color: var(--td-brand-color);
  margin-top: 2px;
  flex-shrink: 0;
}

.intro-title {
  margin: 0 0 4px 0;
  font-size: var(--app-text-base);
  font-weight: 500;
  color: var(--td-text-color-primary);
}

.intro-desc {
  margin: 0;
  font-size: var(--app-text-md);
  line-height: 1.6;
  color: var(--td-text-color-secondary);

  &.readonly {
    margin-top: 6px;
    color: var(--td-warning-color);
  }
}

.group-title {
  margin: 24px 0 0;
  font-size: var(--app-text-base);
  font-weight: 600;
  color: var(--td-text-color-primary);
}

.settings-group {
  display: flex;
  flex-direction: column;
}

.deep-check {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  margin-top: 8px;
}

.deep-check-list {
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: var(--app-text-sm);

  li {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    padding: 2px 0;
    color: var(--td-text-color-secondary);
  }
  .is-ok span:nth-of-type(1) { color: var(--td-success-color); }
  .is-warn span:nth-of-type(1) { color: var(--td-warning-color); }
  .is-fail span:nth-of-type(1) { color: var(--td-error-color); }
}

.deep-check-detail {
  color: var(--td-text-color-placeholder);
  overflow-wrap: anywhere;
}

.deep-check-note {
  color: var(--td-text-color-placeholder);
}

.setting-row {
  .setting-row();
}

.setting-info {
  .setting-info();

  .hint {
    margin-top: 4px !important;
    color: var(--td-text-color-placeholder);

    &.warn {
      color: var(--td-warning-color);
    }
  }
}

.setting-control {
  .setting-control();
}

.model-control {
  min-width: 280px;
}
</style>
