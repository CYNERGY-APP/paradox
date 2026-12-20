import DOMPurify from 'dompurify'
import { marked } from 'marked'
// Analyzed files come from local folders and Git repositories, so the rendered HTML is untrusted
// and always goes through DOMPurify before it reaches the page.
const FRONTMATTER = /^---\r?\n([\s\S]*?)\r?\n---\r?\n?/
export interface RenderedMarkdown {
  /** The YAML block at the top of the file, without its `---` fences, or '' when there is none. */
  frontmatter: string
  html: string
}
// Links leave the app in a new tab, and the opened page gets no handle back to this one.
DOMPurify.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName === 'A' && node.getAttribute('href')) {
    node.setAttribute('target', '_blank')
    node.setAttribute('rel', 'noopener noreferrer')
  }
})
const countLines = (text: string) => text.split('\n').length - 1

/**
 * Each top-level block is preceded by an empty `<span data-line="N">` holding its first source line
 * (1-based), so callers can find where a line of the file appears on the page. The span has no
 * content, so it takes no space.
 */
export function renderMarkdown(source: string): RenderedMarkdown {
  const normalized = source.replace(/\r\n?/g, '\n')
  const match = FRONTMATTER.exec(normalized)
  const body = match ? normalized.slice(match[0].length) : normalized
  const tokens = marked.lexer(body, { gfm: true })
  let line = 1 + (match ? countLines(match[0]) : 0)
  const html = tokens
    .map((token) => {
      const start = line
      line += countLines(token.raw)
      if (token.type === 'space') return ''
      // Each block is parsed alone, so it gets the file's link definitions for [text][ref] links.
      const block = marked.parser(Object.assign([token], { links: tokens.links }), { async: false, gfm: true })
      // Link definitions render nothing, and an anchor needs a block to point at.
      return block.trim() ? `<span data-line="${start}"></span>${block}` : ''
    })
    .join('')
  return { frontmatter: match?.[1] ?? '', html: DOMPurify.sanitize(html) }
}
