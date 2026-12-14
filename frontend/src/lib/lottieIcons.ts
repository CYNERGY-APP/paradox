// Animated icon set (Lordicon "wired outline" Lottie files in src/assets/icons/animations).
// Use them anywhere Vuetify accepts an icon as `lottie:<name>`, for example `lottie:trash`.
// The files are rendered exactly as supplied, with their own colours and stroke widths.

const FILES = {
  'arrow-left': 'wired-outline-2753-arrow-left',
  'arrows-expand': 'wired-outline-71-arrows-expand',
  check: 'wired-outline-37-check',
  'chevron-right': 'wired-outline-31-chevron-right',
  clock: 'wired-outline-2601-clock-speed',
  cross: 'wired-outline-38-cross',
  'eye-close': 'wired-outline-1583-eye-close',
  'file-magnifier': 'wired-outline-3789-file-magnifier',
  'file-text': 'wired-outline-3819-file-text',
  link: 'wired-outline-11-link',
  magnifier: 'wired-outline-19-magnifier',
  'magnifier-minus': 'wired-outline-67-magnifier-minus',
  'magnifier-plus': 'wired-outline-65-magnifier-plus',
  network: 'wired-outline-26-network',
  'network-alt': 'wired-outline-1307-network-alt',
  pencil: 'wired-outline-35-pencil-hover-circle',
  play: 'wired-outline-29-play-circle-hover-pinch',
  plus: 'wired-outline-48-plus',
  shuffle: 'wired-outline-229-arrows-shuffle-alt',
  sitemap: 'wired-outline-997-sitemap',
  stop: 'wired-outline-258-stop-circle-hover-pinch',
  trash: 'wired-outline-185-trash-bin',
  warning: 'wired-outline-1140-warning-triangle',
} as const

export type LottieIconName = keyof typeof FILES

interface LottieMarker {
  cm: string
  tm: number
  dr: number
}

export interface LottieData {
  markers?: LottieMarker[]
  [key: string]: unknown
}

export interface Segment {
  from: number
  to: number
}

// Each file is its own chunk, so a page only downloads the icons it shows.
const loaders = import.meta.glob<LottieData>('../assets/icons/animations/*.json', { import: 'default' })
const cache = new Map<string, Promise<LottieData>>()

/** Loads an icon. Callers get their own copy because lottie-web writes into the data it plays. */
export async function loadIcon(name: string): Promise<LottieData> {
  const file = FILES[name as LottieIconName]
  const loader = file ? loaders[`../assets/icons/animations/${file}.json`] : undefined
  if (!loader) throw new Error(`Unknown lottie icon "${name}"`)
  if (!cache.has(name)) cache.set(name, loader())
  return structuredClone(await cache.get(name)!)
}

function marker(data: LottieData, test: (name: string) => boolean): Segment | null {
  const found = data.markers?.find((item) => test(item.cm))
  return found ? { from: found.tm, to: found.tm + found.dr } : null
}

/** The animation played when the icon's control is hovered or focused. */
export const hoverSegment = (data: LottieData) => marker(data, (name) => name.startsWith('default:'))

/** The animation played once when a standalone icon appears. */
export const revealSegment = (data: LottieData) => marker(data, (name) => name === 'in-reveal')
