export interface SourceLine {
  number: number
  text: string
  highlighted: boolean
}

/** Returns lines from..to (1-based, inclusive) plus `context` lines on each side. */
export function sourceExcerpt(content: string, from: number, to: number, context = 2): SourceLine[] {
  const lines = content.split('\n')
  const start = Math.max(1, from - context)
  const end = Math.min(lines.length, to + context)
  return lines.slice(start - 1, end).map((text, index) => {
    const number = start + index
    return { number, text, highlighted: number >= from && number <= to }
  })
}
