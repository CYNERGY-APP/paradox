<template>
  <svg
    :width="width"
    :height="height"
    :viewBox="`0 0 ${width} ${height}`"
    class="sparkline"
    :style="{ color: `rgb(var(--v-theme-${color}))` }"
    aria-hidden="true"
  >
    <path v-if="areaPath" :d="areaPath" class="area" />
    <path v-if="linePath" :d="linePath" class="line" />
    <circle v-if="highlight" :cx="highlight.x" :cy="highlight.y" :r="DOT_RADIUS" class="dot" />
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { area, curveMonotoneX, line } from 'd3-shape'

const props = withDefaults(
  defineProps<{ values: number[]; highlightIndex?: number; color?: string; width?: number; height?: number }>(),
  { highlightIndex: -1, color: 'info', width: 64, height: 22 },
)

const DOT_RADIUS = 2.5
// Keeps the dot and the line stroke inside the box at the extremes.
const PADDING = DOT_RADIUS + 0.5

type Point = { x: number; y: number }

const points = computed<Point[]>(() => {
  const { values, width, height } = props
  if (!values.length) return []
  const min = Math.min(...values)
  const range = Math.max(...values) - min
  const innerWidth = width - 2 * PADDING
  const innerHeight = height - 2 * PADDING
  const step = values.length > 1 ? innerWidth / (values.length - 1) : 0
  return values.map((value, index) => ({
    // A single run sits in the middle; a flat series draws along the middle line.
    x: values.length > 1 ? PADDING + index * step : width / 2,
    y: range ? PADDING + innerHeight * (1 - (value - min) / range) : height / 2,
  }))
})

const linePath = computed(() =>
  points.value.length > 1 ? line<Point>((p) => p.x, (p) => p.y).curve(curveMonotoneX)(points.value) : null,
)

const areaPath = computed(() =>
  points.value.length > 1
    ? area<Point>((p) => p.x, props.height, (p) => p.y).curve(curveMonotoneX)(points.value)
    : null,
)

const highlight = computed(() => points.value[props.highlightIndex] ?? null)
</script>

<style scoped>
.sparkline {
  display: block;
  overflow: visible;
}
.line {
  fill: none;
  stroke: currentColor;
  stroke-width: 1.5;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.area {
  fill: currentColor;
  opacity: 0.14;
}
.dot {
  fill: currentColor;
  stroke: rgb(var(--v-theme-surface));
  stroke-width: 1.5;
}
</style>
