<template>
  <div class="outline">
    <div v-if="!groups.length" class="pa-4 text-body-2 text-medium-emphasis">{{ emptyText }}</div>
    <v-list v-else density="compact" nav class="py-1" :aria-label="ariaLabel">
      <template v-for="group in groups" :key="group.document.id">
        <v-list-item
          :active="selectedId === group.document.id || activeDocumentId === group.document.id"
          class="document-item"
          :aria-expanded="isExpanded(group)"
          :aria-label="`${group.document.label}, ${group.total} ${itemNoun}. ${isExpanded(group) ? 'Collapse' : 'Expand'}`"
          @click="toggle(group)"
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
            :active="selectedId === item.id"
            :style="{ paddingInlineStart: `${indent(item)}px` }"
            @click="emit('select', item.id)"
          >
            <template #prepend>
              <GraphSymbol
                v-if="item.type === 'directive'"
                :shape="modalityStyle(item).shape"
                :color="modalityStyle(item).color"
                class="mr-3"
              />
            </template>
            <v-list-item-title>{{ displayLabel(item) }}</v-list-item-title>
            <v-list-item-subtitle>{{ subtitle(item) }}</v-list-item-subtitle>
          </v-list-item>
        </template>
      </template>
    </v-list>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import GraphSymbol from '@/components/ui/GraphSymbol.vue'
import IconButton from '@/components/ui/IconButton.vue'
import { ICON_SIZE } from '@/config/iconSizes'
import { MODALITY_STYLE } from '@/lib/graphStyle'
import { buildOutline, displayLabel, matchesQuery, type NodeData, type OutlineGroup } from '@/utils/graph'
import type { GraphElements, GraphView, Modality } from '@/types/api'

const props = defineProps<{
  elements: GraphElements
  view: GraphView
  hiddenModalities: Modality[]
  query: string
  selectedId: string | null
  activeDocumentId?: string | null
}>()

const emit = defineEmits<{ select: [id: string] }>()

const BASE_INDENT_PX = 40
const SECTION_LEVEL_INDENT_PX = 10

// Sections the user opened or closed by hand; anything not listed follows the default below.
const toggled = ref(new Map<string, boolean>())

const ariaLabel = computed(() => (props.view === 'directives' ? 'Directives by file' : 'Sections by file'))
const itemNoun = computed(() => (props.view === 'directives' ? 'directives' : 'sections'))
const openLabel = computed(() => (props.view === 'directives' ? 'Open file in graph' : 'Show file details'))
const emptyText = computed(() => (props.query ? 'Nothing matches the search.' : 'Nothing to show yet.'))

// Opening another file in the graph resets the hand-made choices, so that file shows expanded.
watch(
  () => props.activeDocumentId,
  () => toggled.value.clear(),
)

const groups = computed(() => {
  const hidden = new Set(props.hiddenModalities)
  const visible = (item: NodeData) =>
    !(item.type === 'directive' && hidden.has(item.modality as Modality)) && matchesQuery(item, props.query)
  return buildOutline(props.elements)
    .map((group) => {
      const items = group.items.filter(visible)
      return { ...group, total: items.length, items }
    })
    .filter((group) => group.total || (props.query && matchesQuery(group.document, props.query)))
})

// A search shows every match. Otherwise a hand-made choice wins, then the default: everything is
// expanded, except that while a file is open in the graph only that file is.
function isExpanded(group: OutlineGroup): boolean {
  if (props.query) return true
  const choice = toggled.value.get(group.document.id)
  if (choice !== undefined) return choice
  return !props.activeDocumentId || group.document.id === props.activeDocumentId
}

function toggle(group: OutlineGroup) {
  toggled.value.set(group.document.id, !isExpanded(group))
}

function modalityStyle(item: NodeData) {
  return MODALITY_STYLE[item.modality as Modality]
}

function indent(item: NodeData): number {
  return item.type === 'section' ? BASE_INDENT_PX + Math.max(Number(item.level) - 1, 0) * SECTION_LEVEL_INDENT_PX : BASE_INDENT_PX
}

function subtitle(item: NodeData): string {
  if (item.type === 'directive') return `L${item.line_start} · ${item.quote}`
  return `Lines ${item.line_start}–${item.line_end}`
}
</script>

<style scoped>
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
