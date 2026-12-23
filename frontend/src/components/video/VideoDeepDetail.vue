<script setup lang="ts">
// Deep-analysis body of the video detail: Overview and Shots tabs over the
// published run's analysis. The player lives in the parent so the playback token
// and seek logic stay in one place; this component only reads the player's time
// and asks the parent to seek.
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getVideoAnalysis, type VideoAnalysis, type VideoAnalysisShot } from '@/api/knowledge-base/video'
import VideoOverviewTab from './VideoOverviewTab.vue'
import VideoShotsTab from './VideoShotsTab.vue'
import VideoRemakeTab from './VideoRemakeTab.vue'
import VideoExportTab from './VideoExportTab.vue'

type TabKey = 'overview' | 'shots' | 'remake' | 'export'

const props = defineProps<{
  knowledgeId: string
  /** Id of the published run; a change means a new version was published, so reload. */
  runId?: string
  currentMs: number
  playbackToken: string
  /** Segment a chat reference or route points at; opens that shot expanded. */
  focusSegmentId?: string
  /** Compact single-column mode for the chat side panel and graph drawer. */
  narrow?: boolean
  /** Used to name downloads; a generic name is used when absent. */
  videoName?: string
}>()
const emit = defineEmits<{
  (e: 'seek', ms: number): void
  /** The published run has no deep analysis (or it could not be read); parent shows the standard list. */
  (e: 'unavailable', reason: 'none' | 'error'): void
}>()
const { t } = useI18n()

const tabs: TabKey[] = ['overview', 'shots', 'remake', 'export']
const active = ref<TabKey>('overview')
const visited = ref<Set<TabKey>>(new Set(['overview']))
watch(active, (tab) => { if (!visited.value.has(tab)) visited.value = new Set([...visited.value, tab]) })
const analysis = ref<VideoAnalysis | null>(null)
const shots = ref<VideoAnalysisShot[]>([])
const loading = ref(false)
const error = ref('')
const onlyPending = ref(false)
const tabRefs = ref<Record<string, HTMLElement | null>>({})
let generation = 0

const focusShot = computed(() => props.focusSegmentId
  ? shots.value.find(s => s.segment_id === props.focusSegmentId)?.index
  : undefined)

async function load() {
  const current = ++generation
  loading.value = true
  error.value = ''
  analysis.value = null
  shots.value = []
  try {
    // The deepest supported video is 120 shots, so at most two pages of 100.
    let page = await getVideoAnalysis(props.knowledgeId, { limit: 100 })
    if (current !== generation) return
    if (!page) { emit('unavailable', 'none'); return }
    const all = [...page.shots]
    while (page.next_offset !== null && page.next_offset !== undefined) {
      const next = await getVideoAnalysis(props.knowledgeId, { offset: page.next_offset, limit: 100 })
      if (current !== generation) return
      if (!next || next.run_id !== page.run_id) { await load(); return } // republished mid-load
      all.push(...next.shots)
      page = next
    }
    analysis.value = { ...page, shots: all }
    shots.value = all
    if (focusShot.value) active.value = 'shots'
  } catch (cause: any) {
    if (current !== generation) return
    error.value = cause?.message || t('videoKnowledge.analysis.loadFailed')
    emit('unavailable', 'error')
  } finally {
    if (current === generation) loading.value = false
  }
}

function seek(ms: number) { emit('seek', ms) }
function openShots(pendingOnly: boolean) { onlyPending.value = pendingOnly; active.value = 'shots' }

function onTabKey(event: KeyboardEvent, tab: TabKey) {
  const i = tabs.indexOf(tab)
  let next = -1
  if (event.key === 'ArrowRight') next = (i + 1) % tabs.length
  else if (event.key === 'ArrowLeft') next = (i + tabs.length - 1) % tabs.length
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = tabs.length - 1
  if (next < 0) return
  event.preventDefault()
  active.value = tabs[next]
  tabRefs.value[tabs[next]]?.focus()
}

watch(() => [props.knowledgeId, props.runId], load, { immediate: true })
watch(focusShot, (index) => { if (index) active.value = 'shots' })
</script>

<template>
  <div class="video-deep" :class="{ 'video-deep--narrow': narrow }">
    <div v-if="loading" class="video-deep__state"><t-loading size="small" /> {{ t('common.loading') }}</div>
    <div v-else-if="error" class="video-deep__state video-deep__state--error" role="alert">
      <span>{{ error }}</span>
      <t-button size="small" variant="text" @click="load">{{ t('videoKnowledge.retry') }}</t-button>
    </div>
    <template v-else-if="analysis">
      <div class="video-deep__head">
        <span class="video-deep__badge">{{ t('videoKnowledge.mode.deep.badge') }}</span>
        <div class="video-deep__tabs" role="tablist" :aria-label="t('videoKnowledge.analysis.tabs')">
          <button v-for="tab in tabs" :id="`video-deep-tab-${tab}`" :key="tab" :ref="el => (tabRefs[tab] = el as HTMLElement | null)"
            type="button" role="tab" class="video-deep__tab" :class="{ 'is-active': active === tab }"
            :aria-selected="active === tab" :aria-controls="`video-deep-panel-${tab}`" :tabindex="active === tab ? 0 : -1"
            @click="active = tab" @keydown="onTabKey($event, tab)">
            {{ t(`videoKnowledge.analysis.tab.${tab}`) }}
            <span v-if="tab === 'shots'" class="video-deep__count">{{ shots.length }}</span>
            <span v-else-if="tab === 'overview' && analysis.pending.length" class="video-deep__count video-deep__count--warn"
              :aria-label="t('videoKnowledge.analysis.pendingCount', { count: analysis.pending.length })">{{ analysis.pending.length }}</span>
          </button>
        </div>
      </div>
      <div v-show="active === 'overview'" id="video-deep-panel-overview" role="tabpanel" aria-labelledby="video-deep-tab-overview">
        <VideoOverviewTab :analysis="analysis" :shots="shots" :current-ms="currentMs"
          @seek="(ms) => seek(ms)" @open-shots="openShots" />
      </div>
      <div v-show="active === 'shots'" id="video-deep-panel-shots" role="tabpanel" aria-labelledby="video-deep-tab-shots">
        <VideoShotsTab :knowledge-id="knowledgeId" :analysis="analysis" :shots="shots" :current-ms="currentMs"
          :playback-token="playbackToken" :focus-shot="focusShot" :only-pending="onlyPending" @seek="(ms) => seek(ms)" />
      </div>
      <!-- Remake and export are only built when first opened, as the design asks. -->
      <div v-if="visited.has('remake')" v-show="active === 'remake'" id="video-deep-panel-remake" role="tabpanel" aria-labelledby="video-deep-tab-remake">
        <VideoRemakeTab :analysis="analysis" :shots="shots" @seek="(ms) => seek(ms)" />
      </div>
      <div v-if="visited.has('export')" v-show="active === 'export'" id="video-deep-panel-export" role="tabpanel" aria-labelledby="video-deep-tab-export">
        <VideoExportTab :knowledge-id="knowledgeId" :video-name="videoName || ''" :analysis="analysis" />
      </div>
    </template>
  </div>
</template>

<style scoped>
.video-deep { min-width: 0; }
.video-deep__state { display: flex; align-items: center; gap: 8px; padding: 16px; color: var(--td-text-color-secondary); }
.video-deep__state--error { color: var(--td-error-color); }
.video-deep__head { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; margin-bottom: 12px; }
.video-deep__badge { padding: 0 8px; border-radius: var(--app-radius-sm); font-size: var(--app-text-xs); line-height: 20px; background: var(--td-brand-color-1); color: var(--td-brand-color); }
.video-deep__tabs { display: flex; gap: 4px; border-bottom: 1px solid var(--td-component-stroke); flex: 1; min-width: 0; }
.video-deep__tab { border: 0; border-bottom: 2px solid transparent; background: none; padding: 6px 10px; cursor: pointer; color: var(--td-text-color-secondary); font-size: var(--app-text-md); }
.video-deep__tab.is-active { color: var(--td-brand-color); border-bottom-color: var(--td-brand-color); font-weight: 600; }
.video-deep__tab:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: -2px; }
.video-deep__count { margin-left: 4px; padding: 0 6px; border-radius: var(--app-radius-pill); font-size: var(--app-text-xs); background: var(--td-bg-color-secondarycontainer); color: var(--td-text-color-secondary); }
.video-deep__count--warn { background: var(--td-warning-color-1); color: var(--td-warning-color); }
</style>
