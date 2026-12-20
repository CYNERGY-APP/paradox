<template>
  <div class="details pa-4">
    <div class="d-flex align-start mb-3">
      <div class="flex-grow-1 min-width-0">
        <div class="text-overline">{{ TYPE_LABELS[node.type] ?? node.type }}</div>
        <h2 class="text-h6 label">{{ displayLabel(node) }}</h2>
        <code v-if="showIdentifier" class="text-caption text-medium-emphasis">{{ node.label }}</code>
      </div>
      <IconButton icon="lottie:cross" label="Close details" :icon-size="ICON_SIZE.dismiss" @click="emit('close')" />
    </div>

    <template v-if="node.type === 'directive'">
      <div class="d-flex flex-wrap ga-2 mb-3">
        <v-chip size="small" variant="tonal" :color="modalityStyle?.color">
          <template #prepend>
            <GraphSymbol v-if="modalityStyle" :shape="modalityStyle.shape" :color="modalityStyle.color" class="mr-2" />
          </template>
          {{ modalityStyle?.label }}
        </v-chip>
        <v-chip size="small" variant="outlined">Actor: {{ node.actor ? humanize(String(node.actor)) : '—' }}</v-chip>
        <v-chip size="small" variant="outlined">Confidence {{ confidence }}</v-chip>
      </div>
      <v-alert v-if="!node.quote_verified" type="warning" variant="tonal" density="compact" class="mb-3">
        The extracted quote was not found in the source, so the line numbers are approximate.
      </v-alert>
      <blockquote class="quote mb-3">{{ node.quote }}</blockquote>
      <dl class="fields mb-4">
        <template v-for="field in directiveFields" :key="field.label">
          <dt>{{ field.label }}</dt>
          <dd>{{ field.value }}</dd>
        </template>
      </dl>
    </template>

    <template v-else-if="node.type === 'document'">
      <dl class="fields mb-4">
        <dt>Kind</dt>
        <dd>{{ node.kind }}</dd>
        <dt>Title</dt>
        <dd>{{ node.title }}</dd>
        <template v-for="(value, key) in metadata" :key="key">
          <dt>{{ key }}</dt>
          <dd>{{ value }}</dd>
        </template>
      </dl>
    </template>

    <template v-else-if="node.type === 'external'">
      <v-alert type="info" variant="tonal" density="compact" class="mb-3">
        This file is referred to but is not in the analyzed folder, so Paradox has not read it. Skills are often
        copied in at deploy time.
      </v-alert>
      <dl class="fields mb-4">
        <dt>Kind</dt>
        <dd>{{ node.kind }}</dd>
        <template v-for="(written, index) in externalPaths" :key="written">
          <dt>{{ index === 0 ? 'Written as' : '' }}</dt>
          <dd><code class="text-caption">{{ written }}</code></dd>
        </template>
      </dl>
    </template>
    <template v-else-if="node.type === 'section'">
      <v-alert v-if="node.error" type="error" variant="tonal" density="compact" class="mb-3">{{ node.error }}</v-alert>
    </template>

    <template v-if="conflictItems.length">
      <h3 class="section-title">Conflicts with</h3>
      <v-list density="compact" nav class="pa-0 mb-4" aria-label="Conflicts with">
        <v-list-item
          v-for="item in conflictItems"
          :key="item.key"
          :title="item.title"
          :subtitle="item.subtitle"
          @click="emit('select', item.id)"
        >
          <template #prepend>
            <v-icon icon="lottie:warning" :color="item.color" :size="ICON_SIZE.row" aria-hidden="true" class="mr-2" />
          </template>
          <template #append>
            <v-icon icon="lottie:chevron-right" :size="ICON_SIZE.row" aria-hidden="true" />
          </template>
        </v-list-item>
      </v-list>
    </template>
    <template v-if="links">
      <h3 class="section-title">{{ links.heading }}</h3>
      <div v-if="!links.items.length" class="text-body-2 text-medium-emphasis mb-4">{{ links.empty }}</div>
      <v-list v-else density="compact" nav class="pa-0 mb-4" :aria-label="links.heading">
        <v-list-item
          v-for="item in links.items"
          :key="item.id + item.subtitle"
          :title="item.title"
          :subtitle="item.subtitle"
          @click="emit('select', item.id)"
        >
          <template #append>
            <v-icon icon="lottie:chevron-right" :size="ICON_SIZE.row" aria-hidden="true" />
          </template>
        </v-list-item>
      </v-list>
    </template>

    <template v-if="source">
      <h3 class="section-title">{{ source.label }}</h3>
      <v-progress-linear v-if="loadingSource" indeterminate class="mb-2" />
      <v-alert v-else-if="sourceError" type="error" variant="tonal" density="compact">{{ sourceError }}</v-alert>
      <pre v-else class="source"><code><span v-for="line in excerpt" :key="line.number" :class="{ highlighted: line.highlighted }"><span class="line-number">{{ line.number }}</span>{{ line.text }}</span></code></pre>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { getDocument } from '@/api/analyses'
import GraphSymbol from '@/components/ui/GraphSymbol.vue'
import IconButton from '@/components/ui/IconButton.vue'
import { ICON_SIZE } from '@/config/iconSizes'
import { MODALITY_STYLE } from '@/lib/graphStyle'
import { displayLabel, humanize, isTermType, type LinkGroup, type NodeData } from '@/utils/graph'
import { sourceExcerpt, type SourceLine } from '@/utils/source'
import type { Condition, Conflict, DocumentDetail, Modality, TemporalConstraint } from '@/types/api'

const props = withDefaults(defineProps<{ node: NodeData; links: LinkGroup | null; conflicts?: Conflict[] }>(), {
  conflicts: () => [],
})
const emit = defineEmits<{ select: [id: string]; close: [] }>()

const TYPE_LABELS: Record<string, string> = {
  directive: 'Directive',
  document: 'File',
  section: 'Section',
  action: 'Action',
  predicate: 'Condition',
  external: 'Not in this project',
}

// Shared across instances so switching between nodes of one file does not refetch it.
const documentCache = new Map<number, Promise<DocumentDetail>>()

const excerpt = ref<SourceLine[]>([])
const loadingSource = ref(false)
const sourceError = ref('')

const modalityStyle = computed(() => MODALITY_STYLE[props.node.modality as Modality])
const confidence = computed(() => Number(props.node.confidence ?? 0).toFixed(2))
const metadata = computed(() => (props.node.metadata ?? {}) as Record<string, string>)
const externalPaths = computed(() => (props.node.paths ?? []) as string[])
const showIdentifier = computed(() => props.node.type === 'directive' || isTermType(props.node.type))

// Each entry points at the other directive of the conflict, so clicking it opens that file.
const conflictItems = computed(() =>
  props.conflicts.flatMap((conflict) => {
    const other = conflict.first?.id === Number(props.node.directive_id) ? conflict.second : conflict.first
    if (!other) return []
    const verdict = conflict.verdict === 'conflict' ? 'Conflict' : 'Possible conflict'
    return [{
      key: conflict.id,
      id: `dir:${other.id}`,
      title: other.quote,
      subtitle: `${verdict} · ${other.document_path}:${other.line_start}`,
      color: conflict.verdict === 'conflict' ? 'error' : 'warning',
    }]
  }),
)

const directiveFields = computed(() => [
  { label: 'Applies when', value: formatConditions(props.node.conditions) },
  { label: 'Except when', value: formatConditions(props.node.exceptions) },
  { label: 'Timing', value: formatTemporal(props.node.temporal) },
  { label: 'Scope', value: props.node.scope || '—' },
  { label: 'Priority', value: props.node.priority || '—' },
])

const source = computed(() => {
  const documentId = Number(props.node.document_id)
  if (!documentId || !['directive', 'section'].includes(props.node.type)) return null
  const from = Number(props.node.line_start)
  const to = Number(props.node.line_end)
  const path = props.node.document_path ? `${props.node.document_path}, ` : ''
  return { documentId, from, to, label: `Source · ${path}lines ${from}–${to}` }
})

watch(source, loadSource, { immediate: true })

async function loadSource() {
  const location = source.value
  excerpt.value = []
  sourceError.value = ''
  if (!location) return
  loadingSource.value = true
  try {
    if (!documentCache.has(location.documentId)) documentCache.set(location.documentId, getDocument(location.documentId))
    const document = await documentCache.get(location.documentId)!
    excerpt.value = sourceExcerpt(document.content, location.from, location.to)
  } catch (error) {
    documentCache.delete(location.documentId)
    sourceError.value = (error as Error).message
  } finally {
    loadingSource.value = false
  }
}

function formatConditions(value: unknown): string {
  const conditions = (value ?? []) as Condition[]
  return conditions.map((c) => `${c.negated ? 'not ' : ''}${humanize(c.predicate)}`).join(', ') || '—'
}

function formatTemporal(value: unknown): string {
  const constraints = (value ?? []) as TemporalConstraint[]
  return constraints.map((t) => `${t.relation} ${humanize(t.reference)}`.trim()).join(', ') || '—'
}
</script>

<style scoped>
.min-width-0 {
  min-width: 0;
}
.label {
  word-break: break-word;
  line-height: 1.3;
}
.quote {
  border-left: 3px solid rgba(255, 255, 255, 0.3);
  padding-left: 10px;
  font-style: italic;
}
.fields {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 6px 16px;
  font-size: 0.875rem;
}
.fields dt {
  opacity: 0.7;
}
.fields dd {
  word-break: break-word;
}
.section-title {
  font-size: 0.8125rem;
  font-weight: 600;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  opacity: 0.7;
  margin-bottom: 8px;
}
.source {
  font-size: 12px;
  background: rgba(0, 0, 0, 0.35);
  padding: 8px 0;
  border-radius: 4px;
  overflow-x: auto;
}
.source > code > span {
  display: block;
  padding: 0 8px;
  white-space: pre;
}
.source span.highlighted {
  background: rgba(var(--v-theme-primary), 0.22);
}
.line-number {
  display: inline-block;
  width: 32px;
  opacity: 0.5;
  user-select: none;
}
</style>
