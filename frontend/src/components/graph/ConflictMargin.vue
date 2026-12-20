<template>
  <div ref="root" class="margin" :style="{ minHeight: `${height}px` }" role="list" aria-label="Conflicts in this file">
    <article
      v-for="(note, index) in notes"
      :key="note.directive.id"
      role="listitem"
      class="note"
      :class="[`verdict-${note.verdict}`, { active: note.directive.id === activeId, placed: tops.length === notes.length }]"
      :style="{ top: `${tops[index] ?? 0}px` }"
    >
      <button
        type="button"
        class="own"
        :aria-label="`${lineLabel(note.directive)}, ${label(note.directive)}. Show in file`"
        @click="emit('select', note.directive)"
      >
        <span class="dot" aria-hidden="true" />
        <span class="lines">{{ lineLabel(note.directive) }}</span>
        <span class="action">{{ label(note.directive) }}</span>
      </button>
      <ul class="references" :aria-label="`Conflicts with ${note.references.length} ${plural(note.references.length)}`">
        <li v-for="reference in visible(note)" :key="reference.conflictId">
          <button
            type="button"
            class="reference"
            :class="`verdict-${reference.verdict}`"
            :title="`${CONFLICT_VERDICT_STYLE[reference.verdict].label} · ${CONFLICT_KIND_LABELS[reference.kind]}\n${reference.directive.document_path}:${reference.directive.line_start}\n${label(reference.directive)}`"
            @click="emit('open', reference.directive)"
          >
            <span class="dot" aria-hidden="true" />
            <span class="file">{{ fileLabel(reference.directive) }}</span>
            <span class="line">{{ lineLabel(reference.directive) }}</span>
            <v-icon icon="lottie:chevron-right" :size="ICON_SIZE.crumb" class="go" aria-hidden="true" />
          </button>
        </li>
      </ul>
      <button
        v-if="note.references.length > PREVIEW_COUNT"
        type="button"
        class="more"
        :aria-expanded="expanded.has(note.directive.id)"
        @click="toggleMore(note)"
      >
        {{ expanded.has(note.directive.id) ? 'Show fewer' : `${note.references.length - PREVIEW_COUNT} more` }}
      </button>
    </article>
  </div>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ICON_SIZE } from '@/config/iconSizes'
import { CONFLICT_KIND_LABELS, CONFLICT_VERDICT_STYLE } from '@/lib/graphStyle'
import { humanize } from '@/utils/graph'
import type { ConflictNote } from '@/utils/conflicts'
import type { Directive } from '@/types/api'

const props = defineProps<{
  notes: ConflictNote[]
  documentId: number
  /** Directive id of the selected note, which is drawn level with its line. */
  activeId: number | null
  /** The element showing a line (1-based) of the file, which a note is placed beside. */
  anchor: (line: number) => HTMLElement | null
  /** The file view; the notes are placed again whenever it changes size. */
  content: HTMLElement | null
}>()

const emit = defineEmits<{
  /** A note's own line was clicked. */
  select: [directive: Directive]
  /** A conflicting directive was clicked, possibly in another file. */
  open: [directive: Directive]
}>()

const NOTE_GAP_PX = 8
// References beyond this are behind "N more", so one busy directive does not push every note down.
const PREVIEW_COUNT = 4

const root = ref<HTMLElement | null>(null)
const tops = ref<number[]>([])
const height = ref(0)
const expanded = ref(new Set<number>())

const plural = (count: number) => (count === 1 ? 'directive' : 'directives')
const label = (directive: Directive) => humanize(directive.action)
const lineLabel = (directive: Directive) =>
  directive.line_end > directive.line_start ? `L${directive.line_start}–${directive.line_end}` : `L${directive.line_start}`
const fileLabel = (directive: Directive) =>
  directive.document_id === props.documentId ? 'This file' : directive.document_path.split('/').at(-1)!

function visible(note: ConflictNote) {
  return expanded.value.has(note.directive.id) ? note.references : note.references.slice(0, PREVIEW_COUNT)
}

function toggleMore(note: ConflictNote) {
  const next = new Set(expanded.value)
  if (!next.delete(note.directive.id)) next.add(note.directive.id)
  expanded.value = next
}

/**
 * Places each note level with its line, like comments in a word processor. Notes that would overlap
 * are pushed down. The active note stays level with its line, and the notes above it move up.
 */
function layout() {
  const container = root.value
  if (!container) return
  const cards = [...container.children] as HTMLElement[]
  if (cards.length !== props.notes.length) return
  const origin = container.getBoundingClientRect().top
  const heights = cards.map((card) => card.offsetHeight)
  const wanted = props.notes.map((note) => {
    const element = props.anchor(note.directive.line_start)
    return element ? element.getBoundingClientRect().top - origin : 0
  })
  const placed = wanted.map(() => 0)
  const pushDown = (from: number) => {
    for (let index = from; index < placed.length; index++) {
      const floor = index ? placed[index - 1]! + heights[index - 1]! + NOTE_GAP_PX : 0
      placed[index] = Math.max(wanted[index]!, floor)
    }
  }
  const active = props.notes.findIndex((note) => note.directive.id === props.activeId)
  if (active > 0) {
    placed[active] = wanted[active]!
    for (let index = active - 1; index >= 0; index--) {
      placed[index] = Math.min(wanted[index]!, placed[index + 1]! - heights[index]! - NOTE_GAP_PX)
    }
    // Notes pushed above the top come back down; only then can the active note move.
    if (placed[0]! < 0) pushDown(0)
    else pushDown(active + 1)
  } else pushDown(0)
  tops.value = placed
  const last = placed.length - 1
  height.value = last >= 0 ? placed[last]! + heights[last]! + NOTE_GAP_PX : 0
}

// Reading layout inside a ResizeObserver callback and writing styles back can loop; one frame apart cannot.
let frame = 0
function schedule() {
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(layout)
}

let observer: ResizeObserver | null = null
function observe() {
  observer?.disconnect()
  observer = new ResizeObserver(schedule)
  if (props.content) observer.observe(props.content)
  for (const card of root.value?.children ?? []) observer.observe(card)
  schedule()
}

onMounted(observe)
onBeforeUnmount(() => {
  observer?.disconnect()
  cancelAnimationFrame(frame)
})
watch([() => props.notes, () => props.content], () => {
  tops.value = []
  expanded.value = new Set()
  nextTick(observe)
})
watch([() => props.activeId, expanded], () => nextTick(schedule))
</script>

<style scoped>
.margin {
  position: relative;
  padding: 0 12px;
}
.note {
  --verdict: var(--v-theme-warning);
  position: absolute;
  left: 12px;
  right: 12px;
  padding: 8px 10px 6px;
  border-radius: 6px;
  border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  border-left: 3px solid rgba(var(--verdict), 0.6);
  background: rgb(var(--v-theme-surface-bright, var(--v-theme-surface)));
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.25);
  font-size: 12px;
  /* Hidden until measured, so notes do not flash at the top before they are placed. */
  visibility: hidden;
  transition:
    top 150ms ease,
    transform 150ms ease;
}
.note.placed {
  visibility: visible;
}
/* The active note steps out towards the text, as a selected comment does. */
.note.active {
  border-left-color: rgb(var(--verdict));
  box-shadow: 0 4px 14px rgba(0, 0, 0, 0.45);
  transform: translateX(-8px);
  z-index: 1;
}
.verdict-conflict {
  --verdict: var(--v-theme-error);
}
.verdict-possible {
  --verdict: var(--v-theme-warning);
}
button {
  appearance: none;
  border: 0;
  background: transparent;
  font: inherit;
  color: inherit;
  text-align: left;
  border-radius: 4px;
  cursor: pointer;
}
button:hover {
  background: rgba(var(--v-theme-on-surface), 0.06);
}
button:focus-visible {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: 1px;
}
.dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: rgb(var(--verdict));
}
.own {
  display: flex;
  align-items: baseline;
  gap: 6px;
  width: 100%;
  padding: 2px 4px;
}
.own .dot {
  align-self: center;
}
.lines {
  flex: none;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.action {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: rgba(var(--v-theme-on-surface), 0.7);
}
.references {
  list-style: none;
  margin: 4px 0 0;
  padding: 4px 0 0;
  border-top: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}
.reference {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  padding: 3px 4px;
}
.file {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.line {
  flex: none;
  margin-left: auto;
  font-variant-numeric: tabular-nums;
  color: rgba(var(--v-theme-on-surface), 0.6);
}
.go {
  flex: none;
  opacity: 0.6;
}
.more {
  margin-top: 2px;
  padding: 2px 4px;
  color: rgb(var(--v-theme-primary));
}
@media (prefers-reduced-motion: reduce) {
  .note {
    transition: none;
  }
}
</style>
