import type { Conflict, ConflictVerdict, GraphElement, GraphElements, Modality } from '@/types/api'
import { directiveNode, documentOf, visibleDirectives } from '@/utils/graph'

/** A conflict drawn between two graph nodes: two directives, or two files with a count. */
export interface ConflictLink {
  id: string
  source: string
  target: string
  /** 'conflict' when at least one conflict in the link is definite. */
  verdict: ConflictVerdict
  count: number
}

const directiveId = (id: number) => `dir:${id}`

function strongest(a: ConflictVerdict, b: ConflictVerdict): ConflictVerdict {
  return a === 'conflict' || b === 'conflict' ? 'conflict' : 'possible'
}

/** One link per conflicting directive pair. */
export function directiveConflictLinks(conflicts: Conflict[]): ConflictLink[] {
  return conflicts.map((conflict) => ({
    id: `conflict:${conflict.id}`,
    source: directiveId(conflict.first_directive_id),
    target: directiveId(conflict.second_directive_id),
    verdict: conflict.verdict,
    count: 1,
  }))
}

/** One link per pair of files, counting the conflicts between them. */
export function fileConflictLinks(conflicts: Conflict[]): ConflictLink[] {
  const byPair = new Map<string, ConflictLink>()
  for (const conflict of conflicts) {
    if (!conflict.first || !conflict.second) continue
    const [source, target] = [`doc:${conflict.first.document_id}`, `doc:${conflict.second.document_id}`].sort()
    const key = `${source}|${target}`
    const existing = byPair.get(key)
    byPair.set(
      key,
      existing
        ? { ...existing, count: existing.count + 1, verdict: strongest(existing.verdict, conflict.verdict) }
        : { id: `conflicts:${key}`, source, target, verdict: conflict.verdict, count: 1 },
    )
  }
  return [...byPair.values()]
}

/**
 * Adds conflict edges to a file focus graph: from each focused directive to every directive it
 * conflicts with. Directives missing from the focus graph (no shared terms, or in another file)
 * are added, so every conflict of the file is visible.
 */
export function withConflicts(
  focus: GraphElements,
  elements: GraphElements,
  conflicts: Conflict[],
  documentId: string,
  hiddenModalities: Modality[],
): GraphElements {
  const directives = visibleDirectives(elements, hiddenModalities)
  const present = new Set(focus.nodes.map((node) => node.data.id))
  const nodes = [...focus.nodes]
  const edges = [...focus.edges]
  const ensure = (id: string, role: 'focus' | 'other') => {
    if (present.has(id)) return
    present.add(id)
    nodes.push(directiveNode(directives.get(id)!, role))
  }
  for (const link of directiveConflictLinks(conflicts)) {
    const a = directives.get(link.source)
    const b = directives.get(link.target)
    if (!a || !b) continue
    const aFocused = documentOf(a) === documentId
    const bFocused = documentOf(b) === documentId
    if (!aFocused && !bFocused) continue
    // The focused side is the edge source so the layered layout keeps it in the left column.
    const [from, to] = aFocused ? [a.id, b.id] : [b.id, a.id]
    ensure(from, 'focus')
    ensure(to, aFocused && bFocused ? 'focus' : 'other')
    const edge: GraphElement = {
      data: { id: link.id, source: from, target: to, type: 'conflict', verdict: link.verdict },
      classes: `conflict ${link.verdict}`,
    }
    edges.push(edge)
  }
  return { nodes, edges }
}
