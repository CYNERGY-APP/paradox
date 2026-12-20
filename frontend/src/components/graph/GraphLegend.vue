<template>
  <div class="legend text-body-2" :class="{ compact }">
    <template v-if="view === 'directives'">
      <div v-if="!compact" class="legend-group">
        <div v-for="(style, modality) in MODALITY_STYLE" :key="modality" class="legend-item">
          <GraphSymbol :shape="style.shape" :color="style.color" /> {{ style.label }}
        </div>
      </div>
      <div class="legend-group">
        <div v-for="(style, type) in TERM_STYLE" :key="type" class="legend-item">
          <GraphSymbol :shape="style.shape" :color="style.color" /> {{ style.label }}
        </div>
      </div>
    </template>
    <template v-else-if="view === 'flow'">
      <!-- On the canvas the file kinds are left out: node labels already carry their colour. -->
      <div v-if="!compact" class="legend-group">
        <div v-for="(color, kind) in DOCUMENT_KIND_COLORS" :key="kind" class="legend-item">
          <GraphSymbol :shape="DOCUMENT_KIND_SHAPES[kind]" :color="color" /> {{ DOCUMENT_KIND_LABELS[kind] }}
        </div>
      </div>
      <div class="legend-group">
        <div v-for="shape in FLOW_SHAPES" :key="shape.label" class="legend-item">
          <svg width="26" height="16" aria-hidden="true">
            <path
              :d="shape.path"
              :fill="shape.filled ? EDGE_COLOR : 'none'"
              :stroke="EDGE_COLOR"
              stroke-width="1.5"
              :stroke-dasharray="shape.dashed ? '3 2' : undefined"
            />
          </svg>
          {{ shape.label }}
        </div>
        <div v-if="!compact" class="legend-item legend-note">
          Each column is one step from the start, and each file is drawn under the first file that reaches it. Other
          references (loops back, or a second way into a file) are listed in the file's details; turn on Every path
          to draw the forward ones too.
        </div>
      </div>
    </template>
    <div v-else class="legend-group">
      <div v-for="(color, kind) in DOCUMENT_KIND_COLORS" :key="kind" class="legend-item">
        <GraphSymbol :shape="DOCUMENT_KIND_SHAPES[kind]" :color="color" /> {{ DOCUMENT_KIND_LABELS[kind] }}
      </div>
      <div class="legend-item"><GraphSymbol shape="ellipse" :color="SECTION_COLOR" :size="8" /> Section</div>
      <div class="legend-item legend-note">Bigger file = more sections and links. Point at a dot to see its heading.</div>
    </div>
    <div class="legend-group">
      <div v-for="edge in edges" :key="edge.label" class="legend-item">
        <svg width="24" height="8" aria-hidden="true">
          <line x1="1" y1="4" x2="23" y2="4" :stroke="edge.color" stroke-width="2" :stroke-dasharray="edge.dash" />
        </svg>
        {{ edge.label }}
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import GraphSymbol from '@/components/ui/GraphSymbol.vue'
import {
  DOCUMENT_KIND_COLORS,
  DOCUMENT_KIND_LABELS,
  DOCUMENT_KIND_SHAPES,
  EDGE_COLOR,
  MODALITY_STYLE,
  SECTION_COLOR,
  STRUCTURE_EDGE_COLOR,
  TEMPORAL_EDGE_COLOR,
  TERM_STYLE,
  CONFLICT_COLORS,
} from '@/lib/graphStyle'
import type { GraphView } from '@/types/api'

// Compact drops the modality symbols, which the filter chips above the canvas already show.
const props = withDefaults(defineProps<{ view: GraphView; compact?: boolean; conflicts?: boolean }>(), {
  compact: false,
  conflicts: false,
})


const DASHED = '5 3'
// Outlines of the flow's box shapes, drawn in a 26×16 box.
const FLOW_SHAPES = [
  { label: 'Start', path: 'M8 2h10a6 6 0 0 1 0 12H8a6 6 0 0 1 0-12z', filled: true },
  { label: 'End, goes no further', path: 'M8 2h10a6 6 0 0 1 0 12H8a6 6 0 0 1 0-12z', filled: false },
  { label: 'File', path: 'M4 2h18a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2z', filled: false },
  { label: 'Workflow', path: 'M5 2h16l3 3v6l-3 3H5l-3-3V5z', filled: false },
  { label: 'Skill', path: 'M6 2h18l-4 12H2z', filled: false },
  { label: 'Not in this project', path: 'M6 2h18l-4 12H2z', filled: false, dashed: true },
]
const DOTTED = '2 3'

const conflictEdges = computed(() =>
  props.conflicts
    ? [
        { label: 'Conflict', color: CONFLICT_COLORS.conflict, dash: undefined },
        { label: 'Possible conflict', color: CONFLICT_COLORS.possible, dash: DASHED },
      ]
    : [],
)
const edges = computed(() => [...baseEdges.value, ...conflictEdges.value])
const baseEdges = computed(() => {
  if (props.view === 'flow') return [{ label: 'Reference to the next step', color: EDGE_COLOR, dash: undefined }]
  return props.view === 'directives'
    ? [
        { label: 'Performs action', color: EDGE_COLOR, dash: undefined },
        { label: 'Applies when', color: EDGE_COLOR, dash: DASHED },
        { label: 'Except when', color: EDGE_COLOR, dash: DOTTED },
        { label: 'Before, after, until, during, every', color: TEMPORAL_EDGE_COLOR, dash: undefined },
      ]
    : [
        { label: 'Markdown link', color: STRUCTURE_EDGE_COLOR, dash: undefined },
        { label: 'Mentioned by name', color: STRUCTURE_EDGE_COLOR, dash: DASHED },
      ]
})
</script>

<style scoped>
.legend {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.legend-group {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 4px 12px;
}
.compact .legend-group {
  grid-template-columns: minmax(0, 1fr);
}
.legend-item {
  display: flex;
  align-items: center;
  gap: 8px;
}
.legend-note {
  grid-column: 1 / -1;
  opacity: 0.7;
}
</style>
