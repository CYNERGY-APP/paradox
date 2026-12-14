<template>
  <div class="background-shapes" aria-hidden="true">
    <div v-for="glow in glows" :key="glow.id" class="glow" :style="glow.style" />
    <svg v-for="shape in shapes" :key="shape.id" class="shape" viewBox="-1.1 -1.1 2.2 2.2" :style="shape.style" focusable="false">
      <defs>
        <!-- Light sweeps across the whole figure from one side, shifting from one colour to another. -->
        <linearGradient :id="shape.id" gradientUnits="userSpaceOnUse" v-bind="shape.light">
          <stop offset="0" :stop-color="shape.colors[0]" />
          <stop offset="1" :stop-color="shape.colors[1]" stop-opacity="0.2" />
        </linearGradient>
      </defs>
      <g :transform="shape.fit">
        <path
          v-for="side in SIDES"
          :key="side"
          :d="shape.figure.faces[side]"
          :fill="`url(#${shape.id})`"
          :fill-opacity="FACE_LIGHT[side]"
        />
        <path
          :d="shape.figure.path"
          fill="none"
          :stroke="shape.colors[0]"
          :stroke-width="STROKE_WIDTH"
          stroke-linecap="round"
          vector-effect="non-scaling-stroke"
        />
      </g>
    </svg>
  </div>
</template>
<script setup lang="ts">
import { FIGURES, type Side } from '@/utils/impossibleFigures'

const props = defineProps<{
  /** Width in px of the centred content column; figures mostly stay out of it so they stay visible. */
  contentWidth: number
}>()

// Laid out in px on the window size at load, then stored as percentages and vmax so it follows
// later resizes.
const VIEW_WIDTH = window.innerWidth
const VIEW_HEIGHT = window.innerHeight
const VMAX = Math.max(VIEW_WIDTH, VIEW_HEIGHT) / 100
const STROKE_WIDTH = 1.25
// Lighter slate tones close to the background, plus tints of the theme's blue, purple and lime.
const SHAPE_COLORS = ['#c4d6e6', '#e3eaf1', '#7fb6e0', '#3b6fd1', '#8e44c4', '#a3cf1f']
const GLOW_COLORS = ['#3b6fd1', '#8e44c4', '#7fb6e0']
const GLOW_COUNT = 3
const SIDES: readonly Side[] = ['left', 'right', 'top']
// Tops catch the most light and left sides the least, which is what makes the faces read as solid.
const FACE_LIGHT: Record<Side, number> = { top: 0.55, right: 0.3, left: 0.12 }
// Radius ranges (in px on a 1600px-wide window) and how many figures of each size to try to
// place, largest first so the big ones get room.
const SIZE_TIERS = [
  { count: 3, min: 150, max: 190 },
  { count: 10, min: 100, max: 135 },
]
const SIZE_SCALE = Math.max(VIEW_WIDTH, VIEW_HEIGHT) / 1600
// A tilted figure can reach a little past its radius; most figures do not fill the corners of
// their square, so this stops short of the full √2.
const TILT_REACH = 1.15
const GAP = 10
// Chance of keeping a spot behind the content column, so only a few figures peek out from under it.
const BEHIND_CONTENT_CHANCE = 0.12
const PLACEMENT_ATTEMPTS = 400
const MARGIN = 40

const between = (min: number, max: number) => min + Math.random() * (max - min)
const pick = <T,>(items: readonly T[]) => items[Math.floor(Math.random() * items.length)]

interface Placement {
  x: number
  y: number
  radius: number
}

// Random scatter where no two figures can touch. A figure that finds no free spot after enough
// tries is dropped, so a small window simply gets fewer figures.
function scatter(): Placement[] {
  const radii = SIZE_TIERS.flatMap(({ count, min, max }) =>
    Array.from({ length: count }, () => between(min, max) * SIZE_SCALE),
  )
  const contentLeft = (VIEW_WIDTH - props.contentWidth) / 2
  const isOpen = (x: number) =>
    x < contentLeft || x > contentLeft + props.contentWidth || Math.random() < BEHIND_CONTENT_CHANCE
  return radii.reduce<Placement[]>((placed, radius) => {
    const fits = (x: number, y: number) =>
      placed.every((other) => Math.hypot(other.x - x, other.y - y) >= (radius + other.radius) * TILT_REACH + GAP)
    for (let attempt = 0; attempt < PLACEMENT_ATTEMPTS; attempt++) {
      const x = between(-MARGIN, VIEW_WIDTH + MARGIN)
      const y = between(-MARGIN, VIEW_HEIGHT + MARGIN)
      if (isOpen(x) && fits(x, y)) return [...placed, { x, y, radius }]
    }
    return placed
  }, [])
}

// Shuffled so every figure shows up once before any repeats.
const shuffledFigures = [...FIGURES].sort(() => Math.random() - 0.5)
const percentOf = (value: number, total: number) => `${((value / total) * 100).toFixed(2)}%`
const vmax = (value: number) => `${(value / VMAX).toFixed(2)}vmax`

// Gradient line across the figure, in the figure's own units, coming from a random direction.
function lightAcross(figure: (typeof FIGURES)[number]) {
  const angle = between(0, 2 * Math.PI)
  const [dx, dy] = [Math.cos(angle) * figure.extent, Math.sin(angle) * figure.extent]
  const [cx, cy] = figure.center
  return { x1: cx - dx, y1: cy - dy, x2: cx + dx, y2: cy + dy }
}

// Layout, tilt, colours and light are chosen again on every page load, then stay still.
const shapes = scatter().map(({ x, y, radius }, index) => {
  const figure = shuffledFigures[index % shuffledFigures.length]
  const color = pick(SHAPE_COLORS)
  return {
    id: `bg-shape-${index}`,
    figure,
    // Centres the figure on the origin and scales it to fit the unit square.
    fit: `scale(${1 / figure.extent}) translate(${-figure.center[0]} ${-figure.center[1]})`,
    light: lightAcross(figure),
    colors: [color, pick(SHAPE_COLORS.filter((other) => other !== color))],
    style: {
      left: percentOf(x, VIEW_WIDTH),
      top: percentOf(y, VIEW_HEIGHT),
      '--size': vmax(radius * 2 * 1.1),
      rotate: `${Math.round(between(0, 360))}deg`,
      opacity: between(0.1, 0.17).toFixed(2),
    },
  }
})

const glows = Array.from({ length: GLOW_COUNT }, (_, index) => {
  const radius = between(350, 600)
  const color = GLOW_COLORS[index % GLOW_COLORS.length]
  const alpha = Math.round(between(0.08, 0.14) * 255).toString(16).padStart(2, '0')
  return {
    id: `bg-glow-${index}`,
    style: {
      left: percentOf(between(0, VIEW_WIDTH), VIEW_WIDTH),
      top: percentOf(between(0, VIEW_HEIGHT), VIEW_HEIGHT),
      '--size': vmax(radius * 2),
      background: `radial-gradient(closest-side, ${color}${alpha}, ${color}00)`,
    },
  }
})
</script>
<style scoped>
.background-shapes {
  position: fixed;
  inset: 0;
  z-index: 0;
  overflow: hidden;
  pointer-events: none;
  /* Adds light to the slate background rather than painting over it. */
  mix-blend-mode: screen;
}
.glow,
.shape {
  position: absolute;
  width: var(--size);
  height: var(--size);
  translate: -50% -50%;
}
.shape {
  overflow: visible;
}
</style>
