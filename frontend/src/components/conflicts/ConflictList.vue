<template>
  <div class="conflict-list">
    <div class="content pa-4">
      <v-alert v-if="ruleBased" type="info" variant="tonal" density="compact" class="mb-3">
        This run used the rule-based check. It only pairs rules that were extracted with the same action name, so
        contradictions worded differently in each file are missed. Set <code>PARADOX_LLM_PROVIDER</code> to have an
        LLM judge every pair of files.
      </v-alert>
      <v-alert v-if="analysis?.conflict_checks_failed" type="warning" variant="tonal" density="compact" class="mb-3">
        {{ analysis.conflict_checks_failed }} of {{ analysis.conflict_checks_total }} checks failed, so some file pairs
        were not compared. The server log names them.
      </v-alert>

      <div v-if="conflicts.length" class="toolbar mb-4">
        <v-chip-group v-model="visibleVerdicts" multiple aria-label="Show verdicts">
          <v-chip
            v-for="verdict in CONFLICT_VERDICTS"
            :key="verdict"
            :value="verdict"
            size="small"
            variant="outlined"
            :color="VERDICT_STYLE[verdict].color"
            :disabled="!verdictCounts[verdict]"
          >
            {{ VERDICT_STYLE[verdict].label }}
            <span class="chip-count">{{ verdictCounts[verdict] }}</span>
          </v-chip>
        </v-chip-group>
        <v-spacer />
        <span class="text-caption text-medium-emphasis" role="status">{{ summary }}</span>
      </div>

      <v-empty-state
        v-if="emptyState"
        :icon="emptyState.icon"
        :title="emptyState.title"
        :text="emptyState.text"
        class="mt-8"
      />

      <section v-for="group in groups" :key="group.key" class="group mb-6" :aria-labelledby="`pair-${group.key}`">
        <h2 :id="`pair-${group.key}`" class="group-title mb-2">
          <span>{{ group.firstPath }}</span>
          <span class="text-medium-emphasis mx-2" aria-label="contradicts">↔</span>
          <span>{{ group.secondPath }}</span>
          <span class="text-medium-emphasis ml-2">· {{ group.items.length }}</span>
        </h2>
        <ConflictCard
          v-for="conflict in group.items"
          :key="conflict.id"
          :conflict="conflict"
          class="mb-3"
          @open="emit('open', $event)"
        />
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import ConflictCard from '@/components/conflicts/ConflictCard.vue'
import { CONFLICT_VERDICT_STYLE as VERDICT_STYLE } from '@/lib/graphStyle'
import { conflictSides as sides } from '@/utils/conflicts'
import {
  CONFLICT_VERDICTS,
  isFinished,
  type Analysis,
  type Conflict,
  type ConflictVerdict,
  type Directive,
} from '@/types/api'

const props = defineProps<{ analysis: Analysis | null; conflicts: Conflict[]; query: string }>()
const emit = defineEmits<{ open: [directive: Directive] }>()

const RULE_DETECTOR = 'rules'
const visibleVerdicts = ref<ConflictVerdict[]>([...CONFLICT_VERDICTS])

// Only conflicts whose two directives were returned can be shown side by side.
const complete = computed(() => props.conflicts.filter((conflict) => conflict.first && conflict.second))
const ruleBased = computed(
  () => props.analysis?.extractor === 'heuristic' || complete.value.some((conflict) => conflict.detector === RULE_DETECTOR),
)
const verdictCounts = computed(() =>
  Object.fromEntries(
    CONFLICT_VERDICTS.map((verdict) => [verdict, complete.value.filter((c) => c.verdict === verdict).length]),
  ) as Record<ConflictVerdict, number>,
)
const visible = computed(() => {
  const needle = props.query.trim().toLowerCase()
  return complete.value.filter(
    (conflict) => visibleVerdicts.value.includes(conflict.verdict) && (!needle || searchText(conflict).includes(needle)),
  )
})

interface ConflictGroup {
  key: string
  firstPath: string
  secondPath: string
  items: Conflict[]
}

// Groups by file pair, with paths in alphabetical order so A↔B and B↔A land together.
const groups = computed<ConflictGroup[]>(() => {
  const byPair = new Map<string, ConflictGroup>()
  for (const conflict of visible.value) {
    const [firstPath, secondPath] = sides(conflict).map((directive) => directive.document_path)
    const key = `${firstPath}|${secondPath}`
    const group = byPair.get(key) ?? { key: String(byPair.size), firstPath, secondPath, items: [] }
    group.items.push(conflict)
    byPair.set(key, group)
  }
  return [...byPair.values()].sort((a, b) => b.items.length - a.items.length || a.firstPath.localeCompare(b.firstPath))
})

const summary = computed(() => {
  const count = visible.value.length
  return `${count} ${count === 1 ? 'conflict' : 'conflicts'} across ${groups.value.length} file ${groups.value.length === 1 ? 'pair' : 'pairs'}`
})

const emptyState = computed(() => {
  const analysis = props.analysis
  if (!analysis || complete.value.length) {
    if (complete.value.length && !visible.value.length) {
      return { icon: 'lottie:magnifier', title: 'Nothing matches', text: 'Clear the search or show both verdicts.' }
    }
    return null
  }
  if (!isFinished(analysis.status)) {
    if (!analysis.conflict_checks_total) {
      return { icon: 'lottie:clock', title: 'Extracting directives', text: 'Conflict detection starts once every section is extracted.' }
    }
    return { icon: 'lottie:clock', title: 'Comparing files', text: 'Conflicts appear here as each file pair is checked.' }
  }
  if (analysis.status === 'completed' && analysis.conflict_checks_total) {
    return { icon: 'lottie:check', title: 'No conflicts found', text: 'No directive in one file contradicts a directive in another.' }
  }
  return {
    icon: 'lottie:file-magnifier',
    title: 'No conflict check for this run',
    text: 'Conflict detection runs after extraction. Start a new analysis to check this project.',
  }
})

function searchText(conflict: Conflict): string {
  return [conflict.explanation, conflict.resolution, ...sides(conflict).flatMap((d) => [d.quote, d.document_path, d.action])]
    .join(' ')
    .toLowerCase()
}
</script>

<style scoped>
.conflict-list {
  height: 100%;
  overflow-y: auto;
}
.content {
  max-width: 1200px;
  margin: 0 auto;
}
.toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
}
.chip-count {
  margin-inline-start: 6px;
  opacity: 0.7;
}
.group-title {
  font-size: 0.9375rem;
  font-weight: 600;
  word-break: break-word;
}
</style>
