import type { Analysis } from '@/types/api'

export interface TrendMetric {
  key: string
  label: string
  /** Vuetify theme colour name used for the sparkline. */
  color: string
  /** Only conflicts have a clear good direction; more files or directives is neither good nor bad. */
  higherIsWorse: boolean
  read: (analysis: Analysis) => number
}

export interface MetricTrend {
  metric: TrendMetric
  values: number[]
  focusIndex: number
  current: number
  delta: number | null
  deltaTone: string
  summary: string
}

export const MAX_TREND_CYCLES = 12

export const TREND_METRICS: TrendMetric[] = [
  { key: 'documents', label: 'Files', color: 'success', higherIsWorse: false, read: (a) => a.documents_total },
  { key: 'directives', label: 'Directives', color: 'info', higherIsWorse: false, read: (a) => a.directives_total },
  { key: 'conflicts', label: 'Conflicts', color: 'error', higherIsWorse: true, read: (a) => a.conflicts_total },
]

/** Completed runs, oldest first. Failed and stopped runs have partial counts, so they would distort the line. */
export function trendCycles(analyses: Analysis[], max = MAX_TREND_CYCLES): Analysis[] {
  return analyses
    .filter((analysis) => analysis.status === 'completed')
    .sort((a, b) => a.id - b.id)
    .slice(-max)
}

function toneFor(metric: TrendMetric, delta: number | null): string {
  if (!delta || !metric.higherIsWorse) return 'text-medium-emphasis'
  return delta > 0 ? 'text-error' : 'text-success'
}

function describeDelta(delta: number | null): string {
  if (delta === null) return 'first completed run'
  if (delta === 0) return 'same as the previous run'
  return `${delta > 0 ? 'up' : 'down'} ${Math.abs(delta)} from the previous run`
}

/** Values per cycle, focused on the given analysis, or on the latest run when it is not among the cycles. */
export function metricTrend(metric: TrendMetric, cycles: Analysis[], focusId: number): MetricTrend {
  const values = cycles.map(metric.read)
  const found = cycles.findIndex((analysis) => analysis.id === focusId)
  const focusIndex = found === -1 ? cycles.length - 1 : found
  const current = values[focusIndex] ?? 0
  const delta = focusIndex > 0 ? current - values[focusIndex - 1] : null
  const focusAnalysis = cycles[focusIndex]
  const summary =
    `${metric.label} in analysis #${focusAnalysis?.id}: ${current}, ${describeDelta(delta)}. ` +
    `Last ${values.length} ${values.length === 1 ? 'run' : 'runs'}: ${values.join(', ')}.`
  return { metric, values, focusIndex, current, delta, deltaTone: toneFor(metric, delta), summary }
}
