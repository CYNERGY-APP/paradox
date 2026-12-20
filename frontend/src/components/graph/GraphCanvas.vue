<template>
  <div ref="container" class="graph-canvas" role="img" :aria-label="description" />
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { Core, EdgeSingular, ElementDefinition, NodeSingular } from 'cytoscape'
import cytoscape, { layoutExcludes, layoutFor, minFitZoom, type CanvasLayout } from '@/lib/cytoscape'
import { CANVAS_BACKGROUND, graphStyle } from '@/lib/graphStyle'
import { displayLabel, matchesQuery } from '@/utils/graph'
import type { GraphElements } from '@/types/api'

const props = defineProps<{
  elements: GraphElements
  layout: CanvasLayout
  query: string
  selectedId: string | null
  description: string
}>()

const emit = defineEmits<{ select: [id: string | null] }>()

const MIN_ZOOM = 0.05
const MAX_ZOOM = 3
const FIT_PADDING = 40
const CENTER_DURATION_MS = 250

const container = ref<HTMLDivElement>()
let cy: Core | null = null
// Cytoscape caches its container size; toolbars and panels change it after mount.
const resizeObserver = new ResizeObserver(() => cy?.resize())

onMounted(() => {
  cy = cytoscape({
    container: container.value,
    style: graphStyle,
    minZoom: MIN_ZOOM,
    maxZoom: MAX_ZOOM,
    autounselectify: true,
    boxSelectionEnabled: false,
  })
  cy.on('tap', 'node', (event) => emit('select', (event.target as NodeSingular).id()))
  // Hovering a line shows what it stands for; only the flow view styles it.
  cy.on('mouseover', 'edge', (event) => (event.target as EdgeSingular).addClass('hovered'))
  cy.on('mouseout', 'edge', (event) => (event.target as EdgeSingular).removeClass('hovered'))
  // A conflict line between two files opens the conflicts it stands for.
  cy.on('tap', 'edge.conflict.files', (event) => emit('select', (event.target as EdgeSingular).id()))
  cy.on('tap', (event) => {
    if (event.target === cy) emit('select', null)
  })
  resizeObserver.observe(container.value!)
  render()
})

onBeforeUnmount(() => {
  resizeObserver.disconnect()
  cy?.destroy()
})

watch(() => [props.elements, props.layout], render)
watch(() => props.query, applySearch)
watch(() => props.selectedId, () => applyFocus(true))

function toDefinitions(elements: GraphElements): ElementDefinition[] {
  return [
    ...elements.nodes.map((node) => ({
      group: 'nodes' as const,
      data: { ...node.data, display: node.data.display ?? displayLabel(node.data) },
      classes: node.classes,
    })),
    ...elements.edges.map((edge) => ({ group: 'edges' as const, data: edge.data, classes: edge.classes })),
  ]
}

function render() {
  if (!cy) return
  cy.batch(() => {
    cy!.elements().remove()
    cy!.add(toDefinitions(props.elements))
  })
  applySearch()
  runLayout()
  applyFocus(false)
}

function runLayout() {
  if (!cy || cy.elements().empty()) return
  const excluded = layoutExcludes(props.layout)
  const laidOut = excluded ? cy.elements().not(excluded) : cy.elements()
  laidOut.layout(layoutFor(props.layout)).run()
  fit()
}

function fit() {
  if (!cy) return
  cy.fit(undefined, FIT_PADDING)
  // Keeps labels readable when fitting a large graph; the rest is reachable by panning.
  const floor = minFitZoom(props.layout)
  if (cy.zoom() < floor) {
    // Too large to read when fully fitted: zoom to a readable level, centred on the selection
    // when there is one; a flow opens at its start, on the left edge; anything else at the top left.
    cy.zoom(floor)
    const selected = props.selectedId ? cy.getElementById(props.selectedId) : null
    if (selected?.nonempty()) {
      cy.center(selected)
      return
    }
    const start = cy.nodes('.start')
    if (start.nonempty()) {
      const box = start.boundingBox({})
      cy.pan({ x: FIT_PADDING - box.x1 * floor, y: cy.height() / 2 - ((box.y1 + box.y2) / 2) * floor })
      return
    }
    const box = cy.elements().boundingBox({})
    cy.pan({ x: FIT_PADDING - box.x1 * floor, y: FIT_PADDING - box.y1 * floor })
  }
}

function applySearch() {
  if (!cy) return
  const query = props.query.trim()
  cy.batch(() => {
    cy!.elements().removeClass('dimmed match')
    if (!query) return
    const matches = cy!.nodes().filter((node) => matchesQuery(node.data(), query))
    cy!.elements().addClass('dimmed')
    matches.removeClass('dimmed').addClass('match')
    matches.ancestors().removeClass('dimmed')
    matches.connectedEdges().removeClass('dimmed')
  })
}

// Fades everything outside the selected node's direct connections.
function applyFocus(center: boolean) {
  if (!cy) return
  cy.batch(() => cy!.elements().removeClass('faded focused focus-edge'))
  const node = props.selectedId ? cy.getElementById(props.selectedId) : null
  if (!node || node.empty() || !node.isNode()) return
  const edges = node.connectedEdges()
  const neighbors = edges.connectedNodes()
  const keep = node.union(edges).union(neighbors).union(neighbors.ancestors()).union(node.ancestors()).union(node.descendants())
  cy.batch(() => {
    cy!.elements().not(keep).addClass('faded')
    node.addClass('focused')
    edges.addClass('focus-edge')
  })
  if (center) ensureVisible(node as NodeSingular)
}

function ensureVisible(node: NodeSingular) {
  if (!cy) return
  const box = node.renderedBoundingBox({})
  const outside = box.x1 < 0 || box.y1 < 0 || box.x2 > cy.width() || box.y2 > cy.height()
  if (!outside) return
  const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  cy.animate({ center: { eles: node } }, { duration: reduceMotion ? 0 : CENTER_DURATION_MS })
}

function zoomBy(factor: number) {
  if (!cy) return
  const level = Math.min(Math.max(cy.zoom() * factor, MIN_ZOOM), MAX_ZOOM)
  cy.zoom({ level, renderedPosition: { x: cy.width() / 2, y: cy.height() / 2 } })
}

defineExpose({ fit, relayout: runLayout, zoomBy })
</script>

<style scoped>
.graph-canvas {
  width: 100%;
  height: 100%;
  background: v-bind(CANVAS_BACKGROUND);
}
</style>
