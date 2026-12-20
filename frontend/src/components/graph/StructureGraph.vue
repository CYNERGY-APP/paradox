<template>
  <div ref="container" class="structure-graph">
    <canvas ref="canvas" role="img" :aria-label="description" />
    <ul v-if="legend.length" class="key text-caption" aria-label="Node key">
      <li v-for="item in legend" :key="item.label">
        <GraphSymbol :shape="item.shape" :color="item.color" :size="item.size" />
        {{ item.label }}
      </li>
    </ul>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { select } from 'd3-selection'
import { zoom, zoomIdentity, type ZoomTransform } from 'd3-zoom'
import type { Simulation } from 'd3-force'
import { buildForceModel, createSimulation, seedPositions, type ForceLink, type ForceModel, type ForceNode } from '@/lib/forceGraph'
import GraphSymbol from '@/components/ui/GraphSymbol.vue'
import {
  CANVAS_BACKGROUND,
  CONFLICT_COLORS,
  DOCUMENT_KIND_COLORS,
  DOCUMENT_KIND_LABELS,
  DOCUMENT_KIND_SHAPES,
  ERROR_COLOR,
  ROUND_RECTANGLE,
  STRUCTURE_ACCENT,
  SECTION_COLOR,
  STRUCTURE_LABEL_COLOR,
  SYMBOL_POLYGONS,
  type SymbolShape,
} from '@/lib/graphStyle'
import { matchesQuery } from '@/utils/graph'
import type { ConflictLink } from '@/utils/conflicts'
import type { DocumentKind, GraphElements } from '@/types/api'

const props = withDefaults(
  defineProps<{
    elements: GraphElements
    query: string
    selectedId: string | null
    description: string
    /** File-to-file conflicts drawn above the graph. They take no part in the layout. */
    conflictLinks?: ConflictLink[]
  }>(),
  { conflictLinks: () => [] },
)

const emit = defineEmits<{ select: [id: string | null] }>()

const MIN_ZOOM = 0.05
const MAX_ZOOM = 4
const MAX_FIT_ZOOM = 1.5
const FIT_PADDING = 40
const ANIMATION_MS = 300
const FADE_MS = 150
const DIM_ALPHA = 0.08
// File labels fade in between these rendered font sizes, as Obsidian's text fade does.
const LABEL_FADE_START_PX = 6
const LABEL_FADE_END_PX = 9
// Highlighted labels stay readable when zoomed out; no label grows past this when zoomed in.
const MIN_HIGHLIGHT_LABEL_PX = 11
const MAX_LABEL_PX = 18
const MAX_LABEL_CHARS = 48
const DRAG_THRESHOLD_PX = 3
// Keeps the simulation warm while dragging so neighbours swing after the pointer.
const DRAG_ALPHA_TARGET = 0.3
// Ticks run before the first frame so the graph appears roughly settled, then it animates the rest.
const WARMUP_TICKS = 20
const SETTLE_TICKS = 300
const UPDATE_ALPHA = 0.3
const HIT_SLOP_PX = 4
const ARROW_PX = 6
const MIN_LINE_PX = 0.6
const CONFLICT_LINE_PX = 2
const CONFLICT_LINE_PER_COUNT_PX = 0.5
const MAX_CONFLICT_LINE_PX = 6
const CONFLICT_BADGE_FONT_PX = 11
// Extra width of the pointed or selected conflict line.
const CONFLICT_FOCUS_EXTRA_PX = 2
const FOCUS_RING_COLOR = '#ffffff'

const KEY_SYMBOL_SIZE = 12
const KEY_SECTION_SIZE = 8

// Lists only the kinds present, so the key explains what is on screen.
const legend = computed(() => {
  const kinds = new Set(props.elements.nodes.filter(({ data }) => data.type === 'document').map(({ data }) => data.kind as DocumentKind))
  const items: { label: string; shape: SymbolShape; color: string; size: number }[] = (Object.keys(DOCUMENT_KIND_LABELS) as DocumentKind[])
    .filter((kind) => kinds.has(kind))
    .map((kind) => ({ label: DOCUMENT_KIND_LABELS[kind], shape: DOCUMENT_KIND_SHAPES[kind], color: DOCUMENT_KIND_COLORS[kind], size: KEY_SYMBOL_SIZE }))
  if (props.elements.nodes.some(({ data }) => data.type === 'section')) {
    items.push({ label: 'Section', shape: 'ellipse', color: SECTION_COLOR, size: KEY_SECTION_SIZE })
  }
  if (props.conflictLinks.some((link) => link.verdict === 'conflict')) {
    items.push({ label: 'Conflict', shape: 'octagon', color: CONFLICT_COLORS.conflict, size: KEY_SECTION_SIZE })
  }
  if (props.conflictLinks.some((link) => link.verdict === 'possible')) {
    items.push({ label: 'Possible conflict', shape: 'octagon', color: CONFLICT_COLORS.possible, size: KEY_SECTION_SIZE })
  }
  return items
})

const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches

const container = ref<HTMLDivElement>()
const canvas = ref<HTMLCanvasElement>()
let context: CanvasRenderingContext2D | null = null
let fontFamily = 'sans-serif'
let width = 0
let height = 0
let pixelRatio = 1

let model: ForceModel = { nodes: [], links: [], byId: new Map(), neighbors: new Map() }
let simulation: Simulation<ForceNode, ForceLink> | null = null
let transform: ZoomTransform = zoomIdentity
let viewTouched = false

let hovered: ForceNode | null = null
let hoveredConflictId: string | null = null
let matches: Set<string> | null = null
// What the highlight is about: a node, or a conflict line. Kept while the highlight fades out.
let focusNode: ForceNode | null = null
let focusConflict: ConflictLink | null = null
let parentOf = new Map<string, string>()
let fadeLevel = 0
let drag: { node: ForceNode; startX: number; startY: number; moved: boolean } | null = null

let frame = 0
let lastFrameTime = 0
let viewAnimation = 0

const zoomBehavior = zoom<HTMLCanvasElement, unknown>()
  .scaleExtent([MIN_ZOOM, MAX_ZOOM])
  // Presses on a node drag the node; everywhere else pans.
  .filter((event: MouseEvent | TouchEvent | WheelEvent) => {
    if (event.type === 'wheel') return true
    if ('button' in event && event.button) return false
    return !nodeAtEvent(event)
  })
  .on('zoom', (event) => {
    transform = event.transform
    if (event.sourceEvent) viewTouched = true
    requestDraw()
  })

const resizeObserver = new ResizeObserver(resize)

onMounted(() => {
  const element = canvas.value!
  context = element.getContext('2d')
  fontFamily = getComputedStyle(container.value!).fontFamily || fontFamily
  select(element).call(zoomBehavior).on('dblclick.zoom', null)
  element.addEventListener('pointerdown', onPointerDown)
  element.addEventListener('pointermove', onPointerMove)
  element.addEventListener('pointerup', onPointerUp)
  element.addEventListener('pointercancel', onPointerUp)
  element.addEventListener('pointerleave', onPointerLeave)
  element.addEventListener('click', onClick)
  resizeObserver.observe(container.value!)
  resize()
  rebuild()
})

onBeforeUnmount(() => {
  resizeObserver.disconnect()
  simulation?.stop()
  cancelAnimationFrame(frame)
  cancelAnimationFrame(viewAnimation)
  if (canvas.value) select(canvas.value).on('.zoom', null)
})

watch(() => props.elements, rebuild)
watch(() => props.query, applySearch)
watch(() => props.conflictLinks, requestDraw)
watch(
  () => props.selectedId,
  () => {
    requestDraw()
    const node = selectedNode()
    if (node) ensureVisible(node)
  },
)

// ---------- Model and simulation ----------

function rebuild() {
  const fresh = model.nodes.length === 0
  model = buildForceModel(props.elements, model.byId)
  parentOf = new Map(model.links.filter((link) => link.type === 'contains').map((link) => [link.target.id, link.source.id]))
  hovered = null
  hoveredConflictId = null
  focusNode = null
  focusConflict = null
  applySearch()
  startSimulation(fresh)
}

function startSimulation(fresh: boolean) {
  simulation?.stop()
  if (!model.nodes.length) {
    simulation = null
    requestDraw()
    return
  }
  simulation = createSimulation(model).stop()
  simulation.on('tick', requestDraw).on('end', refitIfUntouched)
  if (reducedMotion) {
    simulation.tick(SETTLE_TICKS)
  } else if (fresh) {
    simulation.tick(WARMUP_TICKS)
    simulation.restart()
  } else {
    // Data refreshed while polling: nudge new nodes into place without scrambling the rest.
    simulation.alpha(UPDATE_ALPHA).restart()
  }
  if (fresh) {
    viewTouched = false
    fit(false)
  }
  requestDraw()
}

function refitIfUntouched() {
  if (!viewTouched) fit(true)
}

function applySearch() {
  const query = props.query.trim()
  matches = query ? new Set(model.nodes.filter((node) => matchesQuery(node.data, query)).map((node) => node.id)) : null
  requestDraw()
}

// ---------- Interaction ----------

function toWorld(offsetX: number, offsetY: number): [number, number] {
  return transform.invert([offsetX, offsetY])
}

function nodeAt(offsetX: number, offsetY: number): ForceNode | null {
  if (!simulation) return null
  const [x, y] = toWorld(offsetX, offsetY)
  const slop = HIT_SLOP_PX / transform.k
  let best: ForceNode | null = null
  let bestDistance = Infinity
  for (const node of model.nodes) {
    const distance = Math.hypot(node.x! - x, node.y! - y)
    if (distance <= node.radius + slop && distance < bestDistance) {
      best = node
      bestDistance = distance
    }
  }
  return best
}

type Hit = { node: ForceNode; conflict?: never } | { conflict: ConflictLink; node?: never }

// Badges are drawn above the nodes, so they win. Conflict lines cross nodes, so nodes win over lines.
function hitAt(offsetX: number, offsetY: number): Hit | null {
  if (!simulation) return null
  const [x, y] = toWorld(offsetX, offsetY)
  const { k } = transform
  const slop = HIT_SLOP_PX / k
  const conflicts = drawnConflicts().reverse()
  const badge = conflicts.find(({ link, source, target }) => {
    const distance = Math.hypot((source.x! + target.x!) / 2 - x, (source.y! + target.y!) / 2 - y)
    return distance <= badgeRadius(link, k) + slop
  })
  if (badge) return { conflict: badge.link }
  const node = nodeAt(offsetX, offsetY)
  if (node) return { node }
  const line = conflicts.find(
    ({ link, source, target }) => distanceToSegment(x, y, source, target) <= conflictLineWidth(link, k) / 2 + slop,
  )
  return line ? { conflict: line.link } : null
}

function distanceToSegment(x: number, y: number, a: ForceNode, b: ForceNode): number {
  const dx = b.x! - a.x!
  const dy = b.y! - a.y!
  const lengthSquared = dx * dx + dy * dy
  const t = lengthSquared ? Math.min(Math.max(((x - a.x!) * dx + (y - a.y!) * dy) / lengthSquared, 0), 1) : 0
  return Math.hypot(a.x! + t * dx - x, a.y! + t * dy - y)
}

function nodeAtEvent(event: MouseEvent | TouchEvent): ForceNode | null {
  const rect = canvas.value!.getBoundingClientRect()
  const point = 'touches' in event ? event.touches[0] : event
  return point ? (hitAt(point.clientX - rect.left, point.clientY - rect.top)?.node ?? null) : null
}

function onPointerDown(event: PointerEvent) {
  if (event.button !== 0) return
  const node = hitAt(event.offsetX, event.offsetY)?.node
  if (!node) return
  drag = { node, startX: event.offsetX, startY: event.offsetY, moved: false }
  canvas.value!.setPointerCapture(event.pointerId)
  setCursor('grabbing')
}

function onPointerMove(event: PointerEvent) {
  if (drag) {
    if (!drag.moved) {
      if (Math.hypot(event.offsetX - drag.startX, event.offsetY - drag.startY) < DRAG_THRESHOLD_PX) return
      drag.moved = true
      simulation?.alphaTarget(DRAG_ALPHA_TARGET).restart()
    }
    const [x, y] = toWorld(event.offsetX, event.offsetY)
    drag.node.fx = x
    drag.node.fy = y
    if (reducedMotion) simulation?.tick()
    requestDraw()
    return
  }
  const hit = hitAt(event.offsetX, event.offsetY)
  const node = hit?.node ?? null
  const conflictId = hit?.conflict?.id ?? null
  if (node !== hovered || conflictId !== hoveredConflictId) {
    hovered = node
    hoveredConflictId = conflictId
    setCursor(hit ? 'pointer' : '')
    requestDraw()
  }
}

function onPointerUp(event: PointerEvent) {
  if (!drag) return
  const { node, moved } = drag
  drag = null
  if (canvas.value!.hasPointerCapture(event.pointerId)) canvas.value!.releasePointerCapture(event.pointerId)
  setCursor(hovered || hoveredConflictId ? 'pointer' : '')
  if (moved) {
    // Released nodes float back into the layout, as in Obsidian.
    node.fx = null
    node.fy = null
    simulation?.alphaTarget(0)
    viewTouched = true
  } else if (event.type === 'pointerup') {
    emit('select', node.id)
  }
}

function onPointerLeave() {
  if (drag || (!hovered && !hoveredConflictId)) return
  hovered = null
  hoveredConflictId = null
  setCursor('')
  requestDraw()
}

// Pans swallow their closing click (d3-zoom), so this only sees real clicks. Nodes select on pointerup.
function onClick(event: MouseEvent) {
  const hit = hitAt(event.offsetX, event.offsetY)
  if (hit?.node) return
  emit('select', hit?.conflict.id ?? null)
}

function setCursor(cursor: string) {
  if (canvas.value) canvas.value.style.cursor = cursor
}

function selectedNode(): ForceNode | null {
  return props.selectedId ? (model.byId.get(props.selectedId) ?? null) : null
}

const conflictById = (id: string | null) => (id ? (props.conflictLinks.find((link) => link.id === id) ?? null) : null)

// Selection wins over hover, and a node wins over a conflict line.
function currentTarget(): { node: ForceNode | null; conflict: ConflictLink | null } | null {
  const node = selectedNode()
  if (node) return { node, conflict: null }
  const selected = conflictById(props.selectedId)
  if (selected) return { node: null, conflict: selected }
  if (hovered) return { node: hovered, conflict: null }
  const pointed = conflictById(hoveredConflictId)
  return pointed ? { node: null, conflict: pointed } : null
}

// A conflict highlights its two files and the sections holding its directives, with the path
// from each section up to its file so the highlighted links join up.
function conflictFocusIds(link: ConflictLink): Set<string> {
  const ids = new Set([link.source, link.target])
  for (const section of link.sections) {
    for (let id: string | undefined = section; id && !ids.has(id); id = parentOf.get(id)) ids.add(id)
  }
  return ids
}

// ---------- View ----------

function resize() {
  const element = canvas.value
  if (!element || !container.value) return
  width = container.value.clientWidth
  height = container.value.clientHeight
  pixelRatio = window.devicePixelRatio || 1
  element.width = Math.round(width * pixelRatio)
  element.height = Math.round(height * pixelRatio)
  element.style.width = `${width}px`
  element.style.height = `${height}px`
  requestDraw()
}

function fit(animate = true) {
  if (!canvas.value || !model.nodes.length || !width || !height) return
  let x1 = Infinity
  let y1 = Infinity
  let x2 = -Infinity
  let y2 = -Infinity
  for (const node of model.nodes) {
    x1 = Math.min(x1, node.x! - node.radius)
    y1 = Math.min(y1, node.y! - node.radius)
    x2 = Math.max(x2, node.x! + node.radius)
    y2 = Math.max(y2, node.y! + node.radius)
  }
  const scale = Math.min((width - 2 * FIT_PADDING) / (x2 - x1 || 1), (height - 2 * FIT_PADDING) / (y2 - y1 || 1), MAX_FIT_ZOOM)
  const k = Math.max(scale, MIN_ZOOM)
  const target = zoomIdentity
    .translate(width / 2, height / 2)
    .scale(k)
    .translate(-(x1 + x2) / 2, -(y1 + y2) / 2)
  moveView(target, animate)
}

function ensureVisible(node: ForceNode) {
  const [x, y] = transform.apply([node.x!, node.y!])
  if (x >= 0 && y >= 0 && x <= width && y <= height) return
  viewTouched = true
  const target = zoomIdentity.translate(width / 2, height / 2).scale(transform.k).translate(-node.x!, -node.y!)
  moveView(target, true)
}

function moveView(target: ZoomTransform, animate: boolean) {
  const selection = select(canvas.value!)
  cancelAnimationFrame(viewAnimation)
  if (!animate || reducedMotion) {
    zoomBehavior.transform(selection, target)
    return
  }
  const from = transform
  const started = performance.now()
  const step = (now: number) => {
    const progress = Math.min((now - started) / ANIMATION_MS, 1)
    const eased = 1 - Math.pow(1 - progress, 3)
    const k = from.k + (target.k - from.k) * eased
    const x = from.x + (target.x - from.x) * eased
    const y = from.y + (target.y - from.y) * eased
    zoomBehavior.transform(selection, zoomIdentity.translate(x, y).scale(k))
    if (progress < 1) viewAnimation = requestAnimationFrame(step)
  }
  viewAnimation = requestAnimationFrame(step)
}

function zoomBy(factor: number) {
  if (!canvas.value) return
  viewTouched = true
  zoomBehavior.scaleBy(select(canvas.value), factor)
}

function relayout() {
  if (!model.nodes.length) return
  seedPositions(model.nodes, model.links, true)
  startSimulation(true)
}

defineExpose({ fit: () => fit(true), relayout, zoomBy })

// ---------- Drawing ----------

function requestDraw() {
  if (!frame) frame = requestAnimationFrame(draw)
}

// The highlight fades in and out instead of snapping.
function draw(time: number) {
  frame = 0
  const target = currentTarget()
  if (target) {
    focusNode = target.node
    focusConflict = target.conflict
  }
  const goal = target ? 1 : 0
  const elapsed = lastFrameTime ? time - lastFrameTime : 16
  const step = reducedMotion ? 1 : elapsed / FADE_MS
  fadeLevel = goal > fadeLevel ? Math.min(goal, fadeLevel + step) : Math.max(goal, fadeLevel - step)
  if (fadeLevel === 0) {
    focusNode = null
    focusConflict = null
  }
  render()
  if (fadeLevel !== goal) {
    lastFrameTime = time
    requestDraw()
  } else {
    lastFrameTime = 0
  }
}

const lerp = (from: number, to: number, amount: number) => from + (to - from) * amount

function render() {
  const ctx = context
  if (!ctx) return
  ctx.setTransform(pixelRatio, 0, 0, pixelRatio, 0, 0)
  ctx.fillStyle = CANVAS_BACKGROUND
  ctx.fillRect(0, 0, width, height)
  if (!model.nodes.length) return

  const { k } = transform
  ctx.setTransform(pixelRatio * k, 0, 0, pixelRatio * k, pixelRatio * transform.x, pixelRatio * transform.y)
  const [left, top] = toWorld(0, 0)
  const [right, bottom] = toWorld(width, height)
  const visible = (node: ForceNode, margin: number) =>
    node.x! + margin >= left && node.x! - margin <= right && node.y! + margin >= top && node.y! - margin <= bottom

  const focusIds = focusNode
    ? new Set([focusNode.id, ...(model.neighbors.get(focusNode.id) ?? [])])
    : focusConflict
      ? conflictFocusIds(focusConflict)
      : null
  // The files and sections of the focused conflict get a ring in the conflict's colour.
  const marked = focusConflict ? new Set([focusConflict.source, focusConflict.target, ...focusConflict.sections]) : null
  const nodeAlpha = (node: ForceNode) => {
    let alpha = focusIds && !focusIds.has(node.id) ? lerp(1, DIM_ALPHA, fadeLevel) : 1
    if (matches && !matches.has(node.id)) alpha = Math.min(alpha, DIM_ALPHA)
    return alpha
  }

  drawLinks(ctx, k, focusIds)
  drawNodes(ctx, k, nodeAlpha, visible, marked)
  drawConflicts(ctx, k)
  drawLabels(ctx, k, focusIds, nodeAlpha, visible)
}

interface DrawnConflict {
  link: ConflictLink
  source: ForceNode
  target: ForceNode
}

function drawnConflicts(): DrawnConflict[] {
  return props.conflictLinks.flatMap((link) => {
    const source = model.byId.get(link.source)
    const target = model.byId.get(link.target)
    return source && target ? [{ link, source, target }] : []
  })
}

const conflictLineWidth = (link: ConflictLink, k: number) =>
  Math.min(CONFLICT_LINE_PX + (link.count - 1) * CONFLICT_LINE_PER_COUNT_PX, MAX_CONFLICT_LINE_PX) / Math.max(k, 0.5)
const badgeRadius = (link: ConflictLink, k: number) => (CONFLICT_BADGE_FONT_PX / k) * (link.count > 9 ? 1.1 : 0.85)

// Conflicts go above the nodes, so they stay visible in a dense graph. Width grows with the count,
// and a badge at the midpoint shows how many conflicts the two files have.
function drawConflicts(ctx: CanvasRenderingContext2D, k: number) {
  const focusedId = focusConflict?.id
  // The focused conflict is drawn last so no other line covers it.
  const drawn = drawnConflicts().sort((a, b) => Number(a.link.id === focusedId) - Number(b.link.id === focusedId))
  if (!drawn.length) return
  const dimmed = lerp(1, DIM_ALPHA * 2, fadeLevel)
  const emphasis = ({ link, source, target }: DrawnConflict) => {
    if (focusConflict) return link.id === focusedId ? 1 : dimmed
    return !focusNode || source === focusNode || target === focusNode ? 1 : dimmed
  }
  ctx.lineCap = 'round'
  for (const item of drawn) {
    const { link, source, target } = item
    const focused = link.id === focusedId
    ctx.globalAlpha = 0.9 * emphasis(item)
    ctx.strokeStyle = CONFLICT_COLORS[link.verdict]
    ctx.lineWidth = conflictLineWidth(link, k) + (focused ? (CONFLICT_FOCUS_EXTRA_PX * fadeLevel) / Math.max(k, 0.5) : 0)
    ctx.setLineDash(link.verdict === 'possible' ? [6 / k, 4 / k] : [])
    ctx.beginPath()
    ctx.moveTo(source.x!, source.y!)
    ctx.lineTo(target.x!, target.y!)
    ctx.stroke()
  }
  ctx.setLineDash([])
  const size = CONFLICT_BADGE_FONT_PX / k
  ctx.font = `600 ${size}px ${fontFamily}`
  ctx.textAlign = 'center'
  ctx.textBaseline = 'middle'
  for (const item of drawn) {
    const { link, source, target } = item
    const x = (source.x! + target.x!) / 2
    const y = (source.y! + target.y!) / 2
    ctx.globalAlpha = emphasis(item)
    ctx.beginPath()
    ctx.arc(x, y, badgeRadius(link, k), 0, 2 * Math.PI)
    ctx.fillStyle = CONFLICT_COLORS[link.verdict]
    ctx.fill()
    if (link.id === focusedId) {
      ctx.lineWidth = 1.5 / k
      ctx.strokeStyle = FOCUS_RING_COLOR
      ctx.stroke()
    }
    ctx.fillStyle = CANVAS_BACKGROUND
    ctx.fillText(String(link.count), x, y + size * 0.05)
  }
  ctx.lineCap = 'butt'
  ctx.globalAlpha = 1
}

interface LinkStyle {
  color: string
  width: number
  dashed: boolean
  alpha: number
}

// Links are grouped by style so each group is stroked as one path.
function drawLinks(ctx: CanvasRenderingContext2D, k: number, focusIds: Set<string> | null) {
  const groups = new Map<string, { style: LinkStyle; links: ForceLink[] }>()
  for (const link of model.links) {
    // A conflict highlights the links inside its focus set: each conflicting section's path to its file.
    const touchesFocus = focusNode
      ? link.source === focusNode || link.target === focusNode
      : !!focusIds?.has(link.source.id) && focusIds.has(link.target.id)
    let alpha = focusIds && !touchesFocus ? lerp(1, DIM_ALPHA, fadeLevel) : 1
    if (matches && !matches.has(link.source.id) && !matches.has(link.target.id)) alpha = Math.min(alpha, DIM_ALPHA)
    const style: LinkStyle = {
      color: touchesFocus ? STRUCTURE_ACCENT : link.color,
      width: touchesFocus ? 1.6 : link.dashed ? 1.2 : link.type === 'contains' ? 0.8 : 1.2,
      dashed: link.dashed,
      alpha: touchesFocus ? Math.max(fadeLevel, 0.6) : alpha,
    }
    const key = `${style.color}|${style.width}|${style.dashed}|${style.alpha.toFixed(2)}`
    const group = groups.get(key) ?? { style, links: [] }
    group.links.push(link)
    groups.set(key, group)
  }

  const arrow = ARROW_PX / Math.max(k, 0.5)
  for (const { style, links } of groups.values()) {
    ctx.globalAlpha = style.alpha
    ctx.strokeStyle = style.color
    ctx.fillStyle = style.color
    ctx.lineWidth = Math.max(style.width, MIN_LINE_PX / k)
    ctx.setLineDash(style.dashed ? [5 / k, 3 / k] : [])
    ctx.beginPath()
    const heads: [number, number, number, number][] = []
    for (const link of links) {
      const { source, target } = link
      const dx = target.x! - source.x!
      const dy = target.y! - source.y!
      const length = Math.hypot(dx, dy) || 1
      const ux = dx / length
      const uy = dy / length
      const tipX = target.x! - ux * (target.radius + 1)
      const tipY = target.y! - uy * (target.radius + 1)
      ctx.moveTo(source.x!, source.y!)
      if (link.arrow && length > target.radius + arrow) {
        ctx.lineTo(tipX - ux * arrow, tipY - uy * arrow)
        heads.push([tipX, tipY, ux, uy])
      } else {
        ctx.lineTo(target.x!, target.y!)
      }
    }
    ctx.stroke()
    if (heads.length) {
      ctx.setLineDash([])
      ctx.beginPath()
      for (const [x, y, ux, uy] of heads) {
        ctx.moveTo(x, y)
        ctx.lineTo(x - ux * arrow - uy * arrow * 0.5, y - uy * arrow + ux * arrow * 0.5)
        ctx.lineTo(x - ux * arrow + uy * arrow * 0.5, y - uy * arrow - ux * arrow * 0.5)
        ctx.closePath()
      }
      ctx.fill()
    }
  }
  ctx.setLineDash([])
  ctx.globalAlpha = 1
}

function drawNodes(
  ctx: CanvasRenderingContext2D,
  k: number,
  nodeAlpha: (node: ForceNode) => number,
  visible: (node: ForceNode, margin: number) => boolean,
  marked: Set<string> | null,
) {
  for (const node of model.nodes) {
    if (!visible(node, node.radius) || node === focusNode) continue
    ctx.globalAlpha = nodeAlpha(node)
    tracePath(ctx, node, node.radius)
    ctx.fillStyle = node.color
    ctx.fill()
    const matched = matches?.has(node.id)
    if (marked?.has(node.id) && focusConflict) {
      ctx.lineWidth = Math.max(2, 2 / k) * fadeLevel
      ctx.strokeStyle = CONFLICT_COLORS[focusConflict.verdict]
      ctx.stroke()
    } else if (node.hasError || matched) {
      ctx.lineWidth = Math.max(1.5, 1.5 / k)
      ctx.strokeStyle = node.hasError ? ERROR_COLOR : STRUCTURE_ACCENT
      ctx.stroke()
    }
  }
  // The focused node is drawn last, glowing in the accent colour.
  if (focusNode) {
    ctx.globalAlpha = 1
    ctx.shadowColor = STRUCTURE_ACCENT
    ctx.shadowBlur = 16 * fadeLevel * pixelRatio
    tracePath(ctx, focusNode, focusNode.radius * lerp(1, 1.25, fadeLevel))
    ctx.fillStyle = fadeLevel > 0.5 ? STRUCTURE_ACCENT : focusNode.color
    ctx.fill()
    ctx.shadowBlur = 0
    if (focusNode.hasError) {
      ctx.lineWidth = Math.max(1.5, 1.5 / k)
      ctx.strokeStyle = ERROR_COLOR
      ctx.stroke()
    }
  }
  ctx.globalAlpha = 1
}

// Draws the node's kind shape (sections are circles) as the current path.
function tracePath(ctx: CanvasRenderingContext2D, node: ForceNode, radius: number) {
  const x = node.x!
  const y = node.y!
  ctx.beginPath()
  if (node.shape === 'ellipse') {
    ctx.arc(x, y, radius, 0, 2 * Math.PI)
  } else if (node.shape === 'round-rectangle') {
    const halfHeight = radius * ROUND_RECTANGLE.halfHeight
    ctx.roundRect(x - radius, y - halfHeight, 2 * radius, 2 * halfHeight, radius * ROUND_RECTANGLE.corner)
  } else {
    SYMBOL_POLYGONS[node.shape].forEach(([px, py], index) => {
      if (index === 0) ctx.moveTo(x + px * radius, y + py * radius)
      else ctx.lineTo(x + px * radius, y + py * radius)
    })
    ctx.closePath()
  }
}

function drawLabels(
  ctx: CanvasRenderingContext2D,
  k: number,
  focusIds: Set<string> | null,
  nodeAlpha: (node: ForceNode) => number,
  visible: (node: ForceNode, margin: number) => boolean,
) {
  ctx.textAlign = 'center'
  ctx.textBaseline = 'top'
  ctx.lineJoin = 'round'
  ctx.strokeStyle = CANVAS_BACKGROUND
  // The pointed node's label goes last so a neighbour's label never covers it.
  const ordered = focusNode ? [...model.nodes.filter((node) => node !== focusNode), focusNode] : model.nodes
  for (const node of ordered) {
    const rendered = node.fontSize * k
    const zoomAlpha = Math.min(Math.max((rendered - LABEL_FADE_START_PX) / (LABEL_FADE_END_PX - LABEL_FADE_START_PX), 0), 1)
    const highlighted = focusIds?.has(node.id) ? fadeLevel : 0
    const forced = Math.max(highlighted, matches?.has(node.id) ? 1 : 0)
    // Section labels would crowd the canvas, so they appear only for the pointed node, its neighbours and search hits.
    const alpha = (node.isDocument ? Math.max(zoomAlpha, forced) : forced) * nodeAlpha(node)
    if (alpha < 0.02 || !visible(node, 200 / k)) continue
    const size = Math.min(Math.max(node.fontSize, forced > 0 ? MIN_HIGHLIGHT_LABEL_PX / k : 0), MAX_LABEL_PX / k)
    const full = node === focusNode || forced > 0
    const text = !full && node.label.length > MAX_LABEL_CHARS ? `${node.label.slice(0, MAX_LABEL_CHARS - 1)}…` : node.label
    ctx.globalAlpha = alpha
    ctx.font = `${node.isDocument ? 600 : 400} ${size}px ${fontFamily}`
    ctx.lineWidth = size * 0.3
    const y = node.y! + node.radius + size * 0.3
    ctx.strokeText(text, node.x!, y)
    ctx.fillStyle = node === focusNode && fadeLevel > 0.5 ? '#ffffff' : node.isDocument ? '#e3eaf1' : STRUCTURE_LABEL_COLOR
    ctx.fillText(text, node.x!, y)
  }
  ctx.globalAlpha = 1
}
</script>

<style scoped>
.structure-graph {
  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;
  background: v-bind(CANVAS_BACKGROUND);
}
.structure-graph canvas {
  display: block;
  touch-action: none;
}
.key {
  position: absolute;
  left: 12px;
  bottom: 12px;
  display: flex;
  gap: 14px;
  margin: 0;
  padding: 6px 10px;
  list-style: none;
  border-radius: 6px;
  background: rgba(27, 36, 45, 0.85);
  color: #c2cfdb;
  pointer-events: none;
}
.key li {
  display: flex;
  align-items: center;
  gap: 6px;
}
</style>
