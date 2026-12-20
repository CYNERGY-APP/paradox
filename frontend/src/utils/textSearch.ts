export interface SearchOptions {
  matchCase: boolean
  wholeWord: boolean
  regex: boolean
}

/** A match within one line; `line` is 0-based, `start`/`end` are character offsets. */
export interface TextMatch {
  line: number
  start: number
  end: number
}

export interface LineMatch {
  start: number
  end: number
  /** Position of the match in the whole-file match list. */
  index: number
}

export interface Segment {
  text: string
  /** Whole-file match index, or null for text between matches. */
  match: number | null
}

/** Stops broad patterns such as `.` from rendering tens of thousands of highlights. */
export const MAX_MATCHES = 2000

const escapeRegExp = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/** Returns null for an empty query. Throws SyntaxError when a regex query is invalid. */
export function buildPattern(query: string, options: SearchOptions): RegExp | null {
  if (!query) return null
  const source = options.regex ? query : escapeRegExp(query)
  // Lookarounds instead of \b, so whole-word also works for queries that start or end with punctuation.
  const bounded = options.wholeWord ? `(?<!\\w)(?:${source})(?!\\w)` : source
  return new RegExp(bounded, options.matchCase ? 'g' : 'gi')
}

/** Searches each line separately, so a match never spans lines. */
export function findMatches(lines: readonly string[], pattern: RegExp): TextMatch[] {
  const matches: TextMatch[] = []
  for (const [line, text] of lines.entries()) {
    for (const found of text.matchAll(pattern)) {
      // Zero-length matches (`^`, `a*`) have nothing to highlight.
      if (!found[0]) continue
      matches.push({ line, start: found.index, end: found.index + found[0].length })
      if (matches.length >= MAX_MATCHES) return matches
    }
  }
  return matches
}

/** Groups matches by line, keeping each one's whole-file index. */
export function matchesByLine(matches: readonly TextMatch[]): Map<number, LineMatch[]> {
  const byLine = new Map<number, LineMatch[]>()
  matches.forEach(({ line, start, end }, index) => {
    const entry = { start, end, index }
    const existing = byLine.get(line)
    if (existing) existing.push(entry)
    else byLine.set(line, [entry])
  })
  return byLine
}

/** Splits a line into plain and matched pieces. `matches` must be sorted and non-overlapping. */
export function segmentLine(text: string, matches: readonly LineMatch[]): Segment[] {
  const segments: Segment[] = []
  let cursor = 0
  for (const { start, end, index } of matches) {
    if (start > cursor) segments.push({ text: text.slice(cursor, start), match: null })
    segments.push({ text: text.slice(start, end), match: index })
    cursor = end
  }
  if (cursor < text.length) segments.push({ text: text.slice(cursor), match: null })
  return segments
}
