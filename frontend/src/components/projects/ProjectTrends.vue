<template>
  <div v-if="cycles.length" class="trends" role="group" :aria-label="`Project trends across ${cycles.length} completed analyses`">
    <span class="runs text-caption text-medium-emphasis" aria-hidden="true">
      {{ cycles.length }} {{ cycles.length === 1 ? 'run' : 'runs' }}
    </span>
    <v-tooltip v-for="trend in trends" :key="trend.metric.key" :text="trend.summary" location="bottom">
      <template #activator="{ props: tooltip }">
        <div v-bind="tooltip" class="trend" tabindex="0" :aria-label="trend.summary">
          <div class="trend-text" aria-hidden="true">
            <span class="trend-label">{{ trend.metric.label }}</span>
            <span class="trend-value">
              {{ trend.current }}
              <span v-if="trend.delta" class="delta" :class="trend.deltaTone">
                <v-icon :icon="trend.delta > 0 ? 'mdi-menu-up' : 'mdi-menu-down'" size="16" />{{ Math.abs(trend.delta) }}
              </span>
            </span>
          </div>
          <Sparkline :values="trend.values" :highlight-index="trend.focusIndex" :color="trend.metric.color" />
        </div>
      </template>
    </v-tooltip>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { getAnalysis } from '@/api/analyses'
import { listAnalyses } from '@/api/projects'
import { usePolling } from '@/composables/usePolling'
import Sparkline from '@/components/ui/Sparkline.vue'
import { isFinished, type Analysis } from '@/types/api'
import { metricTrend, trendCycles, TREND_METRICS } from '@/utils/trends'

const props = defineProps<{ analysisId: number }>()

const projectId = ref<number | null>(null)
const analyses = ref<Analysis[]>([])
// Keeps the lines current while a run is in progress, so its point appears when it completes.
const polling = usePolling(loadAnalyses)

const cycles = computed(() => trendCycles(analyses.value))
const trends = computed(() => TREND_METRICS.map((metric) => metricTrend(metric, cycles.value, props.analysisId)))

watch(() => props.analysisId, load, { immediate: true })

async function load(analysisId: number) {
  try {
    const known = analyses.value.find((analysis) => analysis.id === analysisId)
    projectId.value = known?.project_id ?? (await getAnalysis(analysisId)).project_id
    await loadAnalyses()
  } catch (error) {
    // The analysis page reports load errors itself; the header just stays empty.
    console.error('Could not load project trends', error)
    analyses.value = []
    polling.stop()
  }
}

async function loadAnalyses() {
  if (projectId.value === null) return
  analyses.value = await listAnalyses(projectId.value)
  if (analyses.value.some((analysis) => !isFinished(analysis.status))) polling.start()
  else polling.stop()
}
</script>

<style scoped>
.trends {
  display: flex;
  align-items: center;
  gap: 20px;
}
.trend {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 2px 6px;
  border-radius: 6px;
  cursor: default;
}
.trend:hover,
.trend:focus-visible {
  background: rgba(255, 255, 255, 0.05);
}
.trend:focus-visible {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: 1px;
}
.trend-text {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  line-height: 1.15;
}
.trend-label {
  font-size: 11px;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  opacity: 0.7;
}
.trend-value {
  display: flex;
  align-items: center;
  font-size: 14px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.delta {
  display: inline-flex;
  align-items: center;
  font-size: 11px;
  font-weight: 500;
}
</style>
