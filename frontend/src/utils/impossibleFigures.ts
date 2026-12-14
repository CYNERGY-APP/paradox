// Line-art "impossible" figures for the page background, drawn in isometric projection.
//
// A figure is a stack of unit cubes. Their visible sides are painted back to front onto the
// isometric triangle grid, and a line is drawn wherever two neighbouring triangles belong to
// different surfaces. That gives hidden-line removal for free. Impossible figures paint some cubes
// again out of depth order, and "joints" declare which surfaces of two beams should read as one
// continuous surface even though they lie on different planes in 3D.

type Vector3 = readonly [number, number, number]
export type Side = 'top' | 'right' | 'left'

export interface Figure {
  /** SVG path data for every line of the figure. */
  path: string
  /** Filled area of every visible face, grouped by which way the face points. */
  faces: Record<Side, string>
  center: readonly [number, number]
  /** Half of the larger side of the bounding box. */
  extent: number
}

interface Block {
  at: Vector3
  size: Vector3
  /** Surfaces only merge with surfaces of the same beam, or of a beam joined to it. */
  beam: number
  sides?: readonly Side[]
}

/** Blocks in one layer are painted in depth order; layers are painted one after another. */
interface Scene {
  layers: Block[][]
  /** `[a, b, shift]`: a plane at `c` in beam `a` continues as the plane at `c + shift` in beam `b`. */
  joints?: ReadonlyArray<readonly [number, number, number]>
}

interface Surface {
  side: Side
  plane: number
  beam: number
}

const ALL_SIDES: readonly Side[] = ['top', 'right', 'left']
const SIDE_AXIS: Record<Side, number> = { right: 0, left: 1, top: 2 }
const ISO_COS = Math.cos(Math.PI / 6)

// Grid point (a, b) = a·u + b·v, where u and v are the projected x and y axes. A cube corner
// (x, y, z) lands on (x - z, y - z). Each grid cell splits along its (1, 1) diagonal into triangle
// 0 (below the diagonal) and triangle 1 (above it).
const toScreen = (a: number, b: number): readonly [number, number] => [(a - b) * ISO_COS, (a + b) / 2]
const triangleKey = (i: number, j: number, k: number) => `${i},${j},${k}`

function sideTriangles([x, y, z]: Vector3, side: Side): Array<[number, number, number]> {
  if (side === 'top') return [[x - z - 1, y - z - 1, 0], [x - z - 1, y - z - 1, 1]]
  if (side === 'right') return [[x - z, y - z, 0], [x - z, y - z - 1, 1]]
  return [[x - z, y - z, 1], [x - z - 1, y - z, 0]]
}

const sidePlane = ([x, y, z]: Vector3, side: Side) => (side === 'top' ? z + 1 : side === 'right' ? x + 1 : y + 1)

// A block's cubes, each with only the sides on the block's outer surface, so repainting a block
// never exposes the faces between its own cubes.
const blockCubes = ({ at, size, beam, sides = ALL_SIDES }: Block) =>
  Array.from({ length: size[0] * size[1] * size[2] }, (_, index) => {
    const offset = [index % size[0], Math.floor(index / size[0]) % size[1], Math.floor(index / (size[0] * size[1]))]
    const outer = sides.filter((side) => offset[SIDE_AXIS[side]] === size[SIDE_AXIS[side]] - 1)
    return { cube: [at[0] + offset[0], at[1] + offset[1], at[2] + offset[2]] as Vector3, beam, sides: outer }
  })

function paint(scene: Scene) {
  const surfaces = new Map<string, Surface>()
  for (const layer of scene.layers) {
    const cubes = layer.flatMap(blockCubes).sort((p, q) => p.cube[0] + p.cube[1] + p.cube[2] - (q.cube[0] + q.cube[1] + q.cube[2]))
    for (const { cube, beam, sides } of cubes) {
      for (const side of sides) {
        const plane = sidePlane(cube, side)
        for (const [i, j, k] of sideTriangles(cube, side)) surfaces.set(triangleKey(i, j, k), { side, plane, beam })
      }
    }
  }
  return surfaces
}

function sameSurface(first: Surface, second: Surface, joints: Scene['joints'] = []) {
  if (first.side !== second.side) return false
  const joint = joints.find(([a, b]) => (a === first.beam && b === second.beam) || (a === second.beam && b === first.beam))
  const shift = !joint ? 0 : joint[0] === first.beam ? joint[2] : -joint[2]
  return second.plane - first.plane === shift
}

type Segment = readonly [readonly [number, number], readonly [number, number]]

// The three edges of each triangle, with the triangle on the other side of each edge.
function triangleEdges(i: number, j: number, k: number): Array<{ segment: Segment; neighbour: string }> {
  if (k === 0) {
    return [
      { segment: [[i, j], [i + 1, j]], neighbour: triangleKey(i, j - 1, 1) },
      { segment: [[i + 1, j], [i + 1, j + 1]], neighbour: triangleKey(i + 1, j, 1) },
      { segment: [[i, j], [i + 1, j + 1]], neighbour: triangleKey(i, j, 1) },
    ]
  }
  return [
    { segment: [[i, j + 1], [i + 1, j + 1]], neighbour: triangleKey(i, j + 1, 0) },
    { segment: [[i, j], [i, j + 1]], neighbour: triangleKey(i - 1, j, 0) },
    { segment: [[i, j], [i + 1, j + 1]], neighbour: triangleKey(i, j, 0) },
  ]
}

// Joins unit segments that continue each other along the same grid line into one long segment.
function mergeSegments(segments: Segment[]): Segment[] {
  const lines = new Map<string, Array<[number, number]>>()
  for (const [[a0, b0], [a1, b1]] of segments) {
    const direction = a1 - a0 === 0 ? 'b' : b1 - b0 === 0 ? 'a' : 'd'
    const offset = direction === 'b' ? a0 : direction === 'a' ? b0 : a0 - b0
    const [from, to] = direction === 'b' ? [b0, b1] : [a0, a1]
    const key = `${direction}:${offset}`
    lines.set(key, [...(lines.get(key) ?? []), [Math.min(from, to), Math.max(from, to)]])
  }
  return [...lines.entries()].flatMap(([key, spans]) => {
    const [direction, offsetText] = key.split(':')
    const offset = Number(offsetText)
    const point = (t: number): readonly [number, number] =>
      direction === 'b' ? [offset, t] : direction === 'a' ? [t, offset] : [t, t - offset]
    const sorted = [...spans].sort((p, q) => p[0] - q[0])
    const runs = sorted.reduce<Array<[number, number]>>((merged, [start, end]) => {
      const last = merged[merged.length - 1]
      if (last && start <= last[1]) last[1] = Math.max(last[1], end)
      else merged.push([start, end])
      return merged
    }, [])
    return runs.map(([start, end]): Segment => [point(start), point(end)])
  })
}

const triangleCorners = (i: number, j: number, k: number): Array<readonly [number, number]> =>
  k === 0 ? [[i, j], [i + 1, j], [i + 1, j + 1]] : [[i, j], [i + 1, j + 1], [i, j + 1]]

const format = (value: number) => Number(value.toFixed(3))

// One path per side; triangles of the same path share edges, so they fill without seams.
function facePaths(surfaces: Map<string, Surface>): Record<Side, string> {
  const paths: Record<Side, string[]> = { top: [], right: [], left: [] }
  for (const [key, { side }] of surfaces) {
    const [i, j, k] = key.split(',').map(Number)
    const corners = triangleCorners(i, j, k).map(([a, b]) => toScreen(a, b))
    paths[side].push(`M${corners.map(([x, y]) => `${format(x)} ${format(y)}`).join('L')}Z`)
  }
  return { top: paths.top.join(''), right: paths.right.join(''), left: paths.left.join('') }
}

function draw(scene: Scene): Figure {
  const surfaces = paint(scene)
  const segments = [...surfaces.entries()].flatMap(([key, surface]) => {
    const [i, j, k] = key.split(',').map(Number)
    return triangleEdges(i, j, k)
      .filter(({ neighbour }) => {
        const other = surfaces.get(neighbour)
        if (!other) return true
        // Each shared edge is seen from both triangles; keep it once.
        return key < neighbour && !sameSurface(surface, other, scene.joints)
      })
      .map(({ segment }) => segment)
  })
  const lines = mergeSegments(segments).map(([start, end]) => [toScreen(...start), toScreen(...end)] as const)
  const xs = lines.flatMap(([[x0], [x1]]) => [x0, x1])
  const ys = lines.flatMap(([[, y0], [, y1]]) => [y0, y1])
  const [minX, maxX, minY, maxY] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)]
  return {
    faces: facePaths(surfaces),
    path: lines.map(([[x0, y0], [x1, y1]]) => `M${format(x0)} ${format(y0)}L${format(x1)} ${format(y1)}`).join(''),
    center: [(minX + maxX) / 2, (minY + maxY) / 2],
    extent: Math.max(maxX - minX, maxY - minY) / 2,
  }
}

// ---------------------------------------------------------------------------------------------
// Building blocks

const block = (at: Vector3, size: Vector3, beam = 0, sides?: readonly Side[]): Block => ({ at, size, beam, sides })
const cube = (at: Vector3, beam = 0, sides?: readonly Side[]) => block(at, [1, 1, 1], beam, sides)
const add = (p: Vector3, q: Vector3): Vector3 => [p[0] + q[0], p[1] + q[1], p[2] + q[2]]
const scale = (p: Vector3, factor: number): Vector3 => [p[0] * factor, p[1] * factor, p[2] * factor]

type Move = readonly [axis: 0 | 1 | 2, length: number]
const unit = (axis: number): Vector3 => [axis === 0 ? 1 : 0, axis === 1 ? 1 : 0, axis === 2 ? 1 : 0]

/** Beams of width `width` following `moves` from `start`; beam `i` runs from corner `i` to corner `i + 1`. */
function beamPath(moves: readonly Move[], width = 1, start: Vector3 = [0, 0, 0], firstBeam = 0) {
  const corners = moves.reduce<Vector3[]>((points, [axis, length]) => [...points, add(points[points.length - 1], scale(unit(axis), length))], [start])
  const blocks = moves.map((_, index) => {
    const [from, to] = [corners[index], corners[index + 1]]
    const at: Vector3 = [Math.min(from[0], to[0]), Math.min(from[1], to[1]), Math.min(from[2], to[2])]
    const size: Vector3 = [0, 1, 2].map((axis) => Math.abs(to[axis] - from[axis]) + width) as unknown as Vector3
    return block(at, size, firstBeam + index)
  })
  return { blocks, corners }
}

/**
 * Impossible loop: beams that only ever move towards the viewer (+x, +y, +z) and travel the same
 * distance along each axis, so the end projects onto the start. The first corner is painted again
 * on top, without the side facing along the first beam, so the end tucks in behind it.
 */
function impossibleLoop(moves: readonly Move[], width = 1, start: Vector3 = [0, 0, 0], firstBeam = 0): Scene {
  const { blocks, corners } = beamPath(moves, width, start, firstBeam)
  const drift = corners[corners.length - 1][0] - start[0]
  const lastBeam = firstBeam + moves.length - 1
  const hiddenSide: Side = moves[0][0] === 0 ? 'right' : moves[0][0] === 1 ? 'left' : 'top'
  const repaint = block(start, [width, width, width], firstBeam, ALL_SIDES.filter((side) => side !== hiddenSide))
  return { layers: [blocks, [repaint]], joints: [[lastBeam, firstBeam, -drift]] }
}

const merge = (...scenes: Scene[]): Scene => ({
  layers: scenes.flatMap((scene) => scene.layers),
  joints: scenes.flatMap((scene) => scene.joints ?? []),
})

/** Square or rectangular frame of beams lying flat (normal `axis`), with an inner hole. */
function flatFrame(at: Vector3, outer: readonly [number, number], width: number, axis: 0 | 1 | 2, beam = 0): Block[] {
  const [u, v] = [0, 1, 2].filter((other) => other !== axis)
  const cell = (du: number, dv: number, su: number, sv: number): Block => {
    const offset = [0, 0, 0]
    const size = [1, 1, 1]
    offset[u] = du
    offset[v] = dv
    size[u] = su
    size[v] = sv
    size[axis] = 1
    return block(add(at, offset as unknown as Vector3), size as unknown as Vector3, beam)
  }
  const [w, h] = outer
  return [
    cell(0, 0, w, width),
    cell(0, h - width, w, width),
    cell(0, width, width, h - 2 * width),
    cell(w - width, width, width, h - 2 * width),
  ]
}

/** Twelve beams along the edges of a cube of side `side`. */
function cubeFrame(side: number, width = 1, beam = 0): Block[] {
  const far = side - width
  const inner = side - 2 * width
  const edges: Array<[Vector3, Vector3]> = []
  for (const p of [0, far]) {
    for (const q of [0, far]) {
      edges.push([[width, p, q], [inner, width, width]])
      edges.push([[p, width, q], [width, inner, width]])
      edges.push([[p, q, 0], [width, width, side]])
    }
  }
  return edges.map(([at, size], index) => block(at, size, beam + index))
}

// ---------------------------------------------------------------------------------------------
// The figures

const penroseTriangle = (length: number, width = 1) => impossibleLoop([[0, length], [1, length], [2, length]], width)

// The back vertical beam is painted again in front of the front top corner it should pass behind.
function impossibleCube(): Scene {
  const frame = cubeFrame(6)
  const backVertical = frame.find(({ at, size }) => at[0] === 0 && at[1] === 0 && size[2] === 6)!
  return { layers: [frame, [backVertical]] }
}

const tripod = (): Scene => ({
  layers: [[block([0, 0, 0], [1, 1, 1]), block([1, 0, 0], [3, 1, 1], 1), block([0, 1, 0], [1, 3, 1], 2), block([0, 0, 1], [1, 1, 3], 3)]],
})

const jack = (): Scene => ({
  layers: [
    [
      block([-3, 0, 0], [3, 1, 1], 1),
      block([0, -3, 0], [1, 3, 1], 2),
      block([0, 0, -3], [1, 1, 3], 3),
      block([0, 0, 0], [1, 1, 1]),
      block([1, 0, 0], [3, 1, 1], 4),
      block([0, 1, 0], [1, 3, 1], 5),
      block([0, 0, 1], [1, 1, 3], 6),
    ],
  ],
})

const threeCubes = (): Scene => ({
  layers: [[block([2, 0, 0], [2, 2, 2], 1), block([0, 2, 0], [2, 2, 2], 2), block([0, 0, 2], [2, 2, 2], 3)]],
})

const cubeFlower = (): Scene => ({
  layers: [
    (
      [
        [2, 0, 0],
        [-2, 0, 0],
        [0, 2, 0],
        [0, -2, 0],
        [0, 0, 2],
        [0, 0, -2],
      ] as Vector3[]
    ).map((at, index) => block(at, [2, 2, 2], index)),
  ],
})

function cubeRing(side: number, step: number): Scene {
  const positions: Vector3[] = []
  for (let t = 0; t < side; t += step) {
    positions.push([t, 0, 0], [side, t, 0], [side - t, side, 0], [0, side - t, 0])
  }
  return { layers: [positions.map((at, index) => cube(at, index))] }
}

// Checkerboard of cubes with an empty middle.
function cubeChecker(width: number, depth: number, hole: number): Scene {
  const positions: Vector3[] = []
  const [holeX, holeY] = [(width - hole) / 2, (depth - hole) / 2]
  for (let x = 0; x < width; x++) {
    for (let y = 0; y < depth; y++) {
      const inHole = x >= holeX && x < holeX + hole && y >= holeY && y < holeY + hole
      if ((x + y) % 2 === 0 && !inHole) positions.push([x, y, 0])
    }
  }
  return { layers: [positions.map((at, index) => cube(at, index))] }
}

function cubeCross(arm: number): Scene {
  const positions: Vector3[] = [[0, 0, 0]]
  for (let t = 2; t <= arm; t += 2) positions.push([t, 0, 0], [-t, 0, 0], [0, t, 0], [0, -t, 0])
  return { layers: [positions.map((at, index) => cube(at, index))] }
}

// Penrose triangle made of separate cubes, one on every other step.
function cubeTriangle(length: number): Scene {
  const steps: Vector3[] = []
  for (let t = 0; t < length; t += 2) steps.push([t, 0, 0])
  for (let t = 0; t < length; t += 2) steps.push([length, t, 0])
  for (let t = 0; t < length; t += 2) steps.push([length, length, t])
  return { layers: [steps.map((at, index) => cube(at, index)), [cube([0, 0, 0], 0, ['top', 'left'])]] }
}

function staircase(height: number): Scene {
  const columns = Array.from({ length: height }, (_, index) => block([index, 0, 0], [1, 1, height - index], index))
  const steps = Array.from({ length: height - 1 }, (_, index) => block([0, index + 1, 0], [1, 1, height - index - 1], height + index))
  return { layers: [[...columns, ...steps]] }
}

const flatSquare = (): Scene => ({ layers: [flatFrame([0, 0, 0], [7, 7], 2, 2)] })
const flatRectangle = (): Scene => ({ layers: [flatFrame([0, 0, 0], [9, 5], 2, 2)] })
const standingSquare = (): Scene => ({ layers: [flatFrame([0, 0, 0], [7, 7], 2, 1)] })

// Two flat frames that pass over each other at one crossing and under at the other.
function wovenFrames(axis: 0 | 1 | 2): Scene {
  const first = flatFrame([0, 0, 0], [7, 7], 2, axis, 0)
  const offset: Vector3 = axis === 2 ? [4, 4, 1] : axis === 1 ? [4, 1, 4] : [1, 4, 4]
  const second = flatFrame(offset, [7, 7], 2, axis, 1)
  const [u, v] = [0, 1, 2].filter((other) => other !== axis)
  const overlapAt = [0, 0, 0]
  const overlapSize = [1, 1, 1]
  overlapAt[u] = 3
  overlapAt[v] = 5
  overlapSize[u] = 2
  overlapSize[v] = 2
  const recrossing = block(overlapAt as unknown as Vector3, overlapSize as unknown as Vector3, 0)
  return { layers: [first, second, [recrossing]] }
}

const doublePenrose = (): Scene => merge(penroseTriangle(5), impossibleLoop([[0, 5], [1, 5], [2, 5]], 1, [5, 0, 0], 10))

// Penrose triangle turning the other way round.
const invertedPenrose = (length: number) => impossibleLoop([[0, length], [2, length], [1, length]])

// Penrose triangle with a step cut into one side.
const notchedPenrose = () => impossibleLoop([[0, 4], [1, 2], [0, 2], [1, 4], [2, 6]])

// Loop that crosses over itself, like an infinity sign.
const impossibleBowtie = () => impossibleLoop([[0, 5], [2, 3], [1, 5], [2, 2]])

const penroseFrame = (): Scene => penroseTriangle(8, 2)

export const FIGURES: Figure[] = [
  penroseTriangle(5),
  penroseTriangle(7),
  penroseFrame(),
  doublePenrose(),
  invertedPenrose(5),
  notchedPenrose(),
  impossibleBowtie(),
  impossibleCube(),
  { layers: [cubeFrame(6)] },
  tripod(),
  jack(),
  threeCubes(),
  cubeFlower(),
  cubeRing(6, 2),
  cubeChecker(9, 7, 3),
  cubeCross(4),
  cubeTriangle(8),
  staircase(4),
  flatSquare(),
  flatRectangle(),
  standingSquare(),
  wovenFrames(2),
  wovenFrames(1),
].map(draw)
