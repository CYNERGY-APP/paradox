export interface SourceLine {
  number: number
  text: string
  highlighted: boolean
}

export type MarkdownLineKind = 'frontmatter' | 'code' | 'heading' | 'quote' | 'text'

const FENCE = /^ {0,3}(`{3,}|~{3,})/
const HEADING = /^ {0,3}#{1,6}(\s|$)/
const QUOTE = /^ {0,3}>/

/** Splits file content into lines, without the empty line after a trailing newline. */
export function splitLines(content: string): string[] {
  const lines = content.replace(/\r\n?/g, '\n').split('\n')
  return lines.length > 1 && lines.at(-1) === '' ? lines.slice(0, -1) : lines
}

/** Classifies each line for source-view colouring. Only whole-line constructs, no inline Markdown. */
export function markdownLineKinds(lines: readonly string[]): MarkdownLineKind[] {
  let inFrontmatter = lines[0] === '---'
  let fence: string | null = null
  return lines.map((line, index): MarkdownLineKind => {
    if (inFrontmatter) {
      if (index > 0 && (line === '---' || line === '...')) inFrontmatter = false
      return 'frontmatter'
    }
    const marker = FENCE.exec(line)?.[1]
    if (fence) {
      // A fence closes on the same character, at least as long as the opener.
      if (marker && marker[0] === fence[0] && marker.length >= fence.length) fence = null
      return 'code'
    }
    if (marker) {
      fence = marker
      return 'code'
    }
    if (HEADING.test(line)) return 'heading'
    if (QUOTE.test(line)) return 'quote'
    return 'text'
  })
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
