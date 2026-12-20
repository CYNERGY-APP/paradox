import { ribbon } from 'd3-chord'
import { arc } from 'd3-shape'
import type { DocumentKind, GraphElements, Modality } from '@/types/api'
import {
  MIN_SHARED_USERS,
  documentOf,
  termUsers,
  visibleDirectives,
  type DirectiveGraphOptions,
  type NodeData,
} from '@/utils/graph'

// Angles follow d3: 0 is twelve o'clock, increasing clockwise.
const TAU = Math.PI * 2
const KIND_ORDER: DocumentKind[] = ['core', 'workflow', 'skill', 'other']

// Room outside the dots for file labels.
const LABEL_SPACE_PX = 150
const MIN_RADIUS_PX = 140
const RIBBON_RADIUS_RATIO = 0.42
const BAND_WIDTH_PX = 9
const SPOKE_GAP_PX = 8
const SPOKE_SPACING_PX = 8
const MAX_DOT_STEP_PX = 9
const BURST_ROWS_FACTOR = 0.8
const LABEL_GAP_PX = 10
const MAX_LABEL_CHARS = 20
const FILE_PAD_ANGLE = 0.012
const GROUP_PAD_ANGLE = 0.05
// Every file gets at least this much arc at the first dot ring, so even an empty file has room for its label.
const MIN_FILE_ARC_PX = 15
// Share of the ring that stays proportional to directive count if minimums would take it all.
const MIN_PROPORTIONAL_SHARE = 0.3
// The folder ring sits between the file arcs and the dots, with its title just outside it.
const GROUP_GAP_PX = 4
const GROUP_TEXT_HEIGHT_PX = 12
const GROUP_BAND_PX = 4
const GROUP_TEXT_GAP_PX = 3
const GROUP_CHAR_PX = 7.2
const TOP_LEVEL_GROUP = 'top level'
const RIBBON_INSET_RATIO = 0.08
const UNCONNECTED_DOT_RADIUS = 1.8
const CONNECTED_DOT_RADIUS = 2.8
const DOT_RADIUS_PER_TERM = 1.1
const MAX_DOT_RADIUS = 6.5

export interface RadialGroup {
  id: string
  name: string
  /** Folder path to drill into (see folderContains); null when it is the only group shown. */
  path: string | null
  label: string
  title: string
  kind: DocumentKind | null
  fileIds: string[]
  directives: number
  bandPath: string
  textPath: string
}

export interface RadialFile {
  id: string
  group: string
  label: string
  shortLabel: string
  kind: DocumentKind
  count: number
  connectedCount: number
  partners: string[]
  sharedTerms: number
  bandPath: string
  hitPath: string
  labelTransform: string
  labelAnchor: 'start' | 'end'
}

export interface RadialDot {
  id: string
  fileId: string
  x: number
  y: number
  r: number
  modality: Modality
  sharedTerms: number
  node: NodeData
}

export interface RadialSpoke {
  id: string
  fileId: string
  x1: number
  y1: number
  x2: number
  y2: number
}

export interface RadialRibbon {
  id: string
  source: string
  target: string
  weight: number
  path: string
  kind: DocumentKind
}

export interface RadialLayout {
  width: number
  height: number
  center: { x: number; y: number }
  guideRadii: number[]
  groups: RadialGroup[]
  files: RadialFile[]
  dots: RadialDot[]
  spokes: RadialSpoke[]
  ribbons: RadialRibbon[]
  totals: { directives: number; sharedTerms: number; crossFileTerms: number }
}

interface Span {
  start: number
  end: number
}

const point = (radius: number, angle: number) => ({ x: radius * Math.sin(angle), y: -radius * Math.cos(angle) })
const degrees = (angle: number) => (angle * 180) / Math.PI

// The arc colour already marks the kind, so skills show their folder name and files drop the extension.
function shortName(path: string): string {
  const parts = path.split('/')
  const base = parts[parts.length - 1]
  const name = /^SKILL\.md$/i.test(base) && parts.length > 1 ? parts[parts.length - 2] : base.replace(/\.(md|markdown)$/i, '')
  return name.length > MAX_LABEL_CHARS ? `${name.slice(0, MAX_LABEL_CHARS - 1)}…` : name
}

// Skills and workflows are the interesting connections, so a ribbon takes the colour of its non-core end.
function ribbonKind(a: DocumentKind, b: DocumentKind): DocumentKind {
  if (a !== 'core') return a
  return b
}

const groupOf = (path: string) => (path.includes('/') ? path.split('/')[0] : TOP_LEVEL_GROUP)

function compareGroups(a: string, b: string): number {
  if (a === b) return 0
  if (a === TOP_LEVEL_GROUP) return -1
  if (b === TOP_LEVEL_GROUP) return 1
  return a.localeCompare(b)
}

// Each file gets a minimum arc, and the rest of the ring is shared in proportion to directive count.
function assignSpans(files: { id: string; group: string; count: number }[], minimumSpan: number): Map<string, Span> {
  const groupBreaks = files.filter((file, i) => i > 0 && file.group !== files[i - 1].group).length + (files.length > 1 ? 1 : 0)
  const padding = files.length * FILE_PAD_ANGLE + groupBreaks * GROUP_PAD_ANGLE
  const available = Math.max(TAU - padding, TAU * 0.5)
  const floor = Math.min(minimumSpan, (available * (1 - MIN_PROPORTIONAL_SHARE)) / Math.max(files.length, 1))
  const proportional = available - floor * files.length
  const total = files.reduce((sum, file) => sum + file.count, 0)
  const spans = new Map<string, Span>()
  let angle = 0
  files.forEach((file, i) => {
    if (i > 0 && file.group !== files[i - 1].group) angle += GROUP_PAD_ANGLE
    const span = floor + (total ? (proportional * file.count) / total : proportional / files.length)
    spans.set(file.id, { start: angle, end: angle + span })
    angle += span + FILE_PAD_ANGLE
  })
  return spans
}

// Text along an arc; bottom-half arcs run counterclockwise so the text is never upside down.
function textArc(radius: number, span: Span): string {
  const mid = (span.start + span.end) / 2
  const bottom = mid > Math.PI / 2 && mid < (3 * Math.PI) / 2
  const r = bottom ? radius + GROUP_CHAR_PX * 1.4 : radius
  const [from, to] = bottom ? [span.end, span.start] : [span.start, span.end]
  const a = point(r, from)
  const b = point(r, to)
  const largeArc = span.end - span.start > Math.PI ? 1 : 0
  return `M${a.x},${a.y}A${r},${r} 0 ${largeArc},${bottom ? 0 : 1} ${b.x},${b.y}`
}

function groupLabel(name: string, files: number, directives: number, arcLength: number): string {
  const display = name.toUpperCase()
  const candidates = [
    `${display} · ${files} ${files === 1 ? 'file' : 'files'} · ${directives} directives`,
    `${display} · ${files}`,
    display,
  ]
  return candidates.find((text) => text.length * GROUP_CHAR_PX <= arcLength) ?? ''
}

// A folder path ending in this segment means only the files directly in that folder, not in its
// subfolders: "." is the top-level files, "skills/." the files directly in skills.
const DIRECT_SEGMENT = '.'

export const isDirect = (folder: string) => folder.split('/').pop() === DIRECT_SEGMENT
const directFilesOf = (folder: string) => (folder ? `${folder}/${DIRECT_SEGMENT}` : DIRECT_SEGMENT)
/** The real folder a folder path points into, without the direct-files marker. */
export const baseFolder = (folder: string) => (isDirect(folder) ? folder.split('/').slice(0, -1).join('/') : folder)

/** Whether a file path is shown when the overview is limited to `folder` ('' for every file). */
export function folderContains(folder: string, path: string): boolean {
  const base = baseFolder(folder)
  const prefix = base ? `${base}/` : ''
  if (!path.startsWith(prefix)) return false
  return !isDirect(folder) || !path.slice(prefix.length).includes('/')
}

/** The breadcrumb and heading text for one segment of a folder path. */
export const folderSegmentName = (segment: string) => (segment === DIRECT_SEGMENT ? 'top level' : segment)

/** The folder path shown as text, for example "skills · top level". */
export const folderDisplayName = (folder: string) => folder.split('/').map(folderSegmentName).join(' · ')

/**
 * Folder paths ("skills", "skills/review") that contain at least one document, plus the
 * direct-files path of every folder (and of the root) that holds files of its own.
 */
export function documentFolders(elements: GraphElements): Set<string> {
  const folders = new Set<string>()
  elements.nodes
    .filter(({ data }) => data.type === 'document')
    .forEach(({ data }) => {
      const parts = String(data.label).split('/').slice(0, -1)
      parts.forEach((_, i) => folders.add(parts.slice(0, i + 1).join('/')))
      folders.add(directFilesOf(parts.join('/')))
    })
  return folders
}

/**
 * Computes every shape of the radial file overview for a canvas of the given size. With a folder,
 * only its files are shown, and only terms shared among them count as connections.
 */
export function radialLayout(
  elements: GraphElements,
  options: DirectiveGraphOptions,
  size: { width: number; height: number },
  folder = '',
): RadialLayout {
  const base = baseFolder(folder)
  const prefix = base ? `${base}/` : ''
  const documents = elements.nodes
    .filter(({ data }) => data.type === 'document' && folderContains(folder, String(data.label)))
    .map(({ data }) => data)
  const inScope = new Set(documents.map((doc) => doc.id))
  const directives = new Map(
    [...visibleDirectives(elements, options.hiddenModalities)].filter(([, directive]) => inScope.has(documentOf(directive))),
  )
  const users = termUsers(elements, directives)
  const sharedTerms = [...users].filter(([, members]) => members.size >= MIN_SHARED_USERS)

  const termsPerDirective = new Map<string, number>()
  const pairWeights = new Map<string, number>()
  let crossFileTerms = 0
  for (const [, members] of sharedTerms) {
    members.forEach((id) => termsPerDirective.set(id, (termsPerDirective.get(id) ?? 0) + 1))
    const files = [...new Set([...members].map((id) => documentOf(directives.get(id)!)))].sort()
    if (files.length > 1) crossFileTerms++
    files.forEach((a, i) =>
      files.slice(i + 1).forEach((b) => pairWeights.set(`${a}|${b}`, (pairWeights.get(`${a}|${b}`) ?? 0) + 1)),
    )
  }

  const byFile = new Map<string, NodeData[]>()
  directives.forEach((directive) => byFile.set(documentOf(directive), [...(byFile.get(documentOf(directive)) ?? []), directive]))
  const fileInputs = documents
    .map((doc) => ({
      id: doc.id,
      label: String(doc.label),
      group: groupOf(String(doc.label).slice(prefix.length)),
      kind: doc.kind as DocumentKind,
      count: byFile.get(doc.id)?.length ?? 0,
    }))
    .sort(
      (a, b) =>
        compareGroups(a.group, b.group) ||
        KIND_ORDER.indexOf(a.kind) - KIND_ORDER.indexOf(b.kind) ||
        a.label.localeCompare(b.label),
    )

  const radius = Math.max(Math.min(size.width, size.height) / 2 - LABEL_SPACE_PX, MIN_RADIUS_PX)
  const ribbonRadius = radius * RIBBON_RADIUS_RATIO
  const bandInner = ribbonRadius + 2
  const bandOuter = bandInner + BAND_WIDTH_PX
  const groupInner = bandOuter + GROUP_GAP_PX
  const spokeStart = groupInner + GROUP_BAND_PX + GROUP_TEXT_GAP_PX + GROUP_TEXT_HEIGHT_PX + SPOKE_GAP_PX
  const spokeEnd = radius
  const spans = assignSpans(fileInputs, MIN_FILE_ARC_PX / spokeStart)
  const kindOf = new Map(fileInputs.map((file) => [file.id, file.kind]))

  const band = arc<Span>()
    .innerRadius(bandInner)
    .outerRadius(bandOuter)
    .startAngle((d) => d.start)
    .endAngle((d) => d.end)
  // A wedge covering band, spokes and label so the whole file is one hover target.
  const hit = arc<Span>()
    .innerRadius(bandInner)
    .outerRadius(radius + LABEL_SPACE_PX * 0.8)
    .startAngle((d) => d.start - FILE_PAD_ANGLE / 2)
    .endAngle((d) => d.end + FILE_PAD_ANGLE / 2)

  const dots: RadialDot[] = []
  const spokes: RadialSpoke[] = []
  const files: RadialFile[] = fileInputs.map((file) => {
    const span = spans.get(file.id)!
    const mid = (span.start + span.end) / 2
    const items = [...(byFile.get(file.id) ?? [])].sort(
      (a, b) => (termsPerDirective.get(b.id) ?? 0) - (termsPerDirective.get(a.id) ?? 0) || Number(a.line_start) - Number(b.line_start),
    )
    const dataEnd = placeDots(file.id, items, span, { spokeStart, spokeEnd }, termsPerDirective, dots, spokes)

    const partners = [...pairWeights.keys()]
      .map((pair) => pair.split('|'))
      .filter((pair) => pair.includes(file.id))
      .map(([a, b]) => (a === file.id ? b : a))
    const labelPoint = point(dataEnd + LABEL_GAP_PX, mid)
    const rightSide = mid < Math.PI
    const shortLabel = shortName(file.label)
    return {
      ...file,
      shortLabel,
      connectedCount: items.filter((item) => termsPerDirective.has(item.id)).length,
      partners,
      sharedTerms: partners.reduce((sum, other) => sum + (pairWeights.get([file.id, other].sort().join('|')) ?? 0), 0),
      bandPath: band(span) ?? '',
      hitPath: hit(span) ?? '',
      labelTransform: `translate(${labelPoint.x},${labelPoint.y}) rotate(${degrees(mid) + (rightSide ? -90 : 90)})`,
      labelAnchor: rightSide ? 'start' : 'end',
    }
  })

  return {
    width: size.width,
    height: size.height,
    center: { x: size.width / 2, y: size.height / 2 },
    guideRadii: [spokeStart, (spokeStart + spokeEnd) / 2, spokeEnd],
    groups: buildGroups(files, spans, groupInner, base),
    files,
    dots,
    spokes,
    ribbons: buildRibbons(pairWeights, spans, kindOf, ribbonRadius),
    totals: { directives: directives.size, sharedTerms: sharedTerms.length, crossFileTerms },
  }
}

function buildGroups(files: RadialFile[], spans: Map<string, Span>, innerRadius: number, base: string): RadialGroup[] {
  const band = arc<Span>()
    .innerRadius(innerRadius)
    .outerRadius(innerRadius + GROUP_BAND_PX)
    .startAngle((d) => d.start)
    .endAngle((d) => d.end)
  const names = [...new Set(files.map((file) => file.group))]
  // Opening the only group would show the same files again, so it is not a link.
  const pathOf = (name: string) => {
    if (names.length < 2) return null
    return name === TOP_LEVEL_GROUP ? directFilesOf(base) : `${base ? `${base}/` : ''}${name}`
  }
  return names.map((name) => {
    const members = files.filter((file) => file.group === name)
    const span = { start: spans.get(members[0].id)!.start, end: spans.get(members[members.length - 1].id)!.end }
    const kinds = new Set(members.map((file) => file.kind))
    const directives = members.reduce((sum, file) => sum + file.count, 0)
    const textRadius = innerRadius + GROUP_BAND_PX + GROUP_TEXT_GAP_PX
    return {
      id: `group:${base}/${name}`,
      name,
      path: pathOf(name),
      label: groupLabel(name, members.length, directives, (span.end - span.start) * textRadius),
      title: `${name}: ${members.length} files, ${directives} directives`,
      kind: kinds.size === 1 ? [...kinds][0] : null,
      fileIds: members.map((file) => file.id),
      directives,
      bandPath: band(span) ?? '',
      textPath: textArc(textRadius, span),
    }
  })
}

// Fills spokes row by row from the ring outward, so the most connected directives sit closest to the ring.
// Returns the radius where the file's dots end, so its label can start right after them.
function placeDots(
  fileId: string,
  items: NodeData[],
  span: Span,
  radii: { spokeStart: number; spokeEnd: number },
  termsPerDirective: Map<string, number>,
  dots: RadialDot[],
  spokes: RadialSpoke[],
): number {
  const width = span.end - span.start
  // Aim for roughly as many rows as the square root of the count, so every file reads as a burst.
  const roomForSpokes = Math.floor((width * radii.spokeStart) / SPOKE_SPACING_PX)
  const burstSpokes = Math.ceil(items.length / Math.max(1, Math.round(Math.sqrt(items.length) * BURST_ROWS_FACTOR)))
  const spokeCount = Math.max(1, Math.min(items.length, roomForSpokes, burstSpokes))
  const rows = Math.ceil(items.length / spokeCount)
  const step = Math.min(MAX_DOT_STEP_PX, (radii.spokeEnd - radii.spokeStart) / Math.max(rows, 1))
  const angleOf = (spoke: number) => span.start + ((spoke + 0.5) * width) / spokeCount
  items.forEach((item, i) => {
    const angle = angleOf(i % spokeCount)
    const { x, y } = point(radii.spokeStart + (Math.floor(i / spokeCount) + 0.5) * step, angle)
    const shared = termsPerDirective.get(item.id) ?? 0
    dots.push({
      id: item.id,
      fileId,
      x,
      y,
      r: shared ? Math.min(CONNECTED_DOT_RADIUS + shared * DOT_RADIUS_PER_TERM, MAX_DOT_RADIUS) : UNCONNECTED_DOT_RADIUS,
      modality: item.modality as Modality,
      sharedTerms: shared,
      node: item,
    })
  })
  for (let spoke = 0; spoke < spokeCount; spoke++) {
    const used = Math.ceil((items.length - spoke) / spokeCount)
    if (used <= 0) continue
    const from = point(radii.spokeStart, angleOf(spoke))
    const to = point(radii.spokeStart + used * step, angleOf(spoke))
    spokes.push({ id: `${fileId}:${spoke}`, fileId, x1: from.x, y1: from.y, x2: to.x, y2: to.y })
  }
  return radii.spokeStart + rows * step
}

// Each file splits its arc among its ribbons by weight, ordered clockwise to reduce crossings.
function buildRibbons(
  pairWeights: Map<string, number>,
  spans: Map<string, Span>,
  kindOf: Map<string, DocumentKind>,
  radius: number,
): RadialRibbon[] {
  const ends = new Map<string, Map<string, Span>>()
  const mid = (id: string) => (spans.get(id)!.start + spans.get(id)!.end) / 2
  for (const [id, span] of spans) {
    const partners = [...pairWeights]
      .map(([pair, weight]) => ({ ids: pair.split('|'), weight }))
      .filter(({ ids }) => ids.includes(id))
      .map(({ ids, weight }) => ({ other: ids[0] === id ? ids[1] : ids[0], weight }))
      .sort((a, b) => ((mid(a.other) - mid(id) + TAU) % TAU) - ((mid(b.other) - mid(id) + TAU) % TAU))
    const total = partners.reduce((sum, partner) => sum + partner.weight, 0)
    const inset = (span.end - span.start) * RIBBON_INSET_RATIO
    const usable = span.end - span.start - 2 * inset
    let angle = span.start + inset
    const fileEnds = new Map<string, Span>()
    partners.forEach(({ other, weight }) => {
      const width = (usable * weight) / total
      fileEnds.set(other, { start: angle, end: angle + width })
      angle += width
    })
    ends.set(id, fileEnds)
  }
  const shape = ribbon()
  return [...pairWeights].flatMap(([pair, weight]) => {
    const [a, b] = pair.split('|')
    const from = ends.get(a)?.get(b)
    const to = ends.get(b)?.get(a)
    if (!from || !to) return []
    const path = shape({
      source: { startAngle: from.start, endAngle: from.end, radius },
      target: { startAngle: to.start, endAngle: to.end, radius },
    }) as unknown as string
    return [{ id: pair, source: a, target: b, weight, path, kind: ribbonKind(kindOf.get(a)!, kindOf.get(b)!) }]
  })
}

/** SVG path for a dot; prohibitions are octagons so polarity never depends on colour alone. */
export function dotPath(dot: RadialDot): string {
  const { x, y, r } = dot
  if (dot.modality === 'MUST_NOT' || dot.modality === 'SHOULD_NOT') {
    const points = Array.from({ length: 8 }, (_, i) => point(r, (i * TAU) / 8 + TAU / 16))
    return `M${points.map((p) => `${x + p.x},${y + p.y}`).join('L')}Z`
  }
  return `M${x - r},${y}a${r},${r} 0 1,0 ${2 * r},0a${r},${r} 0 1,0 ${-2 * r},0`
}
