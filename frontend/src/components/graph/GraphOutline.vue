<template>
  <div class="outline">
    <div class="controls px-3" role="toolbar" :aria-label="`${ariaLabel} controls`">
      <v-text-field
        v-model="filter"
        density="compact"
        variant="outlined"
        :placeholder="`Filter ${itemNoun}`"
        :aria-label="`Filter ${itemNoun} by file`"
        prepend-inner-icon="lottie:magnifier"
        hide-details
        clearable
        class="filter"
      />
      <IconButton
        icon="lottie:arrows-outward"
        label="Expand all"
        :icon-size="ICON_SIZE.control"
        size="small"
        :disabled="searching || allExpanded"
        @click="setAll(true)"
      />
      <IconButton
        icon="lottie:arrows-inward"
        label="Collapse all"
        :icon-size="ICON_SIZE.control"
        size="small"
        :disabled="searching || allCollapsed"
        @click="setAll(false)"
      />
    </div>
    <div v-if="!groups.length" class="pa-4 text-body-2 text-medium-emphasis">{{ emptyText }}</div>
    <v-list v-else density="compact" nav class="py-1" :aria-label="ariaLabel">
      <template v-for="group in groups" :key="group.document.id">
        <v-list-item
          :active="selectedId === group.document.id || activeDocumentId === group.document.id"
          class="document-item"
          :aria-expanded="searching ? undefined : isExpanded(group)"
          :aria-label="`${group.document.label}, ${group.total} ${itemNoun}. ${rowAction(group)}`"
          @click="activate(group)"
        >
          <template #prepend>
            <v-icon
              icon="lottie:chevron-right"
              :size="ICON_SIZE.outline"
              class="expand-icon"
              :class="{ open: isExpanded(group) }"
              aria-hidden="true"
            />
            <v-icon icon="lottie:file-text" class="ml-1" aria-hidden="true" />
          </template>
          <v-list-item-title class="font-weight-bold">{{ group.document.label }}</v-list-item-title>
          <template #append>
            <span class="count text-caption text-medium-emphasis mr-1">{{ group.total }}</span>
            <!-- The wrapper stops the click from also toggling the section. -->
            <span class="d-flex align-center" @click.stop @keydown.enter.stop>
              <IconButton
                v-if="documentNumber(group.document.id)"
                icon="lottie:eye"
                label="Preview file"
                :icon-size="ICON_SIZE.outline"
                size="x-small"
                @click="preview(group.document)"
              />
              <IconButton
                icon="lottie:arrows-expand"
                :label="openLabel"
                :icon-size="ICON_SIZE.outline"
                size="x-small"
                @click="emit('select', group.document.id)"
              />
            </span>
          </template>
        </v-list-item>
        <template v-if="isExpanded(group)">
          <v-list-item
            v-for="item in group.items"
            :key="item.id"
            :active="selectedId === itemTarget(item)"
            :style="{ paddingInlineStart: `${indent(item)}px` }"
            @click="emit('select', itemTarget(item))"
          >
            <template #prepend>
              <GraphSymbol
                v-if="item.type === 'directive'"
                :shape="modalityStyle(item).shape"
                :color="modalityStyle(item).color"
                class="mr-3"
              />
              <GraphSymbol
                v-else-if="item.type === 'reference' && item.kind"
                :shape="DOCUMENT_KIND_SHAPES[item.kind as DocumentKind]"
                :color="DOCUMENT_KIND_COLORS[item.kind as DocumentKind]"
                class="mr-3"
              />
            </template>
            <v-list-item-title>{{ displayLabel(item) }}</v-list-item-title>
            <v-list-item-subtitle>{{ subtitle(item) }}</v-list-item-subtitle>
          </v-list-item>
        </template>
      </template>
    </v-list>
    <DocumentPreviewDialog
      v-model:open="previewOpen"
      :document-id="previewed ? documentNumber(previewed.id) : null"
      :path="previewed?.label ?? ''"
      :directives="directives"
      :conflicts="conflicts"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import DocumentPreviewDialog from '@/components/graph/DocumentPreviewDialog.vue'
import GraphSymbol from '@/components/ui/GraphSymbol.vue'
import IconButton from '@/components/ui/IconButton.vue'
import { ICON_SIZE } from '@/config/iconSizes'
import { DOCUMENT_KIND_COLORS, DOCUMENT_KIND_SHAPES, MODALITY_STYLE } from '@/lib/graphStyle'
import { buildReferenceOutline } from '@/utils/flow'
import {
  buildOutline,
  displayLabel,
  documentNumber,
  matchesQuery,
  type NodeData,
  type OutlineGroup,
} from '@/utils/graph'
import type { Conflict, Directive, DocumentKind, GraphElements, GraphView, Modality } from '@/types/api'

const props = defineProps<{
  elements: GraphElements
  view: GraphView
  hiddenModalities: Modality[]
  query: string
  selectedId: string | null
  activeDocumentId?: string | null
  /** Used for the preview dialog's file stats and conflict notes; without them it shows only the file. */
  directives?: Directive[]
  conflicts?: Conflict[]
}>()

const emit = defineEmits<{ select: [id: string] }>()

const BASE_INDENT_PX = 40
const SECTION_LEVEL_INDENT_PX = 10

// Sections the user opened or closed by hand; anything not listed follows the default below.
const toggled = ref(new Map<string, boolean>())

const previewOpen = ref(false)
const previewed = ref<NodeData | null>(null)

function preview(document: NodeData) {
  previewed.value = document
  previewOpen.value = true
}

const NOUNS: Record<GraphView, string> = { directives: 'directives', structure: 'sections', flow: 'references' }
const ariaLabel = computed(() => {
  const noun = NOUNS[props.view]
  return `${noun.charAt(0).toUpperCase()}${noun.slice(1)} by file`
})
const itemNoun = computed(() => NOUNS[props.view])
const openLabel = computed(() => (props.view === 'directives' ? 'Open file in graph' : 'Show file details'))
// Narrows only this list, on top of the toolbar search that also drives the graph. Clearing sets null.
const filter = ref<string | null>('')
const searching = computed(() => !!(props.query.trim() || filter.value?.trim()))
const emptyText = computed(() => (searching.value ? 'Nothing matches the search.' : 'Nothing to show yet.'))

// "Expand all" or "Collapse all" replaces the default below until another file opens in the graph.
const expandAll = ref<boolean | null>(null)

// Opening another file in the graph resets the hand-made choices, so that file shows expanded.
watch(
  () => props.activeDocumentId,
  () => {
    toggled.value.clear()
    expandAll.value = null
  },
)

function matches(node: NodeData): boolean {
  return matchesQuery(node, props.query) && matchesQuery(node, filter.value ?? '')
}

const groups = computed(() => {
  const hidden = new Set(props.hiddenModalities)
  const visible = (item: NodeData) => !(item.type === 'directive' && hidden.has(item.modality as Modality)) && matches(item)
  // The flow view lists every file, including those that refer to nothing.
  const listAll = props.view === 'flow'
  const outline = listAll ? buildReferenceOutline(props.elements) : buildOutline(props.elements)
  return outline
    .map((group) => {
      const items = group.items.filter(visible)
      return { ...group, total: items.length, items }
    })
    .filter((group) => group.total || ((listAll || searching.value) && matches(group.document)))
})

// A search shows every match. Otherwise a hand-made choice wins, then "Expand all" or "Collapse all",
// then the default: everything is expanded, except that while a file is open in the graph only that file is.
function isExpanded(group: OutlineGroup): boolean {
  if (searching.value) return true
  const choice = toggled.value.get(group.document.id)
  if (choice !== undefined) return choice
  if (expandAll.value !== null) return expandAll.value
  return !props.activeDocumentId || group.document.id === props.activeDocumentId
}

// While searching every match stays expanded, so the row opens the file instead of doing nothing.
function activate(group: OutlineGroup) {
  if (searching.value) emit('select', group.document.id)
  else toggled.value.set(group.document.id, !isExpanded(group))
}

function rowAction(group: OutlineGroup): string {
  if (searching.value) return openLabel.value
  return isExpanded(group) ? 'Collapse' : 'Expand'
}

function setAll(expanded: boolean) {
  toggled.value.clear()
  expandAll.value = expanded
}

const allExpanded = computed(() => groups.value.every(isExpanded))
const allCollapsed = computed(() => !groups.value.some(isExpanded))

function modalityStyle(item: NodeData) {
  return MODALITY_STYLE[item.modality as Modality]
}

function indent(item: NodeData): number {
  return item.type === 'section' ? BASE_INDENT_PX + Math.max(Number(item.level) - 1, 0) * SECTION_LEVEL_INDENT_PX : BASE_INDENT_PX
}

// A reference stands for the file it points to.
function itemTarget(item: NodeData): string {
  return item.type === 'reference' ? String(item.target) : item.id
}

function subtitle(item: NodeData): string {
  if (item.type === 'reference') return `L${item.line_start} · ${item.step ? `step ${item.step} · ` : ''}${item.quote}`
  if (item.type === 'directive') return `L${item.line_start} · ${item.quote}`
  return `Lines ${item.line_start}–${item.line_end}`
}
</script>

<style scoped>
/* Stays in view while the side panel scrolls through a long list. */
.controls {
  position: sticky;
  top: 0;
  z-index: 1;
  display: flex;
  align-items: center;
  gap: 2px;
  min-height: 48px;
  background: rgb(var(--v-theme-surface));
  border-bottom: 1px solid rgba(255, 255, 255, 0.12);
}
.filter {
  margin-right: 6px;
}
/* Matches the toolbar search, so the field reads as an input rather than an action. */
.filter :deep(.v-field__prepend-inner .v-icon) {
  font-size: 18px;
}
.document-item {
  margin-top: 6px;
}
/* Two icons sit before the title, so the default spacer after them is reduced. */
.document-item :deep(.v-list-item__spacer) {
  width: 10px;
}
.document-item :deep(.v-list-item__append) {
  gap: 2px;
}
/* Digits ride high in their line box, and the arrows artwork sits slightly low in its canvas.
   Measured on screen, the icon's drawing was 1px lower than the digit's, so the count moves down 1px. */
.count {
  line-height: 1;
  position: relative;
  top: 1px;
}
.expand-icon {
  transition: transform 150ms ease;
}
.expand-icon.open {
  transform: rotate(90deg);
}
@media (prefers-reduced-motion: reduce) {
  .expand-icon {
    transition: none;
  }
}
</style>
