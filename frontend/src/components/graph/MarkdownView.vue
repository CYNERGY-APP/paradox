<template>
  <div ref="root" class="rendered">
    <pre v-if="rendered.frontmatter" ref="frontmatter" class="frontmatter" aria-label="Frontmatter"><code>{{ rendered.frontmatter }}</code></pre>
    <!-- Sanitized in renderMarkdown. -->
    <article ref="article" class="markdown" v-html="rendered.html" />
    <!-- Conflict marks are drawn over the blocks, so the sanitized HTML is never rewritten. -->
    <div
      v-for="(bar, index) in bars"
      :key="index"
      class="mark-bar"
      :class="[`marked-${bar.verdict}`, { 'marked-active': bar.active }]"
      :style="{ top: `${bar.top}px`, height: `${bar.height}px`, left: `${left}px`, width: `${width}px` }"
      aria-hidden="true"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { renderMarkdown } from '@/lib/markdown'
import type { LineMark } from '@/utils/conflicts'
import { MAX_MATCHES } from '@/utils/textSearch'

const props = defineProps<{
  content: string
  pattern: RegExp | null
  /** 0-based index of the selected match. */
  current: number
  /** Lines of directives in conflict, marked beside the blocks that hold them. */
  marks?: LineMark[]
}>()
const emit = defineEmits<{ matches: [count: number] }>()

// Registry names are global to the page; only one preview dialog exists at a time.
const MATCH = 'preview-match'
const CURRENT = 'preview-current'
// Highlights paint ranges without touching the DOM, so the sanitized HTML is never rewritten.
const supported = typeof CSS !== 'undefined' && 'highlights' in CSS

const root = ref<HTMLElement | null>(null)
const rendered = computed(() => renderMarkdown(props.content))
let ranges: Range[] = []

watch([rendered, () => props.pattern], findRanges, { flush: 'post', immediate: true })
watch(() => props.current, showCurrent)
onBeforeUnmount(clearHighlights)

/** Matches are found per text node, so a match never spans formatting such as **bold** edges. */
function textRanges(container: HTMLElement, pattern: RegExp): Range[] {
  const found: Range[] = []
  const walker = document.createTreeWalker(container, NodeFilter.SHOW_TEXT)
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    for (const match of (node.textContent ?? '').matchAll(pattern)) {
      if (!match[0]) continue
      const range = document.createRange()
      range.setStart(node, match.index)
      range.setEnd(node, match.index + match[0].length)
      found.push(range)
      if (found.length >= MAX_MATCHES) return found
    }
  }
  return found
}

function findRanges() {
  ranges = root.value && props.pattern ? textRanges(root.value, props.pattern) : []
  if (supported) CSS.highlights.set(MATCH, new Highlight(...ranges))
  emit('matches', ranges.length)
  showCurrent()
}

function showCurrent() {
  const range = ranges[props.current]
  if (supported) CSS.highlights.set(CURRENT, new Highlight(...(range ? [range] : [])))
  range?.startContainer.parentElement?.scrollIntoView({ block: 'center' })
}

function clearHighlights() {
  if (!supported) return
  CSS.highlights.delete(MATCH)
  CSS.highlights.delete(CURRENT)
}

const frontmatter = ref<HTMLElement | null>(null)
const article = ref<HTMLElement | null>(null)

/**
 * The block holding a line (1-based): the last block starting at or before it. Rendered Markdown has
 * no line-level layout, so a note sits beside the paragraph, list or heading that contains its line.
 */
function lineElement(line: number): HTMLElement | null {
  const anchors = [...(article.value?.querySelectorAll<HTMLElement>(':scope > [data-line]') ?? [])]
  const anchor = anchors.filter((candidate) => Number(candidate.dataset.line) <= line).at(-1)
  if (!anchor) return frontmatter.value ?? (anchors[0]?.nextElementSibling as HTMLElement | null) ?? null
  return (anchor.nextElementSibling as HTMLElement | null) ?? anchor
}

interface Bar {
  top: number
  height: number
  verdict: LineMark['verdict']
  active: boolean
}
const bars = ref<Bar[]>([])
const left = ref(0)
const width = ref(0)
const BAR_GAP_PX = 10

function placeBars() {
  const container = root.value
  if (!container) return
  const origin = container.getBoundingClientRect()
  const text = article.value?.getBoundingClientRect()
  if (!text) return
  // The bar sits just left of the text and the tint covers the text column.
  left.value = text.left - origin.left - BAR_GAP_PX
  width.value = text.width + BAR_GAP_PX * 2
  // Active marks are drawn last so they sit on top of a neighbour sharing the block.
  const ordered = [...(props.marks ?? [])].sort((a, b) => Number(a.active) - Number(b.active))
  bars.value = ordered.flatMap((mark) => {
    const first = lineElement(mark.from)?.getBoundingClientRect()
    const last = lineElement(mark.to)?.getBoundingClientRect()
    if (!first || !last) return []
    const top = first.top - origin.top - BAR_GAP_PX / 2
    return [{ top, height: Math.max(last.bottom - first.top, 4) + BAR_GAP_PX, verdict: mark.verdict, active: mark.active }]
  })
}

// Blocks move when the text reflows, for example when the dialog is resized or an image loads.
let observer: ResizeObserver | null = null
onMounted(() => {
  observer = new ResizeObserver(placeBars)
  if (root.value) observer.observe(root.value)
})
onBeforeUnmount(() => observer?.disconnect())
watch([rendered, () => props.marks], () => nextTick(placeBars), { flush: 'post' })

defineExpose({ lineElement })
</script>

<!-- ::highlight() paints text nodes inside the injected HTML, which scoped styles cannot reach. -->
<style>
::highlight(preview-match) {
  background-color: rgba(var(--v-theme-warning), 0.3);
}
::highlight(preview-current) {
  color: #fff;
  background-color: rgba(var(--v-theme-primary), 0.75);
}
</style>

<style scoped>
.rendered {
  position: relative;
  padding: 20px 28px 28px;
}
/* Drawn over the text, so it must never catch clicks or text selection. */
.mark-bar {
  position: absolute;
  pointer-events: none;
  border-radius: 3px;
  background: rgba(var(--mark), 0.06);
  box-shadow: inset 2px 0 0 rgba(var(--mark), 0.6);
}
.mark-bar.marked-active {
  background: rgba(var(--mark), 0.14);
  box-shadow: inset 3px 0 0 rgb(var(--mark));
}
.marked-conflict {
  --mark: var(--v-theme-error);
}
.marked-possible {
  --mark: var(--v-theme-warning);
}
.frontmatter {
  font-size: 12px;
  background: rgba(0, 0, 0, 0.35);
  border-left: 3px solid rgba(var(--v-theme-primary), 0.6);
  border-radius: 4px;
  padding: 8px 12px;
  margin-bottom: 20px;
  overflow-x: auto;
}

/* Rendered Markdown. The HTML is injected, so every rule needs :deep. */
.markdown {
  max-width: 80ch;
  font-size: 0.9375rem;
  line-height: 1.65;
  word-wrap: break-word;
}
/* The first block follows its empty line anchor. */
.markdown :deep(> :first-child),
.markdown :deep(> [data-line]:first-child + *) {
  margin-top: 0;
}
.markdown :deep(h1),
.markdown :deep(h2),
.markdown :deep(h3),
.markdown :deep(h4),
.markdown :deep(h5),
.markdown :deep(h6) {
  line-height: 1.3;
  font-weight: 600;
  margin: 1.6em 0 0.6em;
}
.markdown :deep(h1) {
  font-size: 1.6rem;
}
.markdown :deep(h2) {
  font-size: 1.3rem;
  padding-bottom: 0.3em;
  border-bottom: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}
.markdown :deep(h3) {
  font-size: 1.1rem;
}
.markdown :deep(h4),
.markdown :deep(h5),
.markdown :deep(h6) {
  font-size: 1rem;
}
.markdown :deep(p),
.markdown :deep(ul),
.markdown :deep(ol),
.markdown :deep(blockquote),
.markdown :deep(pre),
.markdown :deep(table) {
  margin: 0 0 1em;
}
.markdown :deep(ul),
.markdown :deep(ol) {
  padding-left: 1.6em;
}
.markdown :deep(li + li) {
  margin-top: 0.25em;
}
.markdown :deep(li > ul),
.markdown :deep(li > ol) {
  margin: 0.25em 0 0;
}
.markdown :deep(a) {
  color: rgb(var(--v-theme-primary));
}
.markdown :deep(blockquote) {
  border-left: 3px solid rgba(255, 255, 255, 0.3);
  padding-left: 12px;
  opacity: 0.85;
}
.markdown :deep(code) {
  font-size: 0.85em;
  background: rgba(0, 0, 0, 0.35);
  border-radius: 4px;
  padding: 0.15em 0.4em;
}
.markdown :deep(pre) {
  background: rgba(0, 0, 0, 0.35);
  border-radius: 4px;
  padding: 10px 12px;
  overflow-x: auto;
}
/* Long lines wrap instead of scrolling: macOS hides the scrollbar, so a scrolled line looked cut off. */
.markdown :deep(pre code) {
  background: none;
  padding: 0;
  font-size: 12px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.markdown :deep(table) {
  border-collapse: collapse;
  display: block;
  overflow-x: auto;
}
.markdown :deep(th),
.markdown :deep(td) {
  border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  padding: 6px 10px;
  text-align: left;
}
.markdown :deep(th) {
  background: rgba(255, 255, 255, 0.05);
}
.markdown :deep(hr) {
  border: none;
  border-top: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  margin: 1.5em 0;
}
.markdown :deep(img) {
  max-width: 100%;
}
</style>
