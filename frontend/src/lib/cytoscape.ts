import cytoscape, { type LayoutOptions } from 'cytoscape'
import dagre from 'cytoscape-dagre'

cytoscape.use(dagre)

export type LayoutKind = 'structure' | 'overview' | 'focus' | 'flow'
// The overview (RadialOverview) and structure (StructureGraph) views are not drawn by Cytoscape.
export type CanvasLayout = Exclude<LayoutKind, 'overview' | 'structure'>

// Layouts size nodes by their labels so text does not overlap.
const LAYOUTS: Record<CanvasLayout, LayoutOptions> = {
  // Focused file's directives → shared terms → directives elsewhere, left to right.
  focus: {
    name: 'dagre',
    rankDir: 'LR',
    nodeSep: 10,
    rankSep: 180,
    nodeDimensionsIncludeLabels: true,
    animate: false,
  } as LayoutOptions,
  // The flow from its start, left to right: one column per step.
  flow: {
    name: 'dagre',
    rankDir: 'LR',
    // Boxes have a fixed size with the name inside, so spacing alone sets the grid.
    nodeSep: 14,
    rankSep: 72,
    nodeDimensionsIncludeLabels: false,
    animate: false,
  } as LayoutOptions,
}

// The lowest zoom a fit may use. Directive labels need 0.9 to stay readable; flow boxes hold
// their names in a larger font, so they stay readable a little further out.
const MIN_FIT_ZOOM: Record<CanvasLayout, number> = { focus: 0.9, flow: 0.75 }

export function minFitZoom(kind: CanvasLayout): number {
  return MIN_FIT_ZOOM[kind]
}

// Elements a layout leaves where it puts their ends. Conflict lines on the flow join files at any
// step, so they must not pull files out of their step's column.
const LAYOUT_EXCLUDES: Record<CanvasLayout, string | null> = { focus: null, flow: 'edge.conflict' }

export function layoutExcludes(kind: CanvasLayout): string | null {
  return LAYOUT_EXCLUDES[kind]
}

export function layoutFor(kind: CanvasLayout): LayoutOptions {
  return LAYOUTS[kind]
}

export default cytoscape
