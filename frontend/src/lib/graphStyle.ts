import type { Css, StylesheetJson } from 'cytoscape'
import type { ConflictKind, ConflictVerdict, DocumentKind, Modality } from '@/types/api'

export type SymbolShape = 'ellipse' | 'octagon' | 'round-diamond' | 'round-hexagon' | 'round-rectangle'

interface SymbolStyle {
  color: string
  shape: SymbolShape
  label: string
}

// Hue encodes polarity (blue = do, magenta = don't) and lightness encodes strength.
// Shape repeats polarity so the meaning never depends on colour alone. Red stays free for conflicts.
export const MODALITY_STYLE: Record<Modality, SymbolStyle> = {
  MUST: { color: '#4f86e0', shape: 'ellipse', label: 'Must' },
  MUST_NOT: { color: '#e8198b', shape: 'octagon', label: 'Must not' },
  SHOULD: { color: '#a8d0ea', shape: 'ellipse', label: 'Should' },
  SHOULD_NOT: { color: '#f27ab8', shape: 'octagon', label: 'Should not' },
  MAY: { color: '#9aa3ad', shape: 'ellipse', label: 'May' },
}

export const TERM_STYLE: Record<'action' | 'predicate', SymbolStyle> = {
  action: { color: '#dfe6ee', shape: 'round-diamond', label: 'Action' },
  predicate: { color: '#d9ef8a', shape: 'round-hexagon', label: 'Condition' },
}

export const DOCUMENT_KIND_COLORS: Record<DocumentKind, string> = {
  core: '#9b4dca',
  workflow: '#6f9cc4',
  skill: '#a3cf1f',
  other: '#8a9097',
}

export const DOCUMENT_KIND_LABELS: Record<DocumentKind, string> = {
  core: 'Core file',
  workflow: 'Workflow',
  skill: 'Skill',
  other: 'Other file',
}

// Shape repeats the file kind so it never depends on colour alone; sections stay small circles.
export const DOCUMENT_KIND_SHAPES: Record<DocumentKind, SymbolShape> = {
  core: 'round-hexagon',
  workflow: 'round-rectangle',
  skill: 'round-diamond',
  other: 'octagon',
}

export type PolygonShape = Exclude<SymbolShape, 'ellipse' | 'round-rectangle'>

// Corner points on a unit radius, shared by the canvas graph and the SVG legend symbols.
// The diamond reaches further so its filled area matches the hexagon's and the circle's.
export const SYMBOL_POLYGONS: Record<PolygonShape, [number, number][]> = {
  octagon: [[-0.42, -1], [0.42, -1], [1, -0.42], [1, 0.42], [0.42, 1], [-0.42, 1], [-1, 0.42], [-1, -0.42]],
  'round-diamond': [[0, -1.22], [1.22, 0], [0, 1.22], [-1.22, 0]],
  'round-hexagon': [[-0.54, -0.92], [0.54, -0.92], [1.08, 0], [0.54, 0.92], [-0.54, 0.92], [-1.08, 0]],
}

// Half-height and corner radius of the rounded rectangle, relative to its half-width.
export const ROUND_RECTANGLE = { halfHeight: 0.77, corner: 0.38 }

export const EDGE_COLOR = '#7b8ea2'
export const TEMPORAL_EDGE_COLOR = '#b07fe0'
export const CANVAS_BACKGROUND = '#1b242d'
export const ERROR_COLOR = '#ff5c6c'
// Conflict overlays: red for definite conflicts, amber for possible ones (the theme's error and warning).
export const CONFLICT_COLORS = { conflict: ERROR_COLOR, possible: '#f5b82e' } as const
// Labels and Vuetify theme colours for conflicts in lists and side panels.
export const CONFLICT_VERDICT_STYLE: Record<ConflictVerdict, { label: string; color: string }> = {
  conflict: { label: 'Conflict', color: 'error' },
  possible: { label: 'Possible conflict', color: 'warning' },
}
export const CONFLICT_KIND_LABELS: Record<ConflictKind, string> = {
  opposing_modality: 'Opposite rules',
  incompatible_actions: 'Incompatible actions',
  temporal_order: 'Order or timing',
  precedence: 'Precedence',
}

const TEXT_COLOR = '#e3eaf1'
// Flow file names are wrapped by measuring this font, so the stylesheet and the measurement agree.
export const FLOW_FILE_FONT = { weight: 600, size: 12, family: '"Helvetica Neue", Helvetica, Arial, sans-serif' } as const
// Every flow box has this size, like the boxes of a flowchart; textWidth leaves room for the border,
// and a skill's slanted sides leave less room still.
export const FLOW_BOX = { width: 176, height: 46, textWidth: 140, skillTextWidth: 112 } as const
const FLOW_BOX_FILL = '#2b3947'
const FLOW_LINE_COLOR = '#7f95ad'
// Flowchart shapes: files are process boxes, workflows are cut-corner boxes, skills are the
// slanted action shape. The start and the ends are rounded terminals.
type NodeShape = Css.NodeShape
const FLOW_KIND_SHAPES: Record<DocumentKind, NodeShape> = {
  core: 'round-rectangle',
  workflow: 'cut-rectangle',
  skill: 'rhomboid',
  other: 'round-rectangle',
}
const FLOW_LABEL_COLOR = '#c2cfdb'
const FOCUS_COLOR = '#ffffff'
// Labels below this rendered size are hidden instead of drawn as unreadable specks.
const MIN_READABLE_FONT_SIZE = 7

const modalityRules: StylesheetJson = Object.entries(MODALITY_STYLE).map(([modality, style]) => ({
  selector: `node[type = "directive"][modality = "${modality}"]`,
  style: { 'background-color': style.color, shape: style.shape },
}))

// A diamond fills half of its box and a hexagon three quarters, so equal boxes look unequal.
// These sizes give both shapes the same filled area (22² × 0.5 ≈ 18² × 0.75).
const TERM_NODE_SIZE: Record<keyof typeof TERM_STYLE, number> = { action: 22, predicate: 18 }
const termRules: StylesheetJson = Object.entries(TERM_STYLE).map(([type, style]) => ({
  selector: `node[type = "${type}"]`,
  style: {
    'background-color': style.color,
    shape: style.shape,
    width: TERM_NODE_SIZE[type as keyof typeof TERM_STYLE],
    height: TERM_NODE_SIZE[type as keyof typeof TERM_STYLE],
  },
}))

const documentKindRules: StylesheetJson = Object.entries(DOCUMENT_KIND_COLORS).map(([kind, color]) => ({
  selector: `node[type = "document"][kind = "${kind}"]`,
  style: { 'border-color': color, color },
}))
// Shape and border colour by kind; placeholders for missing files are not documents, so the
// document colour rules above do not reach them.
const flowShapeRules: StylesheetJson = Object.entries(FLOW_KIND_SHAPES).map(([kind, shape]) => ({
  selector: `node.flow-file[kind = "${kind}"]`,
  style: { shape, 'border-color': DOCUMENT_KIND_COLORS[kind as DocumentKind] },
}))
// The flow's start file is filled with its kind colour, with dark text on it.
const flowStartRules: StylesheetJson = Object.entries(DOCUMENT_KIND_COLORS).map(([kind, color]) => ({
  selector: `node.flow-file.start[kind = "${kind}"]`,
  style: { 'background-color': color, color: CANVAS_BACKGROUND },
}))

export const graphStyle: StylesheetJson = [
  {
    selector: 'node',
    style: {
      label: 'data(display)',
      color: TEXT_COLOR,
      'font-size': 11,
      'min-zoomed-font-size': MIN_READABLE_FONT_SIZE,
      'text-wrap': 'wrap',
      'text-max-width': '120px',
      'text-valign': 'bottom',
      'text-margin-y': 4,
      'text-background-color': CANVAS_BACKGROUND,
      'text-background-opacity': 0.8,
      'text-background-padding': '2px',
      'text-background-shape': 'roundrectangle',
      width: 20,
      height: 20,
    },
  },
  {
    selector: 'node[type = "document"]',
    style: {
      shape: 'round-rectangle',
      'background-color': '#263340',
      'background-opacity': 0.9,
      'border-width': 2,
      'text-valign': 'top',
      'text-margin-y': -4,
      'font-size': 13,
      'font-weight': 'bold',
      'text-max-width': '260px',
      width: 40,
      height: 24,
      padding: '18px',
    },
  },
  ...documentKindRules,
  {
    selector: 'node[type = "section"]',
    style: { shape: 'round-rectangle', 'background-color': '#4f6378', width: 16, height: 12 },
  },
  {
    selector: 'node[type = "section"][error != ""]',
    style: { 'border-width': 2, 'border-color': ERROR_COLOR },
  },
  ...modalityRules,
  ...termRules,
  {
    selector: 'edge',
    style: {
      width: 1.2,
      'line-color': EDGE_COLOR,
      'target-arrow-color': EDGE_COLOR,
      'target-arrow-shape': 'triangle',
      'arrow-scale': 0.7,
      'curve-style': 'bezier',
      opacity: 0.6,
    },
  },
  { selector: 'edge[type = "contains"]', style: { 'target-arrow-shape': 'none', opacity: 0.35 } },
  { selector: 'edge[type = "link"]', style: { width: 2, opacity: 0.9 } },
  { selector: 'edge[type = "mention"]', style: { width: 2, opacity: 0.9, 'line-style': 'dashed' } },
  { selector: 'edge[type = "when"]', style: { 'line-style': 'dashed' } },
  { selector: 'edge[type = "unless"]', style: { 'line-style': 'dotted', width: 1.6 } },
  {
    selector: 'edge[type = "before"], edge[type = "after"], edge[type = "until"], edge[type = "during"], edge[type = "every"]',
    style: {
      'line-color': TEMPORAL_EDGE_COLOR,
      'target-arrow-color': TEMPORAL_EDGE_COLOR,
      label: 'data(type)',
      'font-size': 9,
      'min-zoomed-font-size': MIN_READABLE_FONT_SIZE,
      color: TEMPORAL_EDGE_COLOR,
      'text-rotation': 'autorotate',
      // Element opacity also fades the label box, so the line keeps its faintness via
      // line-opacity and the box stays opaque enough to hide the line beneath it.
      opacity: 1,
      'line-opacity': 0.6,
      'text-background-color': CANVAS_BACKGROUND,
      'text-background-opacity': 1,
      'text-background-padding': '3px',
      'text-background-shape': 'roundrectangle',
      'text-border-width': 1,
      'text-border-color': TEMPORAL_EDGE_COLOR,
      'text-border-opacity': 0.6,
    },
  },
  // File focus: labels sit beside the dot so a column of directives stays compact.
  {
    selector: 'node.focus, node.other',
    style: { 'text-valign': 'center', 'text-max-width': '260px', 'text-wrap': 'wrap' },
  },
  { selector: 'node.focus', style: { 'text-halign': 'left', 'text-margin-x': -8 } },
  { selector: 'node.other', style: { 'text-halign': 'right', 'text-margin-x': 8 } },
  {
    selector: 'edge.reversed',
    style: { 'source-arrow-shape': 'triangle', 'source-arrow-color': EDGE_COLOR, 'target-arrow-shape': 'none' },
  },
  {
    selector: 'edge.conflict',
    style: {
      width: 3,
      'line-color': CONFLICT_COLORS.conflict,
      'target-arrow-shape': 'none',
      'curve-style': 'unbundled-bezier',
      'control-point-distances': [-40],
      opacity: 0.95,
      'z-index': 20,
      label: 'conflict',
      'font-size': 9,
      'min-zoomed-font-size': MIN_READABLE_FONT_SIZE,
      color: CONFLICT_COLORS.conflict,
      'text-background-color': CANVAS_BACKGROUND,
      'text-background-opacity': 1,
      'text-background-padding': '2px',
    },
  },
  {
    selector: 'edge.conflict.possible',
    style: { 'line-color': CONFLICT_COLORS.possible, 'line-style': 'dashed', color: CONFLICT_COLORS.possible, label: 'possible conflict' },
  },
  // File-pair conflicts on the flow view say how many conflicts the line stands for.
  { selector: 'edge.conflict.files', style: { label: 'data(display)' } },
  // Flow view: equal boxes with the name inside, joined by rounded right-angle lines. Siblings
  // share one trunk from their parent, so a file's references read as a single branch.
  {
    selector: 'node.flow-file',
    style: {
      width: FLOW_BOX.width,
      height: FLOW_BOX.height,
      padding: '0px',
      'background-color': FLOW_BOX_FILL,
      'background-opacity': 1,
      'border-width': 1.5,
      color: TEXT_COLOR,
      'text-valign': 'center',
      'text-halign': 'center',
      'text-margin-y': 0,
      'text-background-opacity': 0,
      'font-family': FLOW_FILE_FONT.family,
      'font-size': FLOW_FILE_FONT.size,
      'font-weight': FLOW_FILE_FONT.weight,
      'line-height': 1.25,
      'text-wrap': 'wrap',
      'text-max-width': `${FLOW_BOX.textWidth}px`,
    },
  },
  ...flowShapeRules,
  {
    selector: 'node.flow-file.start, node.flow-file.end[kind != "skill"]',
    style: { shape: 'round-rectangle', 'corner-radius': `${FLOW_BOX.height / 2}px` },
  },
  { selector: 'node.flow-file.start', style: { 'border-width': 0 } },
  // A file the flow refers to that is not in the project: a dashed, dimmed placeholder.
  {
    selector: 'node.flow-file.external',
    style: { 'border-style': 'dashed', 'background-opacity': 0.35, color: FLOW_LABEL_COLOR },
  },
  ...flowStartRules,
  {
    selector: 'edge.flow',
    style: {
      width: 1.6,
      opacity: 1,
      'line-color': FLOW_LINE_COLOR,
      'target-arrow-color': FLOW_LINE_COLOR,
      'line-opacity': 0.9,
      'line-style': 'solid',
      'curve-style': 'round-taxi',
      'taxi-direction': 'rightward',
      'taxi-turn': '50%',
      'taxi-turn-min-distance': 10,
      'taxi-radius': 10,
      'arrow-scale': 0.9,
    },
  },
  {
    selector: 'edge.flow.hovered',
    style: {
      label: 'data(display)',
      'z-index': 15,
      'font-size': 11,
      'min-zoomed-font-size': MIN_READABLE_FONT_SIZE,
      color: FLOW_LABEL_COLOR,
      'text-wrap': 'wrap',
      'text-max-width': '150px',
      'text-background-color': CANVAS_BACKGROUND,
      'text-background-opacity': 1,
      'text-background-padding': '3px',
      'text-background-shape': 'roundrectangle',
      width: 2.5,
      'line-color': FOCUS_COLOR,
      'target-arrow-color': FOCUS_COLOR,
    },
  },
  { selector: '.hidden', style: { display: 'none' } },
  { selector: '.dimmed, .faded', style: { opacity: 0.12 } },
  { selector: 'node.match', style: { 'border-width': 3, 'border-color': FOCUS_COLOR } },
  { selector: 'node.focused', style: { 'border-width': 3, 'border-color': FOCUS_COLOR, 'z-index': 10 } },
  {
    selector: 'edge.focus-edge',
    style: { width: 2.5, opacity: 1, 'line-color': FOCUS_COLOR, 'target-arrow-color': FOCUS_COLOR, 'z-index': 10 },
  },
]

// Structure view (drawn on canvas by StructureGraph), styled after Obsidian's graph.
export const SECTION_COLOR = '#8fa3b6'
export const STRUCTURE_EDGE_COLOR = '#4d6074'
export const CONTAINS_EDGE_COLOR = '#334250'
export const STRUCTURE_ACCENT = '#ec3d9c'
export const STRUCTURE_LABEL_COLOR = '#c2cfdb'
