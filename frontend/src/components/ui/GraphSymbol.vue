<template>
  <svg :width="size" :height="size" viewBox="0 0 16 16" aria-hidden="true" class="graph-symbol">
    <circle v-if="shape === 'ellipse'" cx="8" cy="8" r="6.5" v-bind="paint" />
    <rect
      v-else-if="shape === 'round-rectangle'"
      :x="CENTER - RADIUS"
      :y="CENTER - RADIUS * ROUND_RECTANGLE.halfHeight"
      :width="2 * RADIUS"
      :height="2 * RADIUS * ROUND_RECTANGLE.halfHeight"
      :rx="RADIUS * ROUND_RECTANGLE.corner"
      v-bind="paint"
    />
    <polygon v-else :points="points(shape)" stroke-linejoin="round" v-bind="paint" />
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { ROUND_RECTANGLE, SYMBOL_POLYGONS, type PolygonShape, type SymbolShape } from '@/lib/graphStyle'

const props = withDefaults(defineProps<{ shape: SymbolShape; color: string; size?: number; outlined?: boolean }>(), {
  size: 12,
  outlined: false,
})

const CENTER = 8
const RADIUS = 6.5

const points = (shape: PolygonShape) =>
  SYMBOL_POLYGONS[shape].map(([x, y]) => `${CENTER + x * RADIUS},${CENTER + y * RADIUS}`).join(' ')

const paint = computed(() =>
  props.outlined ? { fill: 'none', stroke: props.color, 'stroke-width': 2 } : { fill: props.color },
)
</script>

<style scoped>
.graph-symbol {
  flex-shrink: 0;
  display: inline-block;
  vertical-align: middle;
}
</style>
