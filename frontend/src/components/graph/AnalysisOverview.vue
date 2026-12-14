<template>
  <div class="pa-4">
    <v-alert v-if="analysis?.extractor === HEURISTIC_EXTRACTOR" type="info" variant="tonal" density="compact" class="mb-4">
      This run used the offline keyword extractor. It misses and mislabels rules. Set
      <code>PARADOX_LLM_PROVIDER</code> to use an LLM.
    </v-alert>

    <div class="stats mb-5">
      <div v-for="stat in stats" :key="stat.label" class="stat">
        <div class="text-h6" :class="stat.tone">{{ stat.value }}</div>
        <div class="text-caption text-medium-emphasis">{{ stat.label }}</div>
      </div>
    </div>

    <h3 class="section-title">Directives by modality</h3>
    <div v-for="modality in MODALITIES" :key="modality" class="modality-row mb-2">
      <GraphSymbol :shape="MODALITY_STYLE[modality].shape" :color="MODALITY_STYLE[modality].color" />
      <span class="modality-label text-body-2">{{ MODALITY_STYLE[modality].label }}</span>
      <v-progress-linear
        :model-value="share(counts[modality])"
        :color="MODALITY_STYLE[modality].color"
        height="6"
        rounded
        :aria-label="`${MODALITY_STYLE[modality].label}: ${counts[modality]} directives`"
      />
      <span class="count text-body-2">{{ counts[modality] }}</span>
    </div>

    <h3 class="section-title mt-5">Extraction quality</h3>
    <div v-for="check in qualityChecks" :key="check.label" class="quality-row text-body-2 mb-1">
      <v-icon :icon="check.count ? 'lottie:warning' : 'lottie:check'" :color="check.count ? 'warning' : 'success'" size="18" />
      <span class="flex-grow-1">{{ check.label }}</span>
      <span>{{ check.count }}</span>
    </div>

    <h3 class="section-title mt-5">Legend</h3>
    <GraphLegend :view="view" />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import GraphLegend from '@/components/graph/GraphLegend.vue'
import GraphSymbol from '@/components/ui/GraphSymbol.vue'
import { MODALITY_STYLE } from '@/lib/graphStyle'
import { modalityCounts } from '@/utils/graph'
import { MODALITIES, type Analysis, type Conflict, type Directive, type GraphView } from '@/types/api'

const props = defineProps<{ analysis: Analysis | null; directives: Directive[]; conflicts: Conflict[]; view: GraphView }>()

const HEURISTIC_EXTRACTOR = 'heuristic'
const LOW_CONFIDENCE = 0.5

const counts = computed(() => modalityCounts(props.directives))

const stats = computed(() => [
  { label: 'Files', value: props.analysis?.documents_total ?? 0, tone: '' },
  { label: 'Directives', value: props.directives.length, tone: '' },
  {
    label: 'Failed sections',
    value: props.analysis?.sections_failed ?? 0,
    tone: props.analysis?.sections_failed ? 'text-error' : '',
  },
  { label: 'Conflicts', value: props.conflicts.length, tone: props.conflicts.length ? 'text-error' : '' },
])

const qualityChecks = computed(() => [
  { label: 'Quote not found in source', count: props.directives.filter((d) => !d.quote_verified).length },
  { label: `Confidence below ${LOW_CONFIDENCE}`, count: props.directives.filter((d) => d.confidence < LOW_CONFIDENCE).length },
])

function share(count: number): number {
  return props.directives.length ? (100 * count) / props.directives.length : 0
}
</script>

<style scoped>
.stats {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 8px;
}
.stat {
  padding: 8px 10px;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.05);
}
.section-title {
  font-size: 0.8125rem;
  font-weight: 600;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  opacity: 0.7;
  margin-bottom: 10px;
}
.modality-row {
  display: grid;
  grid-template-columns: 12px 80px 1fr 28px;
  align-items: center;
  gap: 8px;
}
.count {
  text-align: right;
}
.quality-row {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>
