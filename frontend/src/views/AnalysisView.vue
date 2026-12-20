<template>
  <div class="analysis-view">
    <div class="crumb-bar bg-surface px-2">
      <IconButton
        icon="lottie:arrow-left"
        :label="backLabel"
        :icon-size="ICON_SIZE.control"
        @click="goUp"
      />
      <nav aria-label="Breadcrumb" class="crumbs ml-1">
        <router-link :to="{ name: 'projects' }" class="crumb-link">{{ project?.name ?? 'Projects' }}</router-link>
        <v-icon icon="lottie:chevron-right" :size="ICON_SIZE.crumb" class="mx-1" aria-hidden="true" />
        <a v-if="focusedFile || focusedFolder" href="#" class="crumb-link" @click.prevent="openFolder(null)">Analysis #{{ id }}</a>
        <span v-else class="font-weight-medium" aria-current="page">Analysis #{{ id }}</span>
        <template v-for="crumb in folderCrumbs" :key="crumb.path">
          <v-icon icon="lottie:chevron-right" :size="ICON_SIZE.crumb" class="mx-1" aria-hidden="true" />
          <span v-if="crumb.current" class="font-weight-medium" aria-current="page">{{ crumb.name }}</span>
          <a v-else href="#" class="crumb-link" @click.prevent="openFolder(crumb.path)">{{ crumb.name }}</a>
        </template>
        <template v-if="focusedFile">
          <v-icon icon="lottie:chevron-right" :size="ICON_SIZE.crumb" class="mx-1" aria-hidden="true" />
          <span class="font-weight-medium" aria-current="page">{{ focusedFileName }}</span>
        </template>
      </nav>
    </div>
    <v-toolbar density="compact" color="surface" class="px-2 toolbar" flat>
      <!-- Status and progress sit in the app bar, where there is room; the toolbar keeps the view controls. -->
      <Teleport defer :to="`#${APP_BAR_STATUS_ID}`">
        <div v-if="analysis" class="run-status">
          <AnalysisStatusChip :analysis="analysis" />
          <div v-if="!isFinished(analysis.status)" class="progress" role="status">
            <v-progress-linear
              :model-value="progress"
              color="info"
              bg-color="info"
              :bg-opacity="0.2"
              height="6"
              rounded
              aria-hidden="true"
            />
            <div class="progress-caption text-medium-emphasis">{{ progressText }}</div>
          </div>
          <IconButton
            v-if="!isFinished(analysis.status)"
            icon="lottie:stop"
            label="Stop analysis"
            :disabled="stopping"
            :icon-size="ICON_SIZE.control"
            @click="stop"
          />
        </div>
      </Teleport>
      <v-spacer />
      <template v-if="view !== 'conflicts'">
        <span id="overlay-label" class="text-body-2 text-medium-emphasis text-no-wrap mr-2">Show</span>
        <v-radio-group
          v-model="conflictOverlay"
          inline
          density="compact"
          hide-details
          color="error"
          :disabled="!conflicts.length"
          class="overlay-radios flex-grow-0 mr-4"
          aria-labelledby="overlay-label"
        >
          <v-radio
            v-for="option in OVERLAY_OPTIONS"
            :key="option.value"
            :value="option.value"
            :disabled="!overlayCounts[option.value]"
          >
            <template #label><span class="text-body-2 text-no-wrap">{{ option.label }}</span></template>
          </v-radio>
        </v-radio-group>
      </template>
      <v-btn-toggle v-model="view" mandatory density="compact" variant="outlined" divided class="mr-3" aria-label="Graph view">
        <v-btn value="structure" prepend-icon="lottie:sitemap">Structure</v-btn>
        <v-btn value="flow" prepend-icon="lottie:arrows-branches">Flow</v-btn>
        <v-btn value="directives" prepend-icon="lottie:network">Directives</v-btn>
        <v-btn value="conflicts" prepend-icon="lottie:warning">
          Conflicts
          <span v-if="conflicts.length" class="chip-count">{{ conflicts.length }}</span>
        </v-btn>
      </v-btn-toggle>
      <v-text-field
        v-model="query"
        density="compact"
        variant="outlined"
        :placeholder="view === 'conflicts' ? 'Search conflicts' : 'Search'"
        :aria-label="view === 'conflicts' ? 'Search conflicts' : 'Search nodes'"
        prepend-inner-icon="lottie:magnifier"
        hide-details
        clearable
        class="search mr-1"
      />
      <template v-if="view !== 'conflicts'">
        <IconButton icon="lottie:magnifier-minus" label="Zoom out" :icon-size="ICON_SIZE.control" @click="zoomBy(1 / ZOOM_STEP)" />
        <IconButton icon="lottie:magnifier-plus" label="Zoom in" :icon-size="ICON_SIZE.control" @click="zoomBy(ZOOM_STEP)" />
        <IconButton icon="lottie:arrows-expand" label="Reset zoom" :icon-size="ICON_SIZE.control" @click="resetZoom" />
      </template>
      <IconButton
        v-if="view !== 'conflicts' && layoutKind !== 'overview'"
        icon="lottie:shuffle"
        label="Re-run layout"
        :icon-size="ICON_SIZE.control"
        @click="relayout"
      />
    </v-toolbar>

    <div v-if="view === 'directives'" class="filters px-3">
      <v-chip-group v-model="visibleModalities" multiple aria-label="Show modalities">
        <v-chip
          v-for="modality in MODALITIES"
          :key="modality"
          :value="modality"
          size="small"
          variant="outlined"
          :disabled="!counts[modality]"
          :class="{ 'chip-off': !visibleModalities.includes(modality) }"
        >
          <template #prepend>
            <GraphSymbol
              v-if="visibleModalities.includes(modality)"
              :shape="MODALITY_STYLE[modality].shape"
              :color="MODALITY_STYLE[modality].color"
              class="mr-2"
            />
            <v-icon v-else icon="lottie:eye-close" size="14" class="mr-2" />
          </template>
          {{ MODALITY_STYLE[modality].label }}
          <span class="chip-count">{{ counts[modality] }}</span>
        </v-chip>
      </v-chip-group>
      <template v-if="focusedFile">
        <v-divider vertical class="mx-3 my-2" />
        <v-switch
          v-model="showAllTerms"
          density="compact"
          size="small"
          hide-details
          inset
          color="primary"
          class="terms-switch flex-grow-0"
        >
          <template #label><span class="text-body-2">Include terms used once</span></template>
        </v-switch>
      </template>
      <v-spacer />
      <span class="text-caption text-medium-emphasis">{{ statsText }}</span>
    </div>

    <!-- Navigation lives in the breadcrumb bar; this line only explains the current view. -->
    <div v-if="view === 'directives'" class="scope px-3">
      <span class="text-caption text-medium-emphasis">{{ focusedFile ? focusText : OVERVIEW_HINT }}</span>
    </div>

    <div v-if="view === 'flow'" class="scope px-3">
      <span id="flow-start-label" class="text-body-2 text-medium-emphasis text-no-wrap mr-2">Start from</span>
      <v-autocomplete
        v-model="flowStart"
        :items="flowStartOptions"
        item-title="label"
        item-value="id"
        aria-labelledby="flow-start-label"
        density="compact"
        variant="outlined"
        hide-details
        auto-select-first
        class="start-picker flex-grow-0 mr-3"
      />
      <v-switch
        v-model="flowAllPaths"
        density="compact"
        hide-details
        inset
        color="primary"
        class="terms-switch flex-grow-0 mr-4"
      >
        <template #label><span class="text-body-2 text-no-wrap">Every path</span></template>
      </v-switch>
      <span class="text-caption text-medium-emphasis">{{ flowText }}</span>
    </div>

    <v-alert v-if="error" type="error" variant="tonal" density="compact" class="ma-2">{{ error }}</v-alert>
    <v-alert v-if="analysis?.error" type="error" variant="tonal" density="compact" class="ma-2">
      {{ analysis.error }}
    </v-alert>

    <div v-if="view === 'conflicts'" class="workspace">
      <ConflictList :analysis="analysis" :conflicts="conflicts" :query="query ?? ''" class="flex-grow-1" @open="openDirective" />
    </div>
    <div v-else class="workspace">
      <div class="canvas-wrapper">
        <v-progress-linear v-if="loading" indeterminate class="loading" />
        <RadialOverview
          v-if="layoutKind === 'overview'"
          ref="radial"
          :elements="elements"
          :options="graphOptions"
          :query="query ?? ''"
          :description="canvasLabel"
          :folder="focusedFolder ?? ''"
          :conflict-links="overlayDirectiveLinks"
          @open-file="focusFile"
          @open-folder="openFolder"
          @select="select"
        />
        <StructureGraph
          v-else-if="layoutKind === 'structure'"
          ref="structure"
          :elements="displayed"
          :query="query ?? ''"
          :selected-id="selectedId"
          :description="canvasLabel"
          :conflict-links="overlayFileLinks"
          @select="select"
        />
        <GraphCanvas
          v-else
          ref="canvas"
          :elements="displayed"
          :layout="canvasLayout"
          :query="query ?? ''"
          :selected-id="selectedId"
          :description="canvasLabel"
          @select="select"
        />
        <GraphLegend
          v-if="(layoutKind === 'focus' || layoutKind === 'flow') && displayed.nodes.length"
          :view="layoutKind === 'flow' ? 'flow' : 'directives'"
          compact
          :conflicts="showConflicts"
          class="canvas-legend"
        />
        <div v-if="emptyState" class="canvas-empty">
          <v-empty-state :icon="emptyState.icon" :title="emptyState.title" :text="emptyState.text" />
        </div>
      </div>
      <aside class="side-panel" aria-label="Analysis details">
        <ConflictPairDetails
          v-if="selectedConflictLink"
          :key="selectedConflictLink.id"
          :conflicts="selectedLinkConflicts"
          @open="openDirective"
          @close="selectedId = null"
        />
        <NodeDetails
          v-else-if="selectedNode"
          :key="selectedNode.id"
          :node="selectedNode"
          :links="selectedLinks"
          :conflicts="selectedConflicts"
          @select="select"
          @close="selectedId = null"
        />
        <template v-else>
          <v-tabs v-model="panelTab" density="compact" grow>
            <v-tab value="outline">{{ OUTLINE_TAB_LABELS[view] }}</v-tab>
            <v-tab value="overview">Overview</v-tab>
          </v-tabs>
          <v-divider />
          <GraphOutline
            v-if="panelTab === 'outline'"
            :elements="elements"
            :view="view"
            :hidden-modalities="hiddenModalities"
            :query="query ?? ''"
            :selected-id="selectedId"
            :active-document-id="focusedFile?.id ?? null"
            :directives="directives"
            :conflicts="conflicts"
            @select="select"
          />
          <AnalysisOverview v-else :analysis="analysis" :directives="directives" :conflicts="conflicts" :view="view" />
        </template>
      </aside>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter, type LocationQueryRaw } from 'vue-router'
import { cancelAnalysis, getAnalysis, getConflicts, getDirectives, getGraph } from '@/api/analyses'
import { getProject } from '@/api/projects'
import { usePolling } from '@/composables/usePolling'
import ConflictList from '@/components/conflicts/ConflictList.vue'
import ConflictPairDetails from '@/components/conflicts/ConflictPairDetails.vue'
import AnalysisOverview from '@/components/graph/AnalysisOverview.vue'
import GraphCanvas from '@/components/graph/GraphCanvas.vue'
import GraphLegend from '@/components/graph/GraphLegend.vue'
import GraphOutline from '@/components/graph/GraphOutline.vue'
import RadialOverview from '@/components/graph/RadialOverview.vue'
import StructureGraph from '@/components/graph/StructureGraph.vue'
import NodeDetails from '@/components/graph/NodeDetails.vue'
import AnalysisStatusChip from '@/components/projects/AnalysisStatusChip.vue'
import GraphSymbol from '@/components/ui/GraphSymbol.vue'
import IconButton from '@/components/ui/IconButton.vue'
import { MODALITY_STYLE } from '@/lib/graphStyle'
import { ICON_SIZE } from '@/config/iconSizes'
import { APP_BAR_STATUS_ID } from '@/config/layout'
import type { CanvasLayout, LayoutKind } from '@/lib/cytoscape'
import { buildFileFocus, connectionStats, modalityCounts, nodeLinks } from '@/utils/graph'
import { directiveConflictLinks, fileConflictLinks, withConflicts } from '@/utils/conflicts'
import { buildFlowView, defaultFlowStart, flowStartOptions as startOptions, flowStats } from '@/utils/flow'
import { baseFolder, documentFolders, folderContains, folderDisplayName, folderSegmentName } from '@/utils/radial'
import {
  MODALITIES,
  isFinished,
  type Analysis,
  type Conflict,
  type ConflictVerdict,
  type Directive,
  type GraphElements,
  type GraphView,
  type Modality,
  type PageView,
  type Project,
} from '@/types/api'

const props = defineProps<{ id: number }>()

const DEFAULT_VIEW: GraphView = 'directives'
const PAGE_VIEWS: PageView[] = ['structure', 'flow', 'directives', 'conflicts']
const OUTLINE_TAB_LABELS: Record<PageView, string> = {
  structure: 'Sections',
  flow: 'References',
  directives: 'Directives',
  conflicts: 'Conflicts',
}
const FLOW_HINT = 'Point at a line to read its sentence.'
const ZOOM_STEP = 1.4
type ConflictOverlay = 'none' | ConflictVerdict | 'all'
const OVERLAY_OPTIONS: { value: ConflictOverlay; label: string }[] = [
  { value: 'none', label: 'None' },
  { value: 'conflict', label: 'Conflicts' },
  { value: 'possible', label: 'Possible' },
  { value: 'all', label: 'All' },
]
const CANVAS_LABELS: Record<LayoutKind, string> = {
  overview: 'Radial overview of files and their shared terms',
  focus: 'Directive graph',
  structure: 'Structure graph',
  flow: 'Flow graph of which file refers to which',
}
const OVERVIEW_HINT =
  'Arcs are files, dots are their directives (larger dots share more terms), and ribbons join files whose ' +
  'directives use the same term. Hover a file to trace it, click to open it. Click a folder band to show only ' +
  'that folder. Scroll to zoom, drag to pan.'
// Separators stay small so the breadcrumb reads as text, not as buttons.

const route = useRoute()
const router = useRouter()
const canvas = ref<InstanceType<typeof GraphCanvas>>()
const radial = ref<InstanceType<typeof RadialOverview>>()
const structure = ref<InstanceType<typeof StructureGraph>>()
const analysis = ref<Analysis | null>(null)
const project = ref<Project | null>(null)
const elements = ref<GraphElements>({ nodes: [], edges: [] })
const directives = ref<Directive[]>([])
const conflicts = ref<Conflict[]>([])
const visibleModalities = ref<Modality[]>([...MODALITIES])
const showAllTerms = ref(false)
const query = ref<string | null>('')
const panelTab = ref<'outline' | 'overview'>('outline')
const loading = ref(false)
const stopping = ref(false)
const error = ref('')
const polling = usePolling(poll)

// View and selection live in the URL so a link or a refresh restores the same place.
const view = computed<PageView>({
  get: () => PAGE_VIEWS.find((candidate) => candidate === route.query.view) ?? DEFAULT_VIEW,
  set: (value) => updateQuery({ view: value, node: undefined, file: undefined, dir: undefined }),
})
const selectedId = computed<string | null>({
  get: () => (typeof route.query.node === 'string' ? route.query.node : null),
  set: (value) => updateQuery({ node: value ?? undefined }),
})

// The conflict overlay on the graph views is a URL flag, like the view itself.
// 'on' is the old boolean value, kept so existing links still open with every conflict shown.
const conflictOverlay = computed<ConflictOverlay>({
  get: () => {
    const value = route.query.conflicts
    if (value === 'on') return 'all'
    return OVERLAY_OPTIONS.find((option) => option.value === value)?.value ?? 'none'
  },
  set: (value) => updateQuery({ conflicts: value === 'none' ? undefined : value }),
})
const overlayCounts = computed<Record<ConflictOverlay, number>>(() => {
  const definite = conflicts.value.filter((c) => c.verdict === 'conflict').length
  const total = conflicts.value.length
  return { none: total, conflict: definite, possible: total - definite, all: total }
})
const overlayConflicts = computed(() => {
  const mode = conflictOverlay.value
  if (mode === 'none') return []
  return mode === 'all' ? conflicts.value : conflicts.value.filter((c) => c.verdict === mode)
})
const showConflicts = computed(() => overlayConflicts.value.length > 0)
const overlayDirectiveLinks = computed(() => directiveConflictLinks(overlayConflicts.value))
const overlayFileLinks = computed(() => fileConflictLinks(overlayConflicts.value))

const focusedFileId = computed<string | null>(() => (typeof route.query.file === 'string' ? route.query.file : null))
// A folder that no longer exists in the graph (stale link, re-run analysis) falls back to all files.
const focusedFolder = computed<string | null>(() => {
  const dir = route.query.dir
  if (view.value !== 'directives' || typeof dir !== 'string') return null
  return documentFolders(elements.value).has(dir) ? dir : null
})
const folderCrumbs = computed(() => {
  const parts = focusedFolder.value?.split('/') ?? []
  return parts.map((name, i) => ({
    name: folderSegmentName(name),
    path: parts.slice(0, i + 1).join('/'),
    current: i === parts.length - 1 && !focusedFile.value,
  }))
})

const hiddenModalities = computed(() => MODALITIES.filter((modality) => !visibleModalities.value.includes(modality)))
const counts = computed(() => modalityCounts(directives.value))
const stats = computed(() => connectionStats(elements.value, hiddenModalities.value))
const focusedFile = computed(() =>
  view.value === 'directives' && focusedFileId.value
    ? (elements.value.nodes.find((node) => node.data.id === focusedFileId.value)?.data ?? null)
    : null,
)
const focusedFileName = computed(() => {
  const label = String(focusedFile.value?.label ?? '')
  const base = baseFolder(focusedFolder.value ?? '')
  const prefix = base ? `${base}/` : ''
  return prefix && label.startsWith(prefix) ? label.slice(prefix.length) : label
})
const backLabel = computed(() => {
  if (focusedFile.value) return focusedFolder.value ? `Back to ${folderDisplayName(focusedFolder.value)}` : 'Back to all files'
  if (focusedFolder.value) return 'Up one folder'
  return 'Back to projects'
})
const graphOptions = computed(() => ({ hiddenModalities: hiddenModalities.value, showAllTerms: showAllTerms.value }))
const focus = computed(() =>
  focusedFile.value ? buildFileFocus(elements.value, focusedFile.value.id, graphOptions.value) : null,
)
const displayed = computed<GraphElements>(() => {
  if (view.value === 'structure') return elements.value
  if (view.value === 'flow') return flowView.value.elements
  const focused = focus.value?.elements ?? { nodes: [], edges: [] }
  if (!showConflicts.value || !focusedFile.value) return focused
  return withConflicts(focused, elements.value, overlayConflicts.value, focusedFile.value.id, hiddenModalities.value)
})
const layoutKind = computed<LayoutKind>(() => {
  if (view.value === 'structure') return 'structure'
  if (view.value === 'flow') return 'flow'
  return focusedFile.value ? 'focus' : 'overview'
})
// Only reached for the flow view and a focused file; the overview and structure views have their own components.
const canvasLayout = computed<CanvasLayout>(() => (layoutKind.value === 'flow' ? 'flow' : 'focus'))
const flowSummary = computed(() => flowStats(elements.value))
const flowStartOptions = computed(() => startOptions(elements.value))
// The start file is in the URL like the view, so a link reopens the same flow.
const flowStart = computed<string | null>({
  get: () => {
    const chosen = route.query.start
    const valid = typeof chosen === 'string' && flowStartOptions.value.some((file) => file.id === chosen)
    return valid ? chosen : defaultFlowStart(elements.value)
  },
  set: (value) => updateQuery({ start: value ?? undefined, node: undefined }),
})
// Off: each file once, under the first file that reaches it. On: every reference one step forward.
const flowAllPaths = computed<boolean>({
  get: () => route.query.paths === 'all',
  set: (value) => updateQuery({ paths: value ? 'all' : undefined }),
})
const flowView = computed(() =>
  buildFlowView(elements.value, overlayFileLinks.value, flowStart.value, flowAllPaths.value),
)
const flowText = computed(() => {
  const { depth, ends, notDrawn, unreached, external } = flowView.value.summary
  const plural = (count: number, one: string, many: string) => `${count} ${count === 1 ? one : many}`
  const parts = [plural(depth, 'step', 'steps'), plural(ends, 'end', 'ends')]
  if (external) parts.push(`${plural(external, 'file', 'files')} not in this project`)
  if (notDrawn) parts.push(`${plural(notDrawn, 'reference', 'references')} not drawn`)
  if (unreached) parts.push(`${plural(unreached, 'file', 'files')} not reached from the start`)
  return `${parts.join(' · ')}. ${FLOW_HINT}`
})
const statsText = computed(
  () =>
    `${stats.value.connectedDirectives} of ${stats.value.totalDirectives} directives share a term · ` +
    `${stats.value.sharedTerms} shared terms, ${stats.value.crossFileTerms} across files`,
)
const focusText = computed(() => {
  if (!focus.value) return ''
  const { shown, unconnected } = focus.value
  const hidden = unconnected
    ? ` · ${unconnected} ${unconnected === 1 ? 'shares nothing and is' : 'share nothing and are'} only in the list`
    : ''
  return `${shown} ${shown === 1 ? 'directive shares' : 'directives share'} terms${hidden}`
})
const selectedNode = computed(() => elements.value.nodes.find((node) => node.data.id === selectedId.value)?.data ?? null)
// A conflict line between two files on the structure graph can be selected like a node.
const selectedConflictLink = computed(() => {
  const links = { structure: overlayFileLinks.value, flow: flowView.value.conflictLinks }[view.value as 'structure' | 'flow']
  return links?.find((link) => link.id === selectedId.value) ?? null
})
const selectedLinkConflicts = computed(() => {
  const ids = new Set(selectedConflictLink.value?.conflictIds ?? [])
  return overlayConflicts.value.filter((conflict) => ids.has(conflict.id))
})
const selectedLinks = computed(() => (selectedNode.value ? nodeLinks(elements.value, selectedNode.value) : null))
const selectedConflicts = computed(() => {
  const directiveId = Number(selectedNode.value?.directive_id)
  if (selectedNode.value?.type !== 'directive' || !directiveId) return []
  return conflicts.value.filter((c) => c.first_directive_id === directiveId || c.second_directive_id === directiveId)
})
// Extraction comes first; conflict checks start only once every section is done.
const detecting = computed(() => !!analysis.value?.conflict_checks_total)
const progress = computed(() => {
  const [done, total] = detecting.value
    ? [analysis.value?.conflict_checks_done ?? 0, analysis.value?.conflict_checks_total ?? 0]
    : [analysis.value?.sections_done ?? 0, analysis.value?.sections_total ?? 0]
  return total ? (100 * done) / total : 0
})
const progressText = computed(() =>
  detecting.value
    ? `${analysis.value?.conflict_checks_done}/${analysis.value?.conflict_checks_total} conflict checks`
    : `${analysis.value?.sections_done}/${analysis.value?.sections_total} sections extracted`,
)
const canvasLabel = computed(
  () =>
    `${CANVAS_LABELS[layoutKind.value]}. Use the list in the side panel to browse directives with a keyboard.`,
)

const emptyState = computed(() => {
  if (!loading.value && view.value === 'flow' && elements.value.nodes.length && !flowSummary.value.references) {
    return {
      icon: 'lottie:link',
      title: 'No references between files',
      text:
        'No file links to another, names its file, or names a skill as `name` or "name skill". ' +
        'Each file is shown on its own.',
    }
  }
  if (loading.value || view.value !== 'directives' || !analysis.value) return null
  if (focus.value && !displayed.value.nodes.length) {
    return {
      icon: 'lottie:link',
      title: 'No shared terms in this file',
      text: 'None of its directives use an action or condition that another directive uses. Browse them in the list.',
    }
  }
  if (elements.value.nodes.some((node) => node.data.type === 'directive')) return null
  if (!isFinished(analysis.value.status)) {
    return { icon: 'lottie:clock', title: 'Extracting directives', text: 'Directives appear here as sections finish.' }
  }
  if (analysis.value.status === 'completed') {
    return { icon: 'lottie:file-magnifier', title: 'No directives found', text: 'The extractor found no behavioral rules in these files.' }
  }
  return null
})

onMounted(initialize)
watch(() => props.id, initialize)
watch(view, loadGraph)

function updateQuery(patch: LocationQueryRaw) {
  router.replace({ query: { ...route.query, ...patch } })
}

// The canvas that the zoom and layout buttons act on.
const activeCanvas = computed(() => (layoutKind.value === 'structure' ? structure.value : canvas.value))

function zoomBy(factor: number) {
  if (layoutKind.value === 'overview') radial.value?.zoomBy(factor)
  else activeCanvas.value?.zoomBy(factor)
}

function resetZoom() {
  if (layoutKind.value === 'overview') radial.value?.resetZoom()
  else activeCanvas.value?.fit()
}

function relayout() {
  activeCanvas.value?.relayout()
}

// Opening a file is a history entry, so the browser's Back button returns to the overview.
// A file outside the current folder drops the folder, so the breadcrumb always contains the file.
function openFile(fileId: string, nodeId?: string) {
  const label = String(elements.value.nodes.find((node) => node.data.id === fileId)?.data.label ?? '')
  const keepFolder = !!focusedFolder.value && folderContains(focusedFolder.value, label)
  router.push({ query: { ...route.query, file: fileId, node: nodeId, dir: keepFolder ? focusedFolder.value : undefined } })
}

// Going up returns to the entry we came from when it is the target, so Back and Forward stay in step.
function returnTo(patch: LocationQueryRaw) {
  const target = router.resolve({ query: { ...route.query, ...patch } }).fullPath
  if (window.history.state?.back === target) router.back()
  else updateQuery(patch)
}

function focusFile(fileId: string | null) {
  if (fileId) openFile(fileId)
  else returnTo({ file: undefined, node: undefined })
}

// Drilling into a folder is a history entry; going up to an ancestor (or null for all files) is not.
function openFolder(path: string | null) {
  const patch = { dir: path ?? undefined, file: undefined, node: undefined }
  const deeper = !!path && !focusedFile.value && path.startsWith(focusedFolder.value ? `${focusedFolder.value}/` : '')
  if (deeper) router.push({ query: { ...route.query, ...patch } })
  else returnTo(patch)
}

// Steps up one breadcrumb level: file → its folder → parent folder → all files → projects.
function goUp() {
  if (focusedFile.value) focusFile(null)
  else if (focusedFolder.value) openFolder(focusedFolder.value.split('/').slice(0, -1).join('/') || null)
  else router.push({ name: 'projects' })
}

// Opens a directive from the conflict list in its file on the directive graph, in one history entry.
function openDirective(directive: Directive) {
  router.push({ query: { view: 'directives', file: `doc:${directive.document_id}`, node: `dir:${directive.id}` } })
}

// Selecting a directive from the list or a link opens its file so it is on the canvas.
function select(id: string | null) {
  const node = id ? elements.value.nodes.find((candidate) => candidate.data.id === id)?.data : null
  if (view.value !== 'directives' || !node) {
    selectedId.value = id
    return
  }
  if (node.type === 'document') {
    focusFile(node.id)
    return
  }
  const shown = displayed.value.nodes.some((candidate) => candidate.data.id === id)
  if (node.type === 'directive' && !shown) {
    openFile(`doc:${node.document_id}`, node.id)
    return
  }
  selectedId.value = id
}


async function initialize() {
  await refreshAnalysis()
  await Promise.all([loadGraph(), loadDirectives(), loadConflicts(), loadProject()])
  if (analysis.value && !isFinished(analysis.value.status)) polling.start()
}

async function run(task: () => Promise<void>) {
  try {
    await task()
  } catch (failure) {
    error.value = (failure as Error).message
  }
}

const refreshAnalysis = () =>
  run(async () => {
    analysis.value = await getAnalysis(props.id)
    error.value = ''
  })

const loadDirectives = () =>
  run(async () => {
    directives.value = await getDirectives(props.id)
  })

const loadConflicts = () =>
  run(async () => {
    conflicts.value = await getConflicts(props.id)
  })

const loadProject = () =>
  run(async () => {
    if (analysis.value) project.value = await getProject(analysis.value.project_id)
  })

async function loadGraph() {
  const graphView = view.value
  if (graphView === 'conflicts') return
  loading.value = true
  await run(async () => {
    elements.value = await getGraph(props.id, graphView)
  })
  loading.value = false
}

async function stop() {
  stopping.value = true
  await run(async () => {
    await cancelAnalysis(props.id)
    await poll()
  })
  stopping.value = false
}

// Reload only what progressed, to avoid re-running the layout needlessly.
async function poll() {
  const previousSections = analysis.value?.sections_done
  const previousChecks = analysis.value?.conflict_checks_done
  await refreshAnalysis()
  if (!analysis.value) return
  const finished = isFinished(analysis.value.status)
  const tasks: Promise<void>[] = []
  // The flow graph depends only on the files, which are saved before extraction starts.
  const graphSettled = view.value === 'flow' && elements.value.nodes.length > 0
  if (finished || analysis.value.sections_done !== previousSections) {
    tasks.push(loadDirectives())
    if (!graphSettled) tasks.push(loadGraph())
  }
  if (finished || analysis.value.conflict_checks_done !== previousChecks) tasks.push(loadConflicts())
  await Promise.all(tasks)
  if (finished) polling.stop()
}
</script>

<style scoped>
.analysis-view {
  display: flex;
  flex-direction: column;
  height: calc(100vh - 48px);
}
.crumb-bar,
.toolbar,
.filters {
  border-bottom: 1px solid rgba(255, 255, 255, 0.12);
}
/* Vuetify's default thumb (surface-bright) blends into the track on this dark theme. */
.terms-switch :deep(.v-switch__track) {
  opacity: 1;
}
.terms-switch :deep(.v-selection-control:not(.v-selection-control--dirty) .v-switch__track) {
  background-color: rgb(var(--v-theme-surface-bright));
  box-shadow: inset 0 0 0 1px rgba(var(--v-theme-on-surface), 0.35);
}
.terms-switch :deep(.v-switch__thumb) {
  background-color: rgb(var(--v-theme-on-surface));
}
/* Inline radio groups wrap by default; in the toolbar they must stay on one line. */
.overlay-radios :deep(.v-selection-control-group--inline) {
  flex-wrap: nowrap;
  gap: 8px;
}
.crumb-bar {
  display: flex;
  align-items: center;
  min-height: 40px;
}
.crumbs {
  display: flex;
  align-items: center;
  white-space: nowrap;
}
.crumb-link {
  color: inherit;
  opacity: 0.75;
  text-decoration: none;
}
.crumb-link:hover,
.crumb-link:focus-visible {
  opacity: 1;
  text-decoration: underline;
}
.run-status {
  display: flex;
  align-items: center;
  gap: 12px;
}
.progress {
  width: 180px;
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.progress-caption {
  font-size: 0.6875rem;
  line-height: 1.2;
  white-space: nowrap;
}
.search {
  max-width: 220px;
}
.start-picker {
  width: 280px;
}
/* Smaller than the toolbar buttons, so the field reads as an input rather than an action. */
.search :deep(.v-field__prepend-inner .v-icon) {
  font-size: 18px;
}
.scope {
  display: flex;
  align-items: center;
  min-height: 40px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.12);
}
.filters {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  min-height: 44px;
}
.chip-count {
  margin-inline-start: 6px;
  opacity: 0.7;
}
.chip-off {
  opacity: 0.55;
}
.workspace {
  display: flex;
  flex: 1;
  min-height: 0;
}
.canvas-wrapper {
  position: relative;
  flex: 1;
  min-width: 0;
}
.loading {
  position: absolute;
  top: 0;
  z-index: 1;
}
/* Pointer events pass through so the legend never blocks panning the graph beneath it. */
.canvas-legend {
  position: absolute;
  right: 12px;
  bottom: 12px;
  z-index: 1;
  padding: 10px 12px;
  border: 1px solid rgba(255, 255, 255, 0.12);
  border-radius: 8px;
  background: rgba(var(--v-theme-surface), 0.92);
  pointer-events: none;
}
.canvas-empty {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  pointer-events: none;
  z-index: 1;
  /* Blur and dim the graph underneath so its center text does not collide with the message. */
  background: rgba(var(--v-theme-background), 0.6);
  -webkit-backdrop-filter: blur(8px);
  backdrop-filter: blur(8px);
}
@media (prefers-reduced-transparency: reduce) {
  .canvas-empty {
    background: rgb(var(--v-theme-background));
  }
}
.side-panel {
  width: 400px;
  border-left: 1px solid rgba(255, 255, 255, 0.12);
  overflow-y: auto;
}
</style>
