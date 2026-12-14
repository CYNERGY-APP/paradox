<template>
  <v-card class="mb-4" variant="flat" color="surface">
    <v-card-item class="card-header">
      <v-card-title class="card-title">{{ project.name }}</v-card-title>
      <v-card-subtitle class="path-row">
        <span class="path" :title="project.root_path">{{ shortenPath(project.root_path) }}</span>
        <IconButton
          :icon="copied ? 'lottie:check' : 'mdi-content-copy'"
          :label="copied ? 'Copied' : 'Copy full path'"
          :icon-size="ICON_SIZE.outline"
          size="x-small"
          @click="copyPath"
        />
        <span class="sr-only" aria-live="polite">{{ copied ? 'Path copied' : '' }}</span>
      </v-card-subtitle>
      <template #append>
        <div class="d-flex align-center ga-1">
          <v-btn color="primary" variant="flat" :loading="starting" @click="run">
            <template #prepend><v-icon icon="lottie:play" :size="ICON_SIZE.button" /></template>
            Run analysis
          </v-btn>
          <IconButton
            icon="lottie:pencil"
            label="Rename project"
            :icon-size="ICON_SIZE.control"
            @click="renameOpen = true"
          />
          <IconButton
            icon="lottie:trash"
            :label="running ? 'Wait for the running analysis to finish before deleting' : 'Delete project'"
            :icon-size="ICON_SIZE.control"
            :disabled="running"
            @click="askDelete({ kind: 'project' })"
          />
        </div>
      </template>
    </v-card-item>
    <v-card-text class="pt-4">
      <v-alert v-if="error" type="error" variant="tonal" density="compact" class="mb-3">{{ error }}</v-alert>
      <div v-if="!analyses.length" class="text-medium-emphasis">No analyses yet. Run one to extract this agent's directives.</div>
      <v-table v-else density="compact" hover>
        <thead>
          <tr>
            <th>#</th>
            <th>Status</th>
            <th>Extractor</th>
            <th class="text-end">Files</th>
            <th class="text-end">Sections</th>
            <th class="text-end">Directives</th>
            <th>Started</th>
            <th><span class="sr-only">Actions</span></th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="analysis in analyses"
            :key="analysis.id"
            class="clickable"
            tabindex="0"
            role="link"
            :aria-label="`Open analysis ${analysis.id}, ${analysis.status}`"
            @click="open(analysis)"
            @keydown.enter="open(analysis)"
          >
            <td>{{ analysis.id }}</td>
            <td>
              <AnalysisStatusChip :analysis="analysis" />
            </td>
            <td>{{ analysis.extractor }}</td>
            <td class="text-end">{{ analysis.documents_total }}</td>
            <td class="text-end">
              <span v-if="analysis.sections_failed" class="text-error mr-1">{{ analysis.sections_failed }} failed ·</span>
              {{ analysis.sections_done }}/{{ analysis.sections_total }}
            </td>
            <td class="text-end">{{ analysis.directives_total }}</td>
            <td>{{ formatDate(analysis.created_at) }}</td>
            <td class="actions" @click.stop @keydown.enter.stop>
              <div class="actions-inner">
              <IconButton
                v-if="isFinished(analysis.status)"
                icon="lottie:trash"
                :label="`Delete analysis ${analysis.id}`"
                :icon-size="ICON_SIZE.row"
                @click="askDelete({ kind: 'analysis', analysis })"
              />
              <IconButton
                v-else
                icon="lottie:stop"
                :label="`Stop analysis ${analysis.id}`"
                :disabled="stopping.has(analysis.id)"
                :icon-size="ICON_SIZE.row"
                @click="stop(analysis)"
              />
              <v-icon icon="lottie:chevron-right" :size="ICON_SIZE.row" aria-hidden="true" />
              </div>
            </td>
          </tr>
        </tbody>
      </v-table>
    </v-card-text>
    <RenameProjectDialog v-model:open="renameOpen" :project="project" @renamed="emit('renamed', $event)" />
    <ConfirmDialog
      v-model:open="confirmOpen"
      :title="confirmText.title"
      :message="confirmText.message"
      :confirm-label="confirmText.action"
      :loading="deleting"
      :error="deleteError"
      @confirm="confirmDelete"
    />
  </v-card>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { cancelAnalysis, deleteAnalysis } from '@/api/analyses'
import { deleteProject, listAnalyses, startAnalysis } from '@/api/projects'
import { usePolling } from '@/composables/usePolling'
import AnalysisStatusChip from '@/components/projects/AnalysisStatusChip.vue'
import RenameProjectDialog from '@/components/projects/RenameProjectDialog.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import IconButton from '@/components/ui/IconButton.vue'
import { ICON_SIZE } from '@/config/iconSizes'
import { formatDate, shortenPath } from '@/utils/format'
import { isFinished, type Analysis, type Project } from '@/types/api'

type DeleteTarget = { kind: 'project' } | { kind: 'analysis'; analysis: Analysis }

const props = defineProps<{ project: Project }>()
const emit = defineEmits<{ deleted: [projectId: number]; renamed: [project: Project] }>()

const router = useRouter()
const analyses = ref<Analysis[]>([])
const error = ref('')
const starting = ref(false)
const polling = usePolling(load)
const renameOpen = ref(false)
const confirmOpen = ref(false)
const deleteTarget = ref<DeleteTarget>({ kind: 'project' })
const deleting = ref(false)
const deleteError = ref('')
const stopping = ref(new Set<number>())
const copied = ref(false)
const COPIED_RESET_MS = 1500
let copiedTimer: ReturnType<typeof setTimeout> | undefined

const running = computed(() => analyses.value.some((analysis) => !isFinished(analysis.status)))
const NOT_TOUCHED = 'The agent files on disk are not touched.'
const confirmText = computed(() => {
  const target = deleteTarget.value
  if (target.kind === 'analysis') {
    return {
      title: `Delete analysis #${target.analysis.id}?`,
      message: `This removes its ${target.analysis.directives_total} extracted directives and the file snapshot. ${NOT_TOUCHED}`,
      action: 'Delete analysis',
    }
  }
  const count = analyses.value.length
  return {
    title: `Delete project “${props.project.name}”?`,
    message: `This removes the project and its ${count} ${count === 1 ? 'analysis' : 'analyses'}. ${NOT_TOUCHED}`,
    action: 'Delete project',
  }
})

onMounted(load)
onBeforeUnmount(() => clearTimeout(copiedTimer))

async function copyPath() {
  try {
    await navigator.clipboard.writeText(props.project.root_path)
    copied.value = true
    clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => (copied.value = false), COPIED_RESET_MS)
  } catch (failure) {
    error.value = `Could not copy the path: ${(failure as Error).message}`
  }
}

async function load() {
  try {
    analyses.value = await listAnalyses(props.project.id)
    error.value = ''
  } catch (failure) {
    error.value = (failure as Error).message
  }
  if (analyses.value.some((analysis) => !isFinished(analysis.status))) polling.start()
  else polling.stop()
}

async function run() {
  starting.value = true
  try {
    // The analysis page shows live progress, so go there instead of polling here.
    open(await startAnalysis(props.project.id))
  } catch (failure) {
    error.value = (failure as Error).message
  } finally {
    starting.value = false
  }
}

async function stop(analysis: Analysis) {
  stopping.value.add(analysis.id)
  try {
    await cancelAnalysis(analysis.id)
    await load()
  } catch (failure) {
    error.value = (failure as Error).message
  } finally {
    stopping.value.delete(analysis.id)
  }
}

function askDelete(target: DeleteTarget) {
  deleteTarget.value = target
  deleteError.value = ''
  confirmOpen.value = true
}

async function confirmDelete() {
  const target = deleteTarget.value
  deleting.value = true
  deleteError.value = ''
  try {
    if (target.kind === 'project') {
      await deleteProject(props.project.id)
      confirmOpen.value = false
      emit('deleted', props.project.id)
      return
    }
    await deleteAnalysis(target.analysis.id)
    analyses.value = analyses.value.filter((analysis) => analysis.id !== target.analysis.id)
    confirmOpen.value = false
  } catch (failure) {
    deleteError.value = (failure as Error).message
  } finally {
    deleting.value = false
  }
}

function open(analysis: Analysis) {
  router.push({ name: 'analysis', params: { id: analysis.id } })
}
</script>

<style scoped>
/* A slightly raised band with a hairline edge sets the header apart without a heavy rule. */
.card-header {
  background: rgb(var(--v-theme-surface-light));
  border-bottom: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  padding: 14px 20px;
}
.card-title {
  font-size: 1.0625rem;
  font-weight: 600;
  letter-spacing: -0.01em;
  line-height: 1.4;
}
/* Keeps the title block clear of the action buttons. */
.card-header :deep(.v-card-item__append) {
  padding-inline-start: 32px;
}
.path-row {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 2px;
}
.path {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 0.75rem;
}
.clickable {
  cursor: pointer;
}
.actions {
  white-space: nowrap;
}
/* A flex row keeps the button and the chevron on one centre line, so the row keeps its height. */
.actions-inner {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
}
.clickable:focus-visible {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: -2px;
}
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
}
</style>
