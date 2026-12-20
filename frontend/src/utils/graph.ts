import type { Directive, GraphElement, GraphElements, Modality } from '@/types/api'
import { MODALITIES } from '@/types/api'

export type NodeData = GraphElement['data']

export interface NodeLink {
  id: string
  title: string
  subtitle: string
}

export interface LinkGroup {
  heading: string
  empty: string
  items: NodeLink[]
}

export interface OutlineGroup {
  document: NodeData
  items: NodeData[]
}

const TERM_PREFIX = 'term:'

const RELATION_LABELS: Record<string, string> = {
  performs: 'action',
  when: 'condition',
  unless: 'exception',
  link: 'links to',
  mention: 'mentions',
  external: 'refers to, not in this project',
}

// Edges between files, including references to files that are not in the project.
const FILE_REFERENCE_TYPES = ['link', 'mention', 'external']
const REVERSE_RELATION_LABELS: Record<string, string> = {
  link: 'linked from',
  mention: 'mentioned by',
  external: 'referred to by',
}

export const isTermType = (type: string) => type === 'action' || type === 'predicate'

export function humanize(identifier: string): string {
  return identifier.replace(/_/g, ' ')
}

/** Paths and headings are shown as written; extracted identifiers are made readable. */
export function displayLabel(node: NodeData): string {
  const label = String(node.label ?? '')
  return ['document', 'section', 'reference', 'external'].includes(node.type) ? label : humanize(label)
}

export function sourceLocation(node: NodeData): string {
  const line = node.line_start ?? '?'
  return node.document_path ? `${node.document_path}:${line}` : `line ${line}`
}

export interface DirectiveGraphOptions {
  hiddenModalities: Modality[]
  showAllTerms: boolean
}

export interface ConnectionStats {
  sharedTerms: number
  crossFileTerms: number
  connectedDirectives: number
  totalDirectives: number
}

export interface FileFocus {
  elements: GraphElements
  shown: number
  unconnected: number
}

type EdgeData = GraphElement['data']

export const MIN_SHARED_USERS = 2

export function visibleDirectives(elements: GraphElements, hidden: Modality[]): Map<string, NodeData> {
  const hiddenSet = new Set(hidden)
  return new Map(
    elements.nodes
      .filter(({ data }) => data.type === 'directive' && !hiddenSet.has(data.modality as Modality))
      .map(({ data }) => [data.id, data]),
  )
}

/** Maps each term to the visible directives that reference it. */
export function termUsers(elements: GraphElements, directives: Map<string, NodeData>): Map<string, Set<string>> {
  const users = new Map<string, Set<string>>()
  for (const { data } of elements.edges) {
    const target = String(data.target)
    const source = String(data.source)
    if (!target.startsWith(TERM_PREFIX) || !directives.has(source)) continue
    users.set(target, (users.get(target) ?? new Set()).add(source))
  }
  return users
}

export const documentOf = (directive: NodeData) => `doc:${directive.document_id}`

/** The database ID inside a `doc:<id>` node ID, or null for any other node. */
export function documentNumber(nodeId: string): number | null {
  const match = /^doc:(\d+)$/.exec(nodeId)
  return match ? Number(match[1]) : null
}

export function connectionStats(elements: GraphElements, hidden: Modality[] = []): ConnectionStats {
  const directives = visibleDirectives(elements, hidden)
  const shared = [...termUsers(elements, directives).values()].filter((users) => users.size >= MIN_SHARED_USERS)
  const files = (users: Set<string>) => new Set([...users].map((id) => documentOf(directives.get(id)!)))
  return {
    sharedTerms: shared.length,
    crossFileTerms: shared.filter((users) => files(users).size > 1).length,
    connectedDirectives: new Set(shared.flatMap((users) => [...users])).size,
    totalDirectives: directives.size,
  }
}

/**
 * The focused file's directives on the left, the terms they share in the middle, and
 * directives from anywhere that use those terms on the right. Directives with no
 * qualifying term are left out of the graph and counted instead.
 */
export function buildFileFocus(elements: GraphElements, documentId: string, options: DirectiveGraphOptions): FileFocus {
  const directives = visibleDirectives(elements, options.hiddenModalities)
  const users = termUsers(elements, directives)
  const minimumUsers = options.showAllTerms ? 1 : MIN_SHARED_USERS
  const termNodes = new Map(elements.nodes.filter(({ data }) => isTermType(data.type)).map(({ data }) => [data.id, data]))
  const focused = [...directives.values()].filter((directive) => documentOf(directive) === documentId)
  const focusedIds = new Set(focused.map((directive) => directive.id))

  const termEdges = elements.edges.filter(
    ({ data }) => String(data.target).startsWith(TERM_PREFIX) && directives.has(String(data.source)),
  )
  const qualifies = (term: string) => (users.get(term)?.size ?? 0) >= minimumUsers
  const terms = new Set(
    termEdges.filter(({ data }) => focusedIds.has(String(data.source)) && qualifies(String(data.target))).map(({ data }) => String(data.target)),
  )

  const edges: GraphElement[] = []
  const connected = new Set<string>()
  const others = new Set<string>()
  for (const { data } of termEdges) {
    const source = String(data.source)
    const target = String(data.target)
    if (!terms.has(target)) continue
    if (focusedIds.has(source)) {
      connected.add(source)
      edges.push({ data: { ...data }, classes: String(data.type) })
    } else {
      others.add(source)
      // Reversed so the layered layout places other files to the right; the arrow stays on the term.
      edges.push({ data: { ...data, source: target, target: source } as EdgeData, classes: `${data.type} reversed` })
    }
  }

  const nodes = [
    ...focused.filter((directive) => connected.has(directive.id)).map((directive) => directiveNode(directive, 'focus')),
    ...[...terms].flatMap((id) => {
      const term = termNodes.get(id)
      return term ? [{ data: { ...term, references: users.get(id)?.size ?? 0 }, classes: term.type }] : []
    }),
    ...[...others].map((id) => directiveNode(directives.get(id)!, 'other')),
  ]
  return { elements: { nodes, edges }, shown: connected.size, unconnected: focused.length - connected.size }
}

/** A directive node for the file focus graph: focused-file directives sit left, others right with their file. */
export function directiveNode(directive: NodeData, role: 'focus' | 'other'): GraphElement {
  return {
    data: {
      ...directive,
      parent: undefined,
      display: role === 'focus' ? displayLabel(directive) : `${displayLabel(directive)}\n${sourceLocation(directive)}`,
    },
    classes: `${String(directive.modality).toLowerCase()} ${role}`,
  }
}

export function modalityCounts(directives: Directive[]): Record<Modality, number> {
  const counts = Object.fromEntries(MODALITIES.map((modality) => [modality, 0])) as Record<Modality, number>
  directives.forEach((directive) => counts[directive.modality]++)
  return counts
}

export function matchesQuery(node: NodeData, query: string): boolean {
  const needle = query.trim().toLowerCase()
  if (!needle) return true
  return [node.label, node.quote, displayLabel(node)].some((value) => String(value ?? '').toLowerCase().includes(needle))
}

/** Groups directives (or sections) under their document, in source order. */
export function buildOutline(elements: GraphElements): OutlineGroup[] {
  const groups = new Map<string, OutlineGroup>()
  elements.nodes
    .filter((node) => node.data.type === 'document')
    .forEach((node) => groups.set(node.data.id, { document: node.data, items: [] }))
  elements.nodes
    .filter((node) => node.data.type === 'directive' || node.data.type === 'section')
    .forEach((node) => groups.get(`doc:${node.data.document_id}`)?.items.push(node.data))
  const byLine = (a: NodeData, b: NodeData) => Number(a.line_start) - Number(b.line_start)
  return [...groups.values()]
    .map((group) => ({ ...group, items: [...group.items].sort(byLine) }))
    .sort((a, b) => String(a.document.label).localeCompare(String(b.document.label)))
}

/** Describes how the selected node relates to the rest of the graph. */
export function nodeLinks(elements: GraphElements, node: NodeData): LinkGroup | null {
  const nodes = new Map(elements.nodes.map(({ data }) => [data.id, data]))
  const edges = elements.edges.map(({ data }) => data)
  const describe = (other: NodeData | undefined, detail: string): NodeLink[] =>
    other ? [{ id: other.id, title: displayLabel(other), subtitle: detail }] : []

  if (isTermType(node.type)) {
    // One directive can reference a term several ways ("during" and "every"), so list it once.
    const relationsBySource = new Map<string, string[]>()
    edges
      .filter((edge) => edge.target === node.id)
      .forEach((edge) => {
        const source = String(edge.source)
        relationsBySource.set(source, [...(relationsBySource.get(source) ?? []), RELATION_LABELS[edge.type] ?? edge.type])
      })
    const items = [...relationsBySource].flatMap(([source, relations]) => {
      const directive = nodes.get(source)
      return describe(directive, `${directive ? sourceLocation(directive) : ''} · ${relations.join(', ')}`)
    })
    return { heading: 'Used by', empty: 'No directive uses this term.', items }
  }

  if (node.type === 'directive') {
    const terms = new Set(
      edges.filter((edge) => edge.source === node.id && String(edge.target).startsWith(TERM_PREFIX)).map((edge) => String(edge.target)),
    )
    const items = edges
      .filter((edge) => terms.has(String(edge.target)) && edge.source !== node.id)
      .flatMap((edge) => {
        const other = nodes.get(String(edge.source))
        const term = nodes.get(String(edge.target))
        return describe(other, `${other ? sourceLocation(other) : ''} · via ${term ? displayLabel(term) : ''}`)
      })
    return {
      heading: 'Shares terms with',
      empty: 'No other directive uses the same action or condition.',
      items: uniqueBy(items, (item) => item.id),
    }
  }

  if (node.type === 'document' || node.type === 'external') {
    const items = edges
      .filter((edge) => FILE_REFERENCE_TYPES.includes(edge.type) && (edge.source === node.id || edge.target === node.id))
      .flatMap((edge) => {
        const outgoing = edge.source === node.id
        const other = nodes.get(String(outgoing ? edge.target : edge.source))
        const relation = outgoing ? RELATION_LABELS[edge.type] : REVERSE_RELATION_LABELS[edge.type]
        // The flow view stores the sentence that makes the reference.
        const sentence = edge.text ? ` · ${edge.text}` : ''
        return describe(other, `${relation} · line ${edge.line}${sentence}`)
      })
    return node.type === 'external'
      ? { heading: 'Referred to by', empty: 'No file refers to it.', items }
      : { heading: 'File links', empty: 'No links to or from this file.', items }
  }

  return null
}

function uniqueBy<T>(items: T[], key: (item: T) => string): T[] {
  const seen = new Set<string>()
  return items.filter((item) => {
    const value = key(item)
    if (seen.has(value)) return false
    seen.add(value)
    return true
  })
}
