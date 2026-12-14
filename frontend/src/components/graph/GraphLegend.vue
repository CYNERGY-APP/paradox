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
const baseEdges = computed(() =>
  props.view === 'directives'
    ? [
        { label: 'Performs action', color: EDGE_COLOR, dash: undefined },
        { label: 'Applies when', color: EDGE_COLOR, dash: DASHED },
        { label: 'Except when', color: EDGE_COLOR, dash: DOTTED },
        { label: 'Before, after, until, during, every', color: TEMPORAL_EDGE_COLOR, dash: undefined },
      ]
    : [
        { label: 'Markdown link', color: STRUCTURE_EDGE_COLOR, dash: undefined },
        { label: 'Mentioned by name', color: STRUCTURE_EDGE_COLOR, dash: DASHED },
      ],
)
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
