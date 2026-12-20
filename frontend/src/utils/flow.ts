import { FLOW_BOX, FLOW_FILE_FONT } from '@/lib/graphStyle'
import type { GraphElement, GraphElements } from '@/types/api'
import type { ConflictLink } from '@/utils/conflicts'
import type { NodeData, OutlineGroup } from '@/utils/graph'

// Edge labels show the start of the sentence; the side panel shows all of it.
const MAX_LABEL_LENGTH = 60
// Every file box has the same size; its name wraps onto at most two lines inside it.
const FALLBACK_CHAR_WIDTH_PX = 7.5
const MAX_NAME_LINES = 2
// Names break after these characters, so SHARED_CONFIG wraps as "SHARED_" + "CONFIG".
const NAME_BREAK = /(?<=[_\-./])/
let measureContext: CanvasRenderingContext2D | null | undefined

function textWidth(text: string): number {
  if (measureContext === undefined) measureContext = document.createElement('canvas').getContext('2d')
  if (!measureContext) return text.length * FALLBACK_CHAR_WIDTH_PX
  measureContext.font = `${FLOW_FILE_FONT.weight} ${FLOW_FILE_FONT.size}px ${FLOW_FILE_FONT.family}`
  return measureContext.measureText(text).width
}

export interface FlowStats {
  files: number
  references: number
  entries: number
  isolated: number
}

// 'external' points at a file that is not in the project, drawn as a placeholder box.
export const isReference = (data: NodeData) => data.type === 'link' || data.type === 'mention' || data.type === 'external'
export const isExternal = (data: NodeData) => data.type === 'external'

function shorten(text: string): string {
  return text.length > MAX_LABEL_LENGTH ? `${text.slice(0, MAX_LABEL_LENGTH - 1).trimEnd()}…` : text
}

/** The label drawn on a reference: its step number, then the start of its sentence. */
export function referenceLabel(data: NodeData): string {
  const text = shorten(String(data.text ?? ''))
  return data.step ? `${data.step}. ${text}` : text
}

function conflictLabel(link: ConflictLink): string {
  if (link.count > 1) return `${link.count} conflicts`
  return link.verdict === 'conflict' ? 'conflict' : 'possible conflict'
}

const SKILL_FILE_NAME = 'SKILL.md'
const MARKDOWN_EXTENSION = /\.md$/i
// Agent runtimes load these first, so the flow starts at the first one present.
const CONVENTIONAL_STARTS = ['soul.md', 'agents.md']

/** What the flow canvas shows, measured from its start file. */
export interface FlowSummary {
  start: NodeData | null
  /** Steps after the start; 0 when the start refers to nothing. */
  depth: number
  ends: number
  /** References from reached files that the canvas leaves out. */
  notDrawn: number
  /** Connected files the start never reaches. */
  unreached: number
  /** Files the flow refers to that are not in the project, such as skills copied in at deploy time. */
  external: number
}

/** The flow canvas, the conflict lines drawn on it, and its summary. */
export interface FlowView {
  elements: GraphElements
  conflictLinks: ConflictLink[]
  summary: FlowSummary
}

/**
 * A file's name on the canvas: its base name without ".md". A skill is named by its folder, as
 * agents refer to it. The box's shape says which kind of file it is; the full path is in its details.
 */
export function flowFileName(path: string): string {
  const parts = path.split('/')
  const base = parts.at(-1)!
  const name = base === SKILL_FILE_NAME && parts.length > 1 ? parts.at(-2)! : base
  return name.replace(MARKDOWN_EXTENSION, '')
}

/** Wraps a name to the box width at its natural breaks, ending with an ellipsis if it does not fit. */
export function wrapName(name: string, maxWidth: number): string {
  const lines: string[] = []
  let current = ''
  for (const piece of name.split(NAME_BREAK)) {
    if (current && textWidth(current + piece) > maxWidth) {
      lines.push(current)
      current = piece
    } else {
      current += piece
    }
  }
  lines.push(current)
  if (lines.length <= MAX_NAME_LINES) return lines.join('\n')
  let last = lines.slice(MAX_NAME_LINES - 1).join('')
  while (last.length > 1 && textWidth(`${last}…`) > maxWidth) last = last.slice(0, -1)
  return [...lines.slice(0, MAX_NAME_LINES - 1), `${last}…`].join('\n')
}
const connectedFiles = (elements: GraphElements) =>
  elements.nodes.filter((node) => node.data.type === 'document' && !node.data.isolated).map((node) => node.data)

/** Every file with a reference, in name order: the files the flow can start from. */
export function flowStartOptions(elements: GraphElements): NodeData[] {
  return connectedFiles(elements).sort((a, b) => String(a.label).localeCompare(String(b.label)))
}

/** Each file's references in the order they appear in it. */
function outgoing(elements: GraphElements): Map<string, string[]> {
  const targets = new Map<string, NodeData[]>()
  elements.edges
    .filter((edge) => isReference(edge.data))
    .forEach(({ data }) => targets.set(String(data.source), [...(targets.get(String(data.source)) ?? []), data]))
  return new Map(
    [...targets].map(([source, edges]) => [
      source,
      edges.sort((a, b) => Number(a.line) - Number(b.line)).map((edge) => String(edge.target)),
    ]),
  )
}

interface Steps {
  /** Each reached file and the first step that reaches it. */
  step: Map<string, number>
  /** The file that first reaches each one, except the start. */
  parent: Map<string, string>
}

/** Breadth-first steps from start, following each file's references in source order. */
function stepsFrom(start: string, targets: Map<string, string[]>): Steps {
  const step = new Map([[start, 0]])
  const parent = new Map<string, string>()
  const queue = [start]
  while (queue.length) {
    const current = queue.shift()!
    for (const next of targets.get(current) ?? []) {
      if (step.has(next)) continue
      step.set(next, step.get(current)! + 1)
      parent.set(next, current)
      queue.push(next)
    }
  }
  return { step, parent }
}

/**
 * The file the flow starts from: SOUL.md or AGENTS.md at the project root when present, otherwise
 * the entry point (or, without one, the file) that reaches the most files.
 */
export function defaultFlowStart(elements: GraphElements): string | null {
  const files = connectedFiles(elements)
  for (const name of CONVENTIONAL_STARTS) {
    const match = files.find((file) => String(file.label).toLowerCase() === name)
    if (match) return match.id
  }
  const entries = files.filter((file) => file.entry)
  const candidates = entries.length ? entries : files
  const targets = outgoing(elements)
  let best: { id: string; reach: number } | null = null
  for (const file of candidates) {
    const reach = stepsFrom(file.id, targets).step.size
    if (!best || reach > best.reach) best = { id: file.id, reach }
  }
  return best?.id ?? null
}

/**
 * Lays the references out as a flow from one start file. Every file the start reaches sits at the
 * first step that reaches it. By default each file is drawn once, under the first file that reaches
 * it, so the canvas is a tree from the start to its ends; allPaths also draws every other reference
 * that moves one step forward. References back to the same or an earlier step make loops. What is
 * not drawn is counted, and stays listed in each file's details.
 */
export function buildFlowView(
  elements: GraphElements,
  conflictLinks: ConflictLink[],
  startId: string | null,
  allPaths = false,
): FlowView {
  const files = new Map(connectedFiles(elements).map((file) => [file.id, file]))
  const start = startId ? (files.get(startId) ?? null) : null
  const { step: steps, parent } = start
    ? stepsFrom(start.id, outgoing(elements))
    : { step: new Map<string, number>(), parent: new Map<string, string>() }
  const references = elements.edges.filter((edge) => isReference(edge.data))
  const reached = (id: unknown) => steps.has(String(id))
  const forward = references.filter(
    ({ data }) => reached(data.source) && steps.get(String(data.target)) === steps.get(String(data.source))! + 1,
  )
  const drawn = allPaths ? forward : forward.filter(({ data }) => parent.get(String(data.target)) === data.source)
  // An end refers to nothing further, whichever file the canvas draws a reference under.
  const continues = new Set(forward.map(({ data }) => String(data.source)))
  const nodes = elements.nodes
    .filter((node) => reached(node.data.id))
    .map((node): GraphElement => {
      const room = node.data.kind === 'skill' ? FLOW_BOX.skillTextWidth : FLOW_BOX.textWidth
      const display = wrapName(flowFileName(String(node.data.label)), room)
      // A placeholder is a leaf because its file was never read, not because the flow ends there.
      const role = isExternal(node.data)
        ? 'external'
        : node.data.id === start?.id
          ? 'start'
          : continues.has(node.data.id)
            ? ''
            : 'end'
      return {
        ...node,
        data: { ...node.data, display, flow_step: steps.get(node.data.id) },
        classes: ['flow-file', String(node.data.kind), role].filter(Boolean).join(' '),
      }
    })
  const edges = drawn.map(({ data, classes }) => ({
    data: { ...data, display: referenceLabel(data) },
    classes: `${classes ?? data.type} flow`,
  }))
  // Conflicts and the graph load separately, so a conflict can arrive before its files.
  const drawnConflicts = conflictLinks.filter((link) => reached(link.source) && reached(link.target))
  const conflicts = drawnConflicts.map((link) => ({
    data: { id: link.id, source: link.source, target: link.target, type: 'conflict', verdict: link.verdict, display: conflictLabel(link) },
    classes: `conflict files ${link.verdict}`,
  }))
  return {
    elements: { nodes, edges: [...edges, ...conflicts] },
    conflictLinks: drawnConflicts,
    summary: {
      start,
      depth: Math.max(0, ...steps.values()),
      ends: nodes.filter((node) => node.classes?.split(' ').includes('end')).length,
      notDrawn: references.filter(({ data }) => reached(data.source)).length - drawn.length,
      unreached: [...files.keys()].filter((id) => !steps.has(id)).length,
      external: nodes.filter((node) => isExternal(node.data)).length,
    },
  }
}

export function flowStats(elements: GraphElements): FlowStats {
  const documents = elements.nodes.filter((node) => node.data.type === 'document')
  return {
    files: documents.length,
    references: elements.edges.filter((edge) => isReference(edge.data)).length,
    entries: documents.filter((node) => node.data.entry).length,
    isolated: documents.filter((node) => node.data.isolated).length,
  }
}

/** Every file with the references it makes, in source order. A reference item selects its target file. */
export function buildReferenceOutline(elements: GraphElements): OutlineGroup[] {
  const documents = new Map(
    elements.nodes.filter((node) => node.data.type === 'document').map((node) => [node.data.id, node.data]),
  )
  // Targets include placeholders for files that are not in the project.
  const targets = new Map(elements.nodes.map((node) => [node.data.id, node.data]))
  const items = new Map<string, NodeData[]>([...documents.keys()].map((id) => [id, []]))
  elements.edges
    .filter((edge) => isReference(edge.data))
    .forEach(({ data }) => {
      const target = targets.get(String(data.target))
      items.get(String(data.source))?.push({
        id: data.id,
        type: 'reference',
        label: String(target?.label ?? data.target),
        target: data.target,
        kind: target?.kind,
        line_start: data.line,
        quote: data.text,
        step: data.step,
      })
    })
  return [...documents.values()]
    .map((document) => ({
      document,
      items: (items.get(document.id) ?? []).sort((a, b) => Number(a.line_start) - Number(b.line_start)),
    }))
    .sort((a, b) => String(a.document.label).localeCompare(String(b.document.label)))
}
