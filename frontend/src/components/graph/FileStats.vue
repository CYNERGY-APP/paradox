<template>
  <ul class="file-stats" aria-label="File statistics">
    <li v-for="item in items" :key="item.key" class="stat" :class="`tone-${item.tone}`" :title="item.hint">
      <span v-if="item.tone !== 'neutral'" class="dot" aria-hidden="true" />
      <span v-if="item.value !== null" class="value">{{ item.value }}</span>
      <span class="label">{{ item.label }}</span>
    </li>
  </ul>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { DocumentStats } from '@/utils/conflicts'

const props = defineProps<{ lines: number; stats: DocumentStats | null }>()

type Tone = 'neutral' | 'info' | 'error' | 'warning' | 'success'
interface Item {
  key: string
  value: number | null
  label: string
  tone: Tone
  hint: string
}

const plural = (count: number, one: string, many = `${one}s`) => (count === 1 ? one : many)

const items = computed<Item[]>(() => {
  const lines: Item[] = props.lines
    ? [{ key: 'lines', value: props.lines, label: plural(props.lines, 'line'), tone: 'neutral', hint: 'Lines in the file' }]
    : []
  const stats = props.stats
  if (!stats) return lines
  const directives: Item = {
    key: 'directives',
    value: stats.directives,
    label: plural(stats.directives, 'directive'),
    tone: 'info',
    hint: 'Directives extracted from this file',
  }
  if (!stats.conflicts && !stats.possible) {
    return [...lines, directives, { key: 'clean', value: null, label: 'No conflicts', tone: 'success', hint: 'No directive in this file conflicts with another' }]
  }
  const candidates: Item[] = [
    { key: 'conflicts', value: stats.conflicts, label: plural(stats.conflicts, 'conflict'), tone: 'error', hint: 'Definite conflicts involving this file' },
    { key: 'possible', value: stats.possible, label: 'possible', tone: 'warning', hint: 'Possible conflicts involving this file' },
    { key: 'files', value: stats.files, label: `other ${plural(stats.files, 'file')}`, tone: 'neutral', hint: 'Other files holding the far side of these conflicts' },
  ]
  // Zero counts are left out, so "0 possible" never sits next to real conflicts.
  return [...lines, directives, ...candidates.filter((item) => item.value)]
})
</script>

<style scoped>
.file-stats {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.stat {
  --tone: var(--v-theme-on-surface);
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 24px;
  padding: 0 10px;
  font-size: 12px;
  line-height: 1;
  white-space: nowrap;
  border-radius: 999px;
  background: rgba(var(--tone), 0.1);
  border: 1px solid rgba(var(--tone), 0.28);
}
.tone-neutral {
  background: rgba(var(--tone), 0.05);
  border-color: rgba(var(--tone), 0.14);
}
.tone-info {
  --tone: var(--v-theme-info);
}
.tone-error {
  --tone: var(--v-theme-error);
}
.tone-warning {
  --tone: var(--v-theme-warning);
}
.tone-success {
  --tone: var(--v-theme-success);
}
.dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: rgb(var(--tone));
  box-shadow: 0 0 0 3px rgba(var(--tone), 0.18);
}
.value {
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  color: rgb(var(--tone));
}
.tone-neutral .value {
  color: rgb(var(--v-theme-on-surface));
}
.label {
  color: rgba(var(--v-theme-on-surface), 0.72);
}
</style>
