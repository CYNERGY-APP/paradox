import cytoscape, { type LayoutOptions } from 'cytoscape'
import dagre from 'cytoscape-dagre'

cytoscape.use(dagre)

export type LayoutKind = 'structure' | 'overview' | 'focus'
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
}

export function layoutFor(kind: CanvasLayout): LayoutOptions {
  return LAYOUTS[kind]
}

export default cytoscape
