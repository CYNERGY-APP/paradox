import type { StylesheetJson } from 'cytoscape'
import type { DocumentKind, Modality } from '@/types/api'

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

const TEXT_COLOR = '#e3eaf1'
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
