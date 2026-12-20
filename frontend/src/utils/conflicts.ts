import type { Conflict, ConflictVerdict, Directive, GraphElement, GraphElements, Modality } from '@/types/api'
import { directiveNode, documentOf, visibleDirectives } from '@/utils/graph'

/** A conflict drawn between two graph nodes: two directives, or two files with a count. */
export interface ConflictLink {
  id: string
  source: string
  target: string
  /** 'conflict' when at least one conflict in the link is definite. */
  verdict: ConflictVerdict
  count: number
  /** The conflicts the link stands for. */
  conflictIds: number[]
  /** Structure-graph ids of the sections holding the conflicting directives. */
  sections: string[]
}

const directiveId = (id: number) => `dir:${id}`

const sectionsOf = (conflict: Conflict) =>
  [conflict.first, conflict.second].flatMap((directive) => (directive ? [`sec:${directive.section_id}`] : []))

function strongest(a: ConflictVerdict, b: ConflictVerdict): ConflictVerdict {
  return a === 'conflict' || b === 'conflict' ? 'conflict' : 'possible'
}

/** The two directives of a conflict, ordered by file and line so A↔B and B↔A read the same. */
export function conflictSides(conflict: Conflict): Directive[] {
  return [conflict.first!, conflict.second!].sort(
    (a, b) => a.document_path.localeCompare(b.document_path) || a.line_start - b.line_start,
  )
}

/** One link per conflicting directive pair. */
export function directiveConflictLinks(conflicts: Conflict[]): ConflictLink[] {
  return conflicts.map((conflict) => ({
    id: `conflict:${conflict.id}`,
    source: directiveId(conflict.first_directive_id),
    target: directiveId(conflict.second_directive_id),
    verdict: conflict.verdict,
    count: 1,
    conflictIds: [conflict.id],
    sections: sectionsOf(conflict),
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
        ? {
            ...existing,
            count: existing.count + 1,
            verdict: strongest(existing.verdict, conflict.verdict),
            conflictIds: [...existing.conflictIds, conflict.id],
            sections: [...new Set([...existing.sections, ...sectionsOf(conflict)])],
          }
        : {
            id: `conflicts:${key}`,
            source,
            target,
            verdict: conflict.verdict,
            count: 1,
            conflictIds: [conflict.id],
            sections: [...new Set(sectionsOf(conflict))],
          },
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

/** The far side of one conflict, as listed in a margin note. */
export interface ConflictReference {
  conflictId: number
  verdict: ConflictVerdict
  kind: Conflict['kind']
  directive: Directive
}

/** A margin note: one directive in the file and every directive it conflicts with. */
export interface ConflictNote {
  directive: Directive
  /** 'conflict' when at least one reference is definite. */
  verdict: ConflictVerdict
  references: ConflictReference[]
}

const byFileAndLine = (a: Directive, b: Directive) =>
  a.document_path.localeCompare(b.document_path) || a.line_start - b.line_start

/**
 * The margin notes for one file, in line order. A conflict between two directives of the file
 * gives each of them a note pointing at the other.
 */
export function conflictNotes(documentId: number, conflicts: Conflict[], directives: Directive[] = []): ConflictNote[] {
  const byId = new Map(directives.map((directive) => [directive.id, directive]))
  const notes = new Map<number, ConflictNote>()
  const add = (own: Directive, other: Directive, conflict: Conflict) => {
    if (own.document_id !== documentId || own.id === other.id) return
    const reference = { conflictId: conflict.id, verdict: conflict.verdict, kind: conflict.kind, directive: other }
    const note = notes.get(own.id)
    if (!note) {
      notes.set(own.id, { directive: own, verdict: conflict.verdict, references: [reference] })
      return
    }
    note.verdict = strongest(note.verdict, conflict.verdict)
    // Two conflicts between the same pair are one place to go, shown with the stronger verdict.
    const same = note.references.find((existing) => existing.directive.id === other.id)
    if (same) same.verdict = strongest(same.verdict, conflict.verdict)
    else note.references.push(reference)
  }
  for (const conflict of conflicts) {
    const first = conflict.first ?? byId.get(conflict.first_directive_id)
    const second = conflict.second ?? byId.get(conflict.second_directive_id)
    if (!first || !second) continue
    add(first, second, conflict)
    add(second, first, conflict)
  }
  // Definite conflicts first, then by file and line, so the strongest references are read first.
  const order = (a: ConflictReference, b: ConflictReference) =>
    Number(b.verdict === 'conflict') - Number(a.verdict === 'conflict') || byFileAndLine(a.directive, b.directive)
  return [...notes.values()]
    .map((note) => ({ ...note, references: [...note.references].sort(order) }))
    .sort((a, b) => a.directive.line_start - b.directive.line_start || a.directive.id - b.directive.id)
}

/** Lines (1-based, inclusive) that a file view tints because a directive there is in conflict. */
export interface LineMark {
  from: number
  to: number
  verdict: ConflictVerdict
  active: boolean
}

export interface DocumentStats {
  directives: number
  conflicts: number
  possible: number
  /** Other files holding the far side of this file's conflicts. */
  files: number
}

/** Directive and conflict counts for one file. A conflict between two of its own directives counts once. */
export function documentStats(documentId: number, directives: Directive[], conflicts: Conflict[]): DocumentStats {
  const byId = new Map(directives.map((directive) => [directive.id, directive]))
  const sides = (conflict: Conflict) =>
    [conflict.first ?? byId.get(conflict.first_directive_id), conflict.second ?? byId.get(conflict.second_directive_id)]
  const touching = conflicts.filter((conflict) => sides(conflict).some((side) => side?.document_id === documentId))
  const otherFiles = new Set(
    touching.flatMap(sides).flatMap((side) => (side && side.document_id !== documentId ? [side.document_id] : [])),
  )
  return {
    directives: directives.filter((directive) => directive.document_id === documentId).length,
    conflicts: touching.filter((conflict) => conflict.verdict === 'conflict').length,
    possible: touching.filter((conflict) => conflict.verdict === 'possible').length,
    files: otherFiles.size,
  }
}
