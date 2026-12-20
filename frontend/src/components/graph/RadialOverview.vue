<template>
  <div ref="container" class="radial">
    <!-- The zoom transform is a CSS transform on this wrapper, written outside Vue. The browser
         moves and scales the already painted SVG on the GPU instead of repainting it every frame. -->
    <div ref="stage" class="stage">
    <svg
      v-if="layout"
      :width="layout.width"
      :height="layout.height"
      role="group"
      :aria-label="description"
    >
      <defs>
        <!-- Neon glow: a blurred, brightened copy drawn under the original. -->
        <filter
          v-for="glow in GLOWS"
          :id="glow.id"
          :key="glow.id"
          x="-20%"
          y="-20%"
          width="140%"
          height="140%"
          color-interpolation-filters="sRGB"
        >
          <feGaussianBlur in="SourceGraphic" :stdDeviation="glow.blur" result="blur" />
          <feComponentTransfer in="blur" result="halo">
            <feFuncA type="linear" :slope="glow.strength" />
          </feComponentTransfer>
          <feMerge>
            <feMergeNode in="halo" />
            <feMergeNode in="SourceGraphic" />
          </feMerge>
        </filter>
      </defs>
      <g :transform="`translate(${layout.center.x},${layout.center.y})`">
        <circle v-for="radius in layout.guideRadii" :key="radius" :r="radius" class="guide" />

        <g class="ribbons" filter="url(#radial-glow-soft)">
          <path
            v-for="item in layout.ribbons"
            :key="item.id"
            :d="item.path"
            :fill="DOCUMENT_KIND_COLORS[item.kind]"
            :fill-opacity="ribbonOpacity(item)"
            class="ribbon"
          >
            <title>{{ ribbonTitle(item) }}</title>
          </path>
        </g>

        <g
          v-for="file in layout.files"
          :key="file.id"
          class="file"
          :class="{ dim: isDimmed(file.id) }"
          tabindex="0"
          role="button"
          :aria-label="fileLabel(file)"
          @mouseenter="setHover(file.id)"
          @mouseleave="setHover(null)"
          @focus="setHover(file.id)"
          @blur="setHover(null)"
          @click="emit('open-file', file.id)"
          @keydown.enter.prevent="emit('open-file', file.id)"
          @keydown.space.prevent="emit('open-file', file.id)"
        >
          <path :d="file.hitPath" class="hit" />
          <path :d="file.bandPath" :fill="DOCUMENT_KIND_COLORS[file.kind]" class="band" filter="url(#radial-glow)" />
          <line
            v-for="spoke in spokesByFile.get(file.id)"
            :key="spoke.id"
            :x1="spoke.x1"
            :y1="spoke.y1"
            :x2="spoke.x2"
            :y2="spoke.y2"
            :stroke="DOCUMENT_KIND_COLORS[file.kind]"
            class="spoke"
          />
          <text :transform="file.labelTransform" :text-anchor="file.labelAnchor" dominant-baseline="middle" class="label">
            <tspan>{{ file.shortLabel }}</tspan>
            <tspan dx="6" class="label-count">{{ file.count }}</tspan>
          </text>
          <title>{{ file.label }}</title>
        </g>

        <g
          v-for="(group, index) in layout.groups"
          :key="group.id"
          class="group"
          :class="{ dim: isGroupDimmed(group), openable: !!group.path }"
          :tabindex="group.path ? 0 : undefined"
          :role="group.path ? 'button' : undefined"
          :aria-label="group.path ? `${group.title}. Press Enter to ${groupAction(group)}.` : undefined"
          @mouseenter="setHover(group.id)"
          @mouseleave="setHover(null)"
          @focus="setHover(group.id)"
          @blur="setHover(null)"
          @click="openFolder(group)"
          @keydown.enter.prevent="openFolder(group)"
          @keydown.space.prevent="openFolder(group)"
        >
          <path
            :d="group.bandPath"
            :fill="group.kind ? DOCUMENT_KIND_COLORS[group.kind] : GROUP_COLOR"
            class="group-band"
            filter="url(#radial-glow)"
          />
          <path :id="`radial-group-${index}`" :d="group.textPath" fill="none" />
          <text v-if="group.label" class="group-label">
            <textPath :href="`#radial-group-${index}`" startOffset="50%" text-anchor="middle">{{ group.label }}</textPath>
          </text>
          <title>{{ group.title }}</title>
        </g>

        <g class="dots" filter="url(#radial-glow)">
          <!-- Hover dims a whole file's group, so it restyles ~40 groups instead of every dot. -->
          <g
            v-for="group in dotGroups"
            :key="group.fileId"
            class="dot-file"
            :class="{ dim: !searching && isDimmed(group.fileId) }"
            @mouseenter="setHover(group.fileId)"
            @mouseleave="setHover(null)"
          >
            <path
              v-for="{ dot, path, title } in group.shapes"
              :key="dot.id"
              :d="path"
              :fill="MODALITY_STYLE[dot.modality].color"
              class="dot"
              :class="{ loose: !dot.sharedTerms, dim: searching && !matchesQuery(dot.node, query) }"
              @click.stop="emit('select', dot.id)"
            >
              <title>{{ title }}</title>
            </path>
          </g>
        </g>

        <!-- Conflicts sit above everything else; the curve bends through the centre like the ribbons. -->
        <g v-if="conflictCurves.length" class="conflicts">
          <path
            v-for="curve in conflictCurves"
            :key="curve.id"
            :d="curve.path"
            :stroke="CONFLICT_COLORS[curve.verdict]"
            class="conflict"
            :class="[curve.verdict, { dim: isConflictDimmed(curve) }]"
          >
            <title>{{ curve.title }}</title>
          </path>
          <circle
            v-for="end in conflictEnds"
            :key="end.id"
            :cx="end.x"
            :cy="end.y"
            :r="end.r + 2"
            :stroke="CONFLICT_COLORS[end.verdict]"
            class="conflict-end"
            :class="{ dim: isConflictEndDimmed(end.id) }"
          />
        </g>

        <g class="center" aria-live="polite">
          <template v-if="hoveredGroup">
            <text y="-30" class="center-kind">Folder</text>
            <text y="-6" class="center-title">{{ hoveredGroup.name }}</text>
            <text y="20" class="center-line">{{ hoveredGroup.fileIds.length }} files · {{ hoveredGroup.directives }} directives</text>
            <text v-if="hoveredGroup.path" y="40" class="center-hint">Click to {{ groupAction(hoveredGroup) }}</text>
          </template>
          <template v-else-if="hoveredFile">
            <text y="-30" class="center-kind">{{ KIND_LABELS[hoveredFile.kind] }}</text>
            <text y="-6" class="center-title">{{ hoveredFile.shortLabel }}</text>
            <text y="20" class="center-line">{{ hoveredFile.count }} directives · {{ hoveredFile.connectedCount }} share terms</text>
            <text y="40" class="center-line">
              {{ hoveredFile.partners.length }} connected {{ hoveredFile.partners.length === 1 ? 'file' : 'files' }}
            </text>
          </template>
          <template v-else>
            <text v-if="folder" y="-48" class="center-kind">{{ folderDisplayName(folder) }}</text>
            <text y="-14" class="center-number">{{ layout.totals.directives }}</text>
            <text y="14" class="center-line">directives in {{ layout.files.length }} files</text>
            <text y="34" class="center-line">{{ layout.totals.crossFileTerms }} terms shared across files</text>
          </template>
        </g>
      </g>
    </svg>
    </div>
    <!-- Shown only while dragging: carries the grabbing cursor (changing the inherited cursor on an
         ancestor restyles every dot) and keeps the pointer from hit-testing dots mid-drag. -->
    <div class="drag-shield" />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, onUpdated, ref, watch } from 'vue'
import { select } from 'd3-selection'
import { zoom, zoomIdentity, type ZoomTransform } from 'd3-zoom'
import { CONFLICT_COLORS, DOCUMENT_KIND_COLORS, MODALITY_STYLE } from '@/lib/graphStyle'
import type { ConflictLink } from '@/utils/conflicts'
import { displayLabel, matchesQuery, sourceLocation, type DirectiveGraphOptions } from '@/utils/graph'
import {
  dotPath,
  folderDisplayName,
  isDirect,
  radialLayout,
  type RadialDot,
  type RadialFile,
  type RadialGroup,
  type RadialRibbon,
  type RadialSpoke,
} from '@/utils/radial'
import type { ConflictVerdict, DocumentKind, GraphElements } from '@/types/api'

const props = withDefaults(
  defineProps<{
    elements: GraphElements
    options: DirectiveGraphOptions
    query: string
    description: string
    /** Folder path whose files are shown; empty for every file. */
    folder: string
    /** Directive-to-directive conflicts drawn above the diagram. */
    conflictLinks?: ConflictLink[]
  }>(),
  { conflictLinks: () => [] },
)

const emit = defineEmits<{ 'open-file': [id: string]; 'open-folder': [path: string]; select: [id: string] }>()

const KIND_LABELS: Record<DocumentKind, string> = { core: 'Core file', workflow: 'Workflow', skill: 'Skill', other: 'Other file' }
const RIBBON_BASE_OPACITY = 0.35
const RIBBON_ACTIVE_OPACITY = 0.8
const RIBBON_FADED_OPACITY = 0.04
const GROUP_COLOR = '#7b8ea2'
// Blur radius in diagram units and how much the halo is brightened. Filters apply per layer, not
// per dot, so 700 dots still cost a single pass.
const GLOWS = [
  { id: 'radial-glow', blur: 1.4, strength: 0.7 },
  { id: 'radial-glow-soft', blur: 2, strength: 0.35 },
]
const MIN_ZOOM = 0.5
const MAX_ZOOM = 8
const CLICK_DISTANCE = 4

const container = ref<HTMLDivElement>()
const stage = ref<HTMLDivElement>()
let pendingTransform: ZoomTransform | null = null
let transformFrame = 0
// Plain variable, not a ref: flipping it must never trigger a render.
let interacting = false

// Vue never sees the transform, so a gesture costs no re-render. A CSS transform on an HTML element
// is composited: mid-gesture the browser reuses the painted SVG instead of repainting thousands of
// glowing paths. Writes are batched to one per animation frame.
function scheduleTransform(transform: ZoomTransform) {
  pendingTransform = transform
  if (transformFrame) return
  transformFrame = requestAnimationFrame(() => {
    transformFrame = 0
    if (!pendingTransform || !stage.value) return
    const { x, y, k } = pendingTransform
    stage.value.style.transform = `translate(${x}px,${y}px) scale(${k})`
    if (!interacting) applyZoomScale()
  })
}

// Keeps hairlines one screen pixel wide at any zoom (non-scaling-stroke ignores CSS transforms on
// HTML ancestors). Set inline on just those few elements: an inherited CSS variable on the stage
// would restyle all ~3,600 dots, which measured at ~400 ms per gesture.
function applyZoomScale() {
  const width = `${1 / (pendingTransform?.k ?? 1)}px`
  stage.value?.querySelectorAll<SVGElement>('.spoke, .guide').forEach((element) => (element.style.strokeWidth = width))
}

// Classes go on the container (static class binding, so Vue never overwrites them). The
// `interacting` class promotes the stage to its own GPU layer only during a gesture; dropping it
// afterwards makes the browser repaint once at the new scale, so text and edges end up sharp.
function setInteracting(active: boolean) {
  interacting = active
  container.value?.classList.toggle('interacting', active)
  if (!active) container.value?.classList.remove('panning')
}

// The drag shield must not appear on mousedown: the mouseup would land on it, and the browser
// then fires the click on the container instead of the file or dot, so nothing opens.
let pressedAt: { x: number; y: number } | null = null
function trackDrag(sourceEvent: Event | null | undefined) {
  if (!(sourceEvent instanceof MouseEvent)) return
  if (sourceEvent.type === 'mousedown') pressedAt = { x: sourceEvent.clientX, y: sourceEvent.clientY }
  else if (sourceEvent.type === 'mousemove' && pressedAt) {
    const moved = Math.hypot(sourceEvent.clientX - pressedAt.x, sourceEvent.clientY - pressedAt.y)
    if (moved > CLICK_DISTANCE) container.value?.classList.add('panning')
  }
}

// Hover changes re-render the whole diagram, so they are ignored while the pointer sweeps across
// dots during a drag or wheel zoom.
function setHover(id: string | null) {
  if (!interacting) hovered.value = id
}

// d3-zoom handles wheel, pinch and drag, and swallows the click that ends a drag so panning never
// opens a file. It listens on the untransformed container, so pointer maths stays in screen space.
const zoomBehavior = zoom<HTMLDivElement, unknown>()
  .scaleExtent([MIN_ZOOM, MAX_ZOOM])
  // Hand jitter under this many pixels still counts as a click rather than a pan.
  .clickDistance(CLICK_DISTANCE)
  .on('start', (event) => {
    setInteracting(true)
    trackDrag(event.sourceEvent)
  })
  .on('zoom', (event) => {
    trackDrag(event.sourceEvent)
    scheduleTransform(event.transform)
  })
  .on('end', () => {
    pressedAt = null
    setInteracting(false)
    applyZoomScale()
  })

function zoomBy(factor: number) {
  if (container.value) zoomBehavior.scaleBy(select(container.value), factor)
}

function resetZoom() {
  if (container.value) zoomBehavior.transform(select(container.value), zoomIdentity)
}

defineExpose({ zoomBy, resetZoom })
const size = ref({ width: 0, height: 0 })
const hovered = ref<string | null>(null)

const resizeObserver = new ResizeObserver(([entry]) => {
  size.value = { width: entry.contentRect.width, height: entry.contentRect.height }
})
// Elements recreated by a re-render (resize, new data) need the hairline width again.
onUpdated(applyZoomScale)
onMounted(() => {
  resizeObserver.observe(container.value!)
  select(container.value!).call(zoomBehavior).on('dblclick.zoom', null)
})
onBeforeUnmount(() => {
  resizeObserver.disconnect()
  cancelAnimationFrame(transformFrame)
  if (container.value) select(container.value).on('.zoom', null)
})

const layout = computed(() =>
  size.value.width && size.value.height ? radialLayout(props.elements, props.options, size.value, props.folder) : null,
)

// A new folder is a new diagram: start it centred, and drop the hover of the band that was clicked.
watch(
  () => props.folder,
  () => {
    hovered.value = null
    resetZoom()
  },
)

function openFolder(group: RadialGroup) {
  if (group.path) emit('open-folder', group.path)
}

// The top-level group is the files outside every subfolder, not a folder of its own.
function groupAction(group: RadialGroup): string {
  return group.path && isDirect(group.path) ? 'show only these files' : 'show only this folder'
}
// Path and tooltip strings are built once per layout instead of on every hover re-render.
const dotGroups = computed(() => {
  const groups = new Map<string, { fileId: string; shapes: { dot: RadialDot; path: string; title: string }[] }>()
  layout.value?.dots.forEach((dot) => {
    const group = groups.get(dot.fileId) ?? { fileId: dot.fileId, shapes: [] }
    group.shapes.push({ dot, path: dotPath(dot), title: dotTitle(dot) })
    groups.set(dot.fileId, group)
  })
  return [...groups.values()]
})
const searching = computed(() => !!props.query.trim())
const hoveredFile = computed(() => layout.value?.files.find((file) => file.id === hovered.value) ?? null)
const hoveredGroup = computed(() => layout.value?.groups.find((group) => group.id === hovered.value) ?? null)
// Files whose ribbons light up: the hovered file, or every file in the hovered folder.
const activeFiles = computed(() => {
  if (hoveredFile.value) return new Set([hoveredFile.value.id])
  if (hoveredGroup.value) return new Set(hoveredGroup.value.fileIds)
  return null
})
// Files kept bright: term partners plus conflict partners, so the far end of every lit curve stays visible.
const related = computed(() => {
  if (hoveredFile.value) {
    const conflictFiles = activeConflictCurves.value.flatMap((curve) => curve.files)
    return new Set([hoveredFile.value.id, ...hoveredFile.value.partners, ...conflictFiles])
  }
  if (hoveredGroup.value) return new Set(hoveredGroup.value.fileIds)
  return null
})
const spokesByFile = computed(() => {
  const groups = new Map<string, RadialSpoke[]>()
  layout.value?.spokes.forEach((spoke) => groups.set(spoke.fileId, [...(groups.get(spoke.fileId) ?? []), spoke]))
  return groups
})

interface ConflictCurve {
  id: string
  path: string
  verdict: ConflictVerdict
  files: [string, string]
  dots: [string, string]
  title: string
}

// Only conflicts whose two dots are on screen (folder, modality filters) are drawn.
const conflictCurves = computed<ConflictCurve[]>(() => {
  const dots = new Map(layout.value?.dots.map((dot) => [dot.id, dot]) ?? [])
  return props.conflictLinks.flatMap((link) => {
    const a = dots.get(link.source)
    const b = dots.get(link.target)
    if (!a || !b) return []
    const label = link.verdict === 'conflict' ? 'Conflict' : 'Possible conflict'
    return [{
      id: link.id,
      // Control point between the centre and the chord midpoint, so nearby dots get a shallow curve.
      path: `M${a.x},${a.y}Q${(a.x + b.x) / 4},${(a.y + b.y) / 4} ${b.x},${b.y}`,
      verdict: link.verdict,
      files: [a.fileId, b.fileId],
      dots: [a.id, b.id],
      title: `${label}\n${sourceLocation(a.node)}: ${a.node.quote}\n${sourceLocation(b.node)}: ${b.node.quote}`,
    }]
  })
})
// A ring marks every dot that takes part in a conflict; a definite conflict wins over a possible one.
const conflictEnds = computed(() => {
  const dots = new Map(layout.value?.dots.map((dot) => [dot.id, dot]) ?? [])
  const ends = new Map<string, { id: string; x: number; y: number; r: number; fileId: string; verdict: ConflictVerdict }>()
  for (const link of props.conflictLinks) {
    if (!dots.has(link.source) || !dots.has(link.target)) continue
    for (const id of [link.source, link.target]) {
      const dot = dots.get(id)!
      const verdict = ends.get(id)?.verdict === 'conflict' ? 'conflict' : link.verdict
      ends.set(id, { id, x: dot.x, y: dot.y, r: dot.r, fileId: dot.fileId, verdict })
    }
  }
  return [...ends.values()]
})

// Curves that touch the hovered file or folder; empty when nothing is hovered.
const activeConflictCurves = computed(() => {
  const files = activeFiles.value
  return files ? conflictCurves.value.filter((curve) => curve.files.some((file) => files.has(file))) : []
})
// Ring ends stay lit only when they belong to a lit curve, not merely to a related file.
const activeConflictDots = computed(() => new Set(activeConflictCurves.value.flatMap((curve) => curve.dots)))
function isConflictDimmed(curve: ConflictCurve): boolean {
  return !!activeFiles.value && !curve.files.some((file) => activeFiles.value!.has(file))
}
function isConflictEndDimmed(dotId: string): boolean {
  return !!activeFiles.value && !activeConflictDots.value.has(dotId)
}

// A folder band fades when the hovered file is not in it, or when another folder is hovered.
function isGroupDimmed(group: RadialGroup): boolean {
  if (hoveredFile.value) return !group.fileIds.includes(hoveredFile.value.id)
  return !!hoveredGroup.value && hoveredGroup.value.id !== group.id
}

function isDimmed(fileId: string): boolean {
  return !!related.value && !related.value.has(fileId)
}

function ribbonOpacity(item: RadialRibbon): number {
  if (!activeFiles.value) return RIBBON_BASE_OPACITY
  return activeFiles.value.has(item.source) || activeFiles.value.has(item.target) ? RIBBON_ACTIVE_OPACITY : RIBBON_FADED_OPACITY
}

const nameOf = (id: string) => layout.value?.files.find((file) => file.id === id)?.label ?? id

function ribbonTitle(item: RadialRibbon): string {
  return `${nameOf(item.source)} ↔ ${nameOf(item.target)}: ${item.weight} shared ${item.weight === 1 ? 'term' : 'terms'}`
}

function fileLabel(file: RadialFile): string {
  return `${file.label}, ${KIND_LABELS[file.kind]}, ${file.count} directives, shares terms with ${file.partners.length} files. Press Enter to open.`
}

function dotTitle(dot: RadialDot): string {
  const shared = dot.sharedTerms ? `${dot.sharedTerms} shared ${dot.sharedTerms === 1 ? 'term' : 'terms'}` : 'shares no terms'
  return `${MODALITY_STYLE[dot.modality].label}: ${displayLabel(dot.node)}\n${sourceLocation(dot.node)} · ${shared}\n${dot.node.quote}`
}
</script>

<style scoped>
.radial {
  position: absolute;
  inset: 0;
  overflow: hidden;
}
.radial {
  cursor: grab;
}
.drag-shield {
  display: none;
  position: absolute;
  inset: 0;
  cursor: grabbing;
}
.radial.panning .drag-shield {
  display: block;
}
.stage {
  transform-origin: 0 0;
}
.stage svg {
  display: block;
}
/* Own GPU layer only mid-gesture: frames are then composited, not repainted. */
.radial.interacting .stage {
  will-change: transform;
}
/* Hairline stroke width is set inline per zoom level, see applyZoomScale. */
.guide {
  stroke-width: 1px;
  fill: none;
  stroke: rgba(255, 255, 255, 0.06);
  stroke-dasharray: 2 4;
}
.ribbon {
  transition: fill-opacity 150ms ease;
  mix-blend-mode: screen;
}
.file {
  cursor: pointer;
  outline: none;
  transition: opacity 150ms ease;
}
.file.dim {
  opacity: 0.15;
}
.hit {
  fill: transparent;
}
/* The browser's focus box is a rectangle around the whole ring, so it is always off; focus is shown
   on the band instead. A band that was clicked keeps focus after it stops being a link, so this
   cannot depend on .openable. */
.group {
  outline: none;
  transition: opacity 150ms ease;
}
.group.dim {
  opacity: 0.3;
}
.group-band {
  fill-opacity: 0.75;
  /* A wide invisible stroke makes the thin band easy to hover. */
  stroke: transparent;
  stroke-width: 8px;
}
.group.openable {
  cursor: pointer;
}
.group:hover .group-band,
.group.openable:focus-visible .group-band {
  fill-opacity: 1;
}
.group.openable:focus-visible .group-band {
  stroke: #fff;
  stroke-width: 2px;
}
.group-label {
  fill: #a9b9c8;
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.08em;
}
.group:hover .group-label,
.group:focus-visible .group-label {
  fill: #fff;
}
.file:focus-visible .band {
  stroke: #fff;
  stroke-width: 2;
}
.spoke {
  stroke-opacity: 0.22;
  stroke-width: 1px;
}
.label {
  fill: #c9d6e2;
  font-size: 11px;
}
.file:hover .label,
.file:focus-visible .label {
  fill: #fff;
  font-weight: 600;
}
.label-count {
  fill: #8fa3b6;
  font-weight: 600;
}
.dot {
  cursor: pointer;
  stroke: #1b242d;
  stroke-width: 0.6;
}
/* Fades are on the per-file group: animating ~3,600 dots restyles all of them every frame. */
.dot-file {
  transition: opacity 150ms ease;
}
.dot-file.dim {
  opacity: 0.15;
}
/* Per-dot dimming is for search only. fill/stroke opacity, not `opacity`: element opacity gives
   every dot its own offscreen compositing pass. */
.dot.dim {
  fill-opacity: 0.15;
  stroke-opacity: 0.15;
}
.dot.loose {
  fill-opacity: 0.45;
  stroke-opacity: 0.45;
}
.dot.loose.dim {
  fill-opacity: 0.1;
  stroke-opacity: 0.1;
}
.dot:hover {
  stroke: #fff;
  stroke-width: 1.5;
}
.conflicts {
  pointer-events: none;
}
.conflict {
  fill: none;
  stroke-width: 1.6px;
  stroke-opacity: 0.85;
  stroke-linecap: round;
  pointer-events: stroke;
  transition: stroke-opacity 150ms ease;
}
.conflict.possible {
  stroke-dasharray: 4 3;
}
.conflict:hover {
  stroke-width: 3px;
  stroke-opacity: 1;
}
/* Hundreds of faded curves still add up to a visible haze, so they fade almost out. */
.conflict.dim {
  stroke-opacity: 0.025;
}
.conflict-end {
  fill: none;
  stroke-width: 1.2px;
}
.conflict-end.dim {
  stroke-opacity: 0.1;
}
.center text {
  text-anchor: middle;
  paint-order: stroke;
  stroke: #1b242d;
  stroke-width: 4px;
  stroke-linejoin: round;
  pointer-events: none;
}
.center-number {
  fill: #e3eaf1;
  font-size: 34px;
  font-weight: 300;
}
.center-title {
  fill: #e3eaf1;
  font-size: 15px;
  font-weight: 600;
}
.center-kind {
  fill: #8fa3b6;
  font-size: 11px;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}
.center-line {
  fill: #a9b9c8;
  font-size: 12px;
}
.center-hint {
  fill: #8fa3b6;
  font-size: 11px;
  font-style: italic;
}
@media (prefers-reduced-motion: reduce) {
  .ribbon,
  .file,
  .group,
  .dot-file {
    transition: none;
  }
}
</style>
