<template>
  <div ref="root" class="source" :style="{ '--digits': String(lines.length).length }">
    <div
      v-for="(text, index) in lines"
      :key="index"
      class="row"
      :class="[`kind-${kinds[index]}`, markClass.get(index + 1), { current: index === currentLine }]"
    >
      <span class="number" aria-hidden="true">{{ index + 1 }}</span>
      <!-- Kept on one line: whitespace here would show up, because the text keeps its spacing. -->
      <span class="text"><template v-if="byLine.has(index)"><template v-for="(segment, position) in segmentLine(text, byLine.get(index)!)" :key="position"><mark v-if="segment.match !== null" :class="{ current: segment.match === current }">{{ segment.text }}</mark><template v-else>{{ segment.text }}</template></template></template><template v-else>{{ text }}</template></span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { LineMark } from '@/utils/conflicts'
import { markdownLineKinds } from '@/utils/source'
import { matchesByLine, segmentLine, type TextMatch } from '@/utils/textSearch'

const props = defineProps<{
  lines: string[]
  matches: TextMatch[]
  /** 0-based index of the selected match. */
  current: number
  /** Lines of directives in conflict, tinted by verdict. */
  marks?: LineMark[]
}>()

const root = ref<HTMLElement | null>(null)
const kinds = computed(() => markdownLineKinds(props.lines))
const byLine = computed(() => matchesByLine(props.matches))
const currentLine = computed(() => props.matches[props.current]?.line ?? -1)

// A definite conflict outranks a possible one on a shared line, and the active note outranks both.
const markClass = computed(() => {
  const classes = new Map<number, string[]>()
  const ranked = [...(props.marks ?? [])].sort(
    (a, b) => Number(a.active) - Number(b.active) || Number(a.verdict === 'conflict') - Number(b.verdict === 'conflict'),
  )
  for (const mark of ranked) {
    for (let line = mark.from; line <= mark.to; line++) {
      classes.set(line, ['marked', `marked-${mark.verdict}`, ...(mark.active ? ['marked-active'] : [])])
    }
  }
  return classes
})

// Brings the selected match into view whenever it moves or the results change.
watch([() => props.current, () => props.matches], async () => {
  await nextTick()
  root.value?.querySelector('mark.current')?.scrollIntoView({ block: 'center' })
})

/** The row showing a line (1-based), for placing margin notes beside it. */
function lineElement(line: number): HTMLElement | null {
  return (root.value?.children[line - 1] as HTMLElement | undefined) ?? null
}

defineExpose({ lineElement })
</script>

<style scoped>
.source {
  --gutter: calc(var(--digits) * 1ch + 36px);
  position: relative;
  min-height: 100%;
  padding: 8px 0 24px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 13px;
  line-height: 1.6;
}
/* The gutter is drawn on the container so its edge runs the full height, padding included. */
.source::before {
  content: '';
  position: absolute;
  inset: 0 auto 0 0;
  width: var(--gutter);
  background: rgba(0, 0, 0, 0.12);
  border-right: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}
.row {
  position: relative;
  display: grid;
  grid-template-columns: var(--gutter) minmax(0, 1fr);
}
.row.current {
  background: rgba(255, 255, 255, 0.04);
}
.number {
  padding-right: 16px;
  text-align: right;
  font-variant-numeric: tabular-nums;
  color: rgba(var(--v-theme-on-surface), 0.4);
  user-select: none;
}
.row.current .number {
  color: rgba(var(--v-theme-on-surface), 0.85);
}
.text {
  padding: 0 24px 0 16px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
/* Conflict lines: a tint and a bar at the text's edge, in the verdict's colour, like a comment's anchor. */
.marked-conflict {
  --mark: var(--v-theme-error);
}
.marked-possible {
  --mark: var(--v-theme-warning);
}
.marked .text {
  background: rgba(var(--mark), 0.07);
  box-shadow: inset 2px 0 0 rgba(var(--mark), 0.6);
}
.marked-active .text {
  background: rgba(var(--mark), 0.18);
  box-shadow: inset 3px 0 0 rgb(var(--mark));
}
.kind-heading .text {
  color: rgb(var(--v-theme-info));
  font-weight: 700;
}
.kind-code .text {
  color: rgba(var(--v-theme-success), 0.85);
}
.kind-frontmatter .text {
  color: rgba(var(--v-theme-on-surface), 0.6);
}
.kind-quote .text {
  color: rgba(var(--v-theme-on-surface), 0.7);
  font-style: italic;
}
mark {
  color: inherit;
  background: rgba(var(--v-theme-warning), 0.3);
  border-radius: 2px;
}
mark.current {
  background: rgba(var(--v-theme-primary), 0.55);
  outline: 1px solid rgba(255, 255, 255, 0.7);
}
</style>
