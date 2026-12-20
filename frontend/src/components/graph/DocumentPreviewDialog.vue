<template>
  <v-dialog v-model="open" max-width="1280" width="92vw" scrollable>
    <v-card :aria-label="`Preview of ${current.path}`" class="card" @keydown.meta.f.prevent="focusSearch" @keydown.ctrl.f.prevent="focusSearch">
      <!-- The header is the file icon's trigger: hovering it plays the icon's animation. -->
      <div class="header" :class="{ 'has-back': history.length }" data-lottie-trigger>
        <div v-if="history.length" class="back">
          <IconButton icon="lottie:arrow-left" :label="`Back to ${history.at(-1)!.path}`" :icon-size="ICON_SIZE.dismiss" @click="goBack" />
        </div>
        <v-icon icon="lottie:file-text" class="file-icon" aria-hidden="true" />
        <h2 class="text-h6 path">{{ current.path }}</h2>
        <FileStats v-if="lineCount || stats" class="stats" :lines="lineCount" :stats="stats" />
      </div>
      <!-- IconButton's root is a v-tooltip, so a class on it would not position the button. -->
      <div class="close">
        <IconButton icon="lottie:cross" label="Close preview" :icon-size="ICON_SIZE.dismiss" @click="open = false" />
      </div>
      <v-divider />
      <SourceSearchBar
        ref="searchBar"
        v-model:query="query"
        v-model:options="options"
        :total="total"
        :current="currentMatch"
        :invalid="search.invalid"
        :capped="total >= MAX_MATCHES"
        @next="step(1)"
        @previous="step(-1)"
      >
        <v-tooltip :text="showNotes ? 'Hide conflicts' : 'Show conflicts'" location="bottom">
          <template #activator="{ props: tooltip }">
            <v-btn
              v-bind="tooltip"
              :active="showNotes && !!notes.length"
              :aria-pressed="showNotes"
              :disabled="!notes.length"
              aria-label="Conflicts in the margin"
              variant="text"
              size="small"
              density="comfortable"
              class="notes-toggle text-none mr-2"
              @click="showNotes = !showNotes"
            >
              <v-icon icon="lottie:warning" :size="ICON_SIZE.outline" class="mr-1" />
              {{ notes.length }}
            </v-btn>
          </template>
        </v-tooltip>
        <v-btn-toggle
          v-model="mode"
          mandatory
          divided
          variant="outlined"
          density="compact"
          color="primary"
          class="mode"
          aria-label="View"
        >
          <v-tooltip v-for="view in VIEWS" :key="view.value" :text="view.label" location="bottom">
            <template #activator="{ props: tooltip }">
              <v-btn v-bind="tooltip" :value="view.value" :aria-label="view.label" size="small" class="mode-button">
                <v-icon :icon="view.icon" :size="ICON_SIZE.row" />
              </v-btn>
            </template>
          </v-tooltip>
        </v-btn-toggle>
      </SourceSearchBar>
      <v-divider />
      <v-card-text class="body">
        <div v-if="loading" class="pa-5"><v-progress-linear indeterminate /></div>
        <v-alert v-else-if="error" type="error" variant="tonal" density="compact" class="ma-5">{{ error }}</v-alert>
        <div v-else class="layout" :class="{ 'with-notes': marginShown }">
          <div ref="contentElement" class="content">
            <SourceView
              v-if="mode === 'source'"
              ref="view"
              :lines="lines"
              :matches="sourceMatches"
              :current="currentMatch"
              :marks="marks"
            />
            <MarkdownView
              v-else
              ref="view"
              :content="content"
              :pattern="search.pattern"
              :current="currentMatch"
              :marks="marks"
              @matches="renderedTotal = $event"
            />
          </div>
          <ConflictMargin
            v-if="marginShown && current.id"
            :notes="notes"
            :document-id="current.id"
            :active-id="activeId"
            :anchor="anchor"
            :content="contentElement"
            class="notes"
            @select="reveal"
            @open="openDirective"
          />
        </div>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { getDocument } from '@/api/analyses'
import ConflictMargin from '@/components/graph/ConflictMargin.vue'
import FileStats from '@/components/graph/FileStats.vue'
import MarkdownView from '@/components/graph/MarkdownView.vue'
import SourceSearchBar from '@/components/graph/SourceSearchBar.vue'
import SourceView from '@/components/graph/SourceView.vue'
import IconButton from '@/components/ui/IconButton.vue'
import { ICON_SIZE } from '@/config/iconSizes'
import { conflictNotes, documentStats, type LineMark } from '@/utils/conflicts'
import { splitLines } from '@/utils/source'
import { buildPattern, findMatches, MAX_MATCHES, type SearchOptions } from '@/utils/textSearch'
import type { Conflict, Directive } from '@/types/api'

const props = defineProps<{
  documentId: number | null
  path: string
  /** Used for the file stats and the conflict notes; without them only the line count is shown. */
  directives?: Directive[]
  conflicts?: Conflict[]
}>()
const open = defineModel<boolean>('open', { required: true })

interface ShownFile {
  id: number | null
  path: string
  /** The note selected when the user left this file, restored by Back. */
  activeId?: number | null
}

// Following a conflict opens another file in the same dialog; Back retraces the steps.
const current = ref<ShownFile>({ id: null, path: '' })
const history = ref<ShownFile[]>([])
const activeId = ref<number | null>(null)
// The note to select once the file being loaded is on screen.
let pending: number | null = null

const content = ref('')
const lines = ref<string[]>([])
const lineCount = ref(0)
const loading = ref(false)
const error = ref('')

// The view, query and options survive switching files, like an editor's find bar.
type ViewMode = 'source' | 'rendered'
const VIEWS: { value: ViewMode; icon: string; label: string }[] = [
  { value: 'source', icon: 'lottie:file-pencil', label: 'Source' },
  { value: 'rendered', icon: 'lottie:book-open', label: 'Rendered' },
]
const mode = ref<ViewMode>('source')
const query = ref('')
const options = ref<SearchOptions>({ matchCase: false, wholeWord: false, regex: false })
const currentMatch = ref(0)
// The rendered view searches its own DOM text, so it reports how many matches it found.
const renderedTotal = ref(0)
const searchBar = ref<InstanceType<typeof SourceSearchBar> | null>(null)
const showNotes = ref(true)

const view = ref<InstanceType<typeof SourceView> | InstanceType<typeof MarkdownView> | null>(null)
const contentElement = ref<HTMLElement | null>(null)

const stats = computed(() =>
  current.value.id && props.directives && props.conflicts
    ? documentStats(current.value.id, props.directives, props.conflicts)
    : null,
)
const notes = computed(() =>
  current.value.id && props.conflicts ? conflictNotes(current.value.id, props.conflicts, props.directives) : [],
)
const marginShown = computed(() => showNotes.value && notes.value.length > 0)
const marks = computed<LineMark[]>(() =>
  marginShown.value
    ? notes.value.map(({ directive, verdict }) => ({
        from: directive.line_start,
        to: Math.max(directive.line_end, directive.line_start),
        verdict,
        active: directive.id === activeId.value,
      }))
    : [],
)

const search = computed(() => {
  try {
    return { pattern: buildPattern(query.value, options.value), invalid: false }
  } catch (failure) {
    // A half-typed regex is expected input, shown as "Invalid regex" rather than an error.
    if (failure instanceof SyntaxError) return { pattern: null, invalid: true }
    throw failure
  }
})
const sourceMatches = computed(() => (search.value.pattern ? findMatches(lines.value, search.value.pattern) : []))
const total = computed(() => (mode.value === 'source' ? sourceMatches.value.length : renderedTotal.value))

// The same query finds different text in each view, so a new search or view starts at the first match.
watch([() => search.value.pattern, mode, lines], () => (currentMatch.value = 0))

// Opening the dialog, or opening it for another file, starts a fresh trail.
watch(
  [open, () => props.documentId],
  () => {
    if (!open.value) return
    history.value = []
    show({ id: props.documentId, path: props.path })
  },
  { immediate: true },
)

// Switching view keeps the selected note in sight.
watch(mode, () => {
  if (activeId.value) nextTick(() => scrollToNote(activeId.value!))
})

function anchor(line: number): HTMLElement | null {
  return view.value?.lineElement(line) ?? null
}

function show(file: ShownFile) {
  current.value = file
  activeId.value = null
  pending = file.activeId ?? null
  load()
}

function step(direction: 1 | -1) {
  if (total.value) currentMatch.value = (currentMatch.value + direction + total.value) % total.value
}

function focusSearch() {
  searchBar.value?.focus()
}

function scrollToNote(directiveId: number) {
  const directive = notes.value.find((note) => note.directive.id === directiveId)?.directive
  if (directive) anchor(directive.line_start)?.scrollIntoView({ block: 'center' })
}

/** Selects a note of the shown file and brings its line into view. */
function selectNote(directiveId: number) {
  activeId.value = directiveId
  nextTick(() => scrollToNote(directiveId))
}

function reveal(directive: Directive) {
  selectNote(directive.id)
}

/** Follows a conflict: in this file it selects the other note, otherwise it opens that file there. */
function openDirective(directive: Directive) {
  if (directive.document_id === current.value.id) {
    reveal(directive)
    return
  }
  history.value = [...history.value, { ...current.value, activeId: activeId.value }]
  show({ id: directive.document_id, path: directive.document_path, activeId: directive.id })
}

function goBack() {
  const previous = history.value.at(-1)
  if (!previous) return
  history.value = history.value.slice(0, -1)
  show(previous)
}

async function load() {
  const id = current.value.id
  if (!open.value || !id) return
  content.value = ''
  lines.value = []
  lineCount.value = 0
  error.value = ''
  loading.value = true
  // A slow response for a file the user has since moved away from is dropped.
  const isCurrent = () => current.value.id === id
  try {
    const document = await getDocument(id)
    if (!isCurrent()) return
    content.value = document.content
    lines.value = splitLines(document.content)
    lineCount.value = document.line_count
  } catch (failure) {
    if (isCurrent()) error.value = (failure as Error).message
  } finally {
    if (isCurrent()) loading.value = false
  }
  if (isCurrent() && pending) {
    const target = pending
    pending = null
    await nextTick()
    selectNote(target)
  }
}
</script>

<style scoped>
.card {
  position: relative;
  height: 88vh;
}
/* Icon and title share the first row; the stats start under the icon.
   Right padding keeps a long path clear of the close button. */
.header {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  grid-template-areas:
    'icon title'
    'stats stats';
  align-items: center;
  column-gap: 12px;
  row-gap: 10px;
  padding: 16px 56px 14px 20px;
}
.header.has-back {
  grid-template-columns: auto auto minmax(0, 1fr);
  grid-template-areas:
    'back icon title'
    'stats stats stats';
  column-gap: 8px;
  padding-left: 10px;
}
.back {
  grid-area: back;
}
.file-icon {
  grid-area: icon;
}
.path {
  grid-area: title;
}
.stats {
  grid-area: stats;
}
.header.has-back .stats {
  padding-left: 10px;
}
.mode {
  height: 30px !important;
}
.mode-button {
  min-width: 40px !important;
  padding: 0 10px !important;
}
.notes-toggle {
  font-variant-numeric: tabular-nums;
}
.close {
  position: absolute;
  top: 6px;
  right: 6px;
  z-index: 1;
}
.path {
  word-break: break-word;
  line-height: 1.3;
}
/* No padding, so the source view's line-number gutter sits flush against the dialog's left edge. */
.body {
  padding: 0 !important;
}
/* The notes column scrolls with the file, so each note stays beside its line. */
.layout {
  min-height: 100%;
}
.layout.with-notes {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 300px;
  align-items: start;
}
/* Stretched to the row, so its shading runs the full length of the file. */
.notes {
  align-self: stretch;
  padding-bottom: 24px;
  border-left: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  background: rgba(0, 0, 0, 0.12);
}
</style>
