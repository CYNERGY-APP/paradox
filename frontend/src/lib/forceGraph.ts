import {
  forceCollide,
  forceManyBody,
  forceSimulation,
  forceX,
  forceY,
  type Simulation,
  type SimulationLinkDatum,
  type SimulationNodeDatum,
} from 'd3-force'
import {
  CONTAINS_EDGE_COLOR,
  DOCUMENT_KIND_COLORS,
  DOCUMENT_KIND_SHAPES,
  SECTION_COLOR,
  STRUCTURE_EDGE_COLOR,
  type SymbolShape,
} from '@/lib/graphStyle'
import { displayLabel, type NodeData } from '@/utils/graph'
import type { DocumentKind, GraphElements } from '@/types/api'

export interface ForceNode extends SimulationNodeDatum {
  id: string
  data: NodeData
  label: string
  isDocument: boolean
  hasError: boolean
  color: string
  shape: SymbolShape
  radius: number
  fontSize: number
}

export interface ForceLink extends SimulationLinkDatum<ForceNode> {
  source: ForceNode
  target: ForceNode
  type: string
  color: string
  dashed: boolean
  arrow: boolean
}

export interface ForceModel {
  nodes: ForceNode[]
  links: ForceLink[]
  byId: Map<string, ForceNode>
  neighbors: Map<string, Set<string>>
}

const CONTAINS = 'contains'
// Section count at which a file reaches its largest dot and label.
const DOCUMENT_WEIGHT_MAX = 80
const DOCUMENT_RADIUS = { min: 6, max: 18 }
const SECTION_RADIUS = { min: 2.5, max: 6 }
const SECTION_DEGREE_MAX = 12
const DOCUMENT_FONT = { min: 11, max: 24 }
const SECTION_FONT_SIZE = 8
// New nodes start near their parent so the first frames already show clusters.
const SEED_SPREAD = 30
// Share of a section link's correction applied to the child, so a file's tree follows it when dragged.
const CHILD_SHARE = 0.85
const MENTION_SHARE = 0.5
const CONTAINS_STRENGTH = 0.9
const MENTION_STRENGTH = 0.04
const MENTION_DISTANCE = 140
const CONTAINS_GAP = 14

const scale = (value: number, max: number, range: { min: number; max: number }) =>
  range.min + (range.max - range.min) * Math.min(Math.sqrt(value / max), 1)

/** Turns structure-view elements into simulation nodes and links, keeping existing positions. */
export function buildForceModel(elements: GraphElements, previous?: Map<string, ForceNode>): ForceModel {
  const degree = new Map<string, number>()
  const sections = new Map<string, number>()
  const parentOf = new Map<string, string>()
  for (const { data } of elements.edges) {
    const source = String(data.source)
    const target = String(data.target)
    degree.set(source, (degree.get(source) ?? 0) + 1)
    degree.set(target, (degree.get(target) ?? 0) + 1)
    if (data.type === CONTAINS) parentOf.set(target, source)
  }
  // A file counts every section beneath it, so big files outweigh their busiest heading.
  const documentOf = (id: string): string => {
    let current = id
    while (parentOf.has(current)) current = parentOf.get(current)!
    return current
  }
  for (const id of parentOf.keys()) {
    const root = documentOf(id)
    sections.set(root, (sections.get(root) ?? 0) + 1)
  }

  const nodes = elements.nodes.map(({ data }): ForceNode => {
    const isDocument = data.type === 'document'
    const weight = isDocument ? (sections.get(data.id) ?? 0) + (degree.get(data.id) ?? 0) : (degree.get(data.id) ?? 0)
    const kept = previous?.get(data.id)
    const kind = (data.kind as DocumentKind) in DOCUMENT_KIND_COLORS ? (data.kind as DocumentKind) : 'other'
    return {
      id: data.id,
      data,
      label: String(data.display ?? displayLabel(data)),
      isDocument,
      hasError: !isDocument && Boolean(data.error),
      color: isDocument ? DOCUMENT_KIND_COLORS[kind] : SECTION_COLOR,
      shape: isDocument ? DOCUMENT_KIND_SHAPES[kind] : 'ellipse',
      radius: isDocument ? scale(weight, DOCUMENT_WEIGHT_MAX, DOCUMENT_RADIUS) : scale(weight, SECTION_DEGREE_MAX, SECTION_RADIUS),
      fontSize: isDocument ? scale(weight, DOCUMENT_WEIGHT_MAX, DOCUMENT_FONT) : SECTION_FONT_SIZE,
      x: kept?.x,
      y: kept?.y,
      vx: kept?.vx,
      vy: kept?.vy,
    }
  })
  const byId = new Map(nodes.map((node) => [node.id, node]))

  const links = elements.edges.flatMap(({ data }): ForceLink[] => {
    const source = byId.get(String(data.source))
    const target = byId.get(String(data.target))
    if (!source || !target) return []
    const contains = data.type === CONTAINS
    return [
      {
        source,
        target,
        type: data.type,
        color: contains ? CONTAINS_EDGE_COLOR : STRUCTURE_EDGE_COLOR,
        dashed: data.type === 'mention',
        arrow: !contains,
      },
    ]
  })

  const neighbors = new Map(nodes.map((node) => [node.id, new Set<string>()]))
  for (const link of links) {
    neighbors.get(link.source.id)!.add(link.target.id)
    neighbors.get(link.target.id)!.add(link.source.id)
  }

  seedPositions(nodes, links)
  return { nodes, links, byId, neighbors }
}

/** Places files on a ring and new sections beside their parent, so the simulation starts close to its result. */
export function seedPositions(nodes: ForceNode[], links: ForceLink[], reset = false) {
  const documents = nodes.filter((node) => node.isDocument)
  const ring = Math.sqrt(nodes.length) * 25
  documents.forEach((node, index) => {
    if (!reset && node.x !== undefined) return
    const angle = (2 * Math.PI * index) / Math.max(documents.length, 1)
    node.x = Math.cos(angle) * ring
    node.y = Math.sin(angle) * ring
  })
  const parent = new Map(links.filter((link) => link.type === CONTAINS).map((link) => [link.target.id, link.source]))
  // Parents come before children in source order, so one pass places every level.
  for (const node of nodes) {
    if (node.isDocument || (!reset && node.x !== undefined)) continue
    const origin = parent.get(node.id)
    node.x = (origin?.x ?? 0) + (Math.random() - 0.5) * SEED_SPREAD
    node.y = (origin?.y ?? 0) + (Math.random() - 0.5) * SEED_SPREAD
  }
  if (reset) nodes.forEach((node) => Object.assign(node, { vx: 0, vy: 0, fx: null, fy: null }))
}

/**
 * Obsidian-like forces: sections hang tightly off their file, files push each other apart,
 * mentions gently pull files together, and a weak centre force keeps islands in view.
 */
export function createSimulation(model: ForceModel): Simulation<ForceNode, ForceLink> {
  return forceSimulation<ForceNode, ForceLink>(model.nodes)
    .force('link', hierarchicalLinkForce(model.links))
    .force(
      'charge',
      forceManyBody<ForceNode>()
        .strength((node) => (node.isDocument ? -260 : -22))
        .distanceMax(500)
        .theta(0.9),
    )
    .force('collide', forceCollide<ForceNode>((node) => node.radius + 2).iterations(1))
    .force('x', forceX<ForceNode>(0).strength(0.03))
    .force('y', forceY<ForceNode>(0).strength(0.03))
    .alphaDecay(0.03)
    .velocityDecay(0.35)
}

/**
 * Spring force like d3's forceLink, except section links move the child more than the parent.
 * d3 splits the pull by degree, which turns a heading with many subsections into an anchor
 * that a dragged file cannot move; here the tree hangs off its file instead.
 */
function hierarchicalLinkForce(links: ForceLink[]) {
  const force = (alpha: number) => {
    for (const link of links) {
      const { source, target } = link
      const contains = link.type === CONTAINS
      const distance = contains ? CONTAINS_GAP + source.radius + target.radius : MENTION_DISTANCE
      let dx = target.x! + target.vx! - source.x! - source.vx!
      let dy = target.y! + target.vy! - source.y! - source.vy!
      // Overlapping nodes get a tiny random nudge so they can separate.
      if (!dx && !dy) dx = (Math.random() - 0.5) * 1e-6
      const length = Math.hypot(dx, dy)
      const pull = ((length - distance) / length) * alpha * (contains ? CONTAINS_STRENGTH : MENTION_STRENGTH)
      dx *= pull
      dy *= pull
      const childShare = contains ? CHILD_SHARE : MENTION_SHARE
      target.vx! -= dx * childShare
      target.vy! -= dy * childShare
      source.vx! += dx * (1 - childShare)
      source.vy! += dy * (1 - childShare)
    }
  }
  return force
}
