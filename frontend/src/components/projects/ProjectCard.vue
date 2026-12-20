<template>
  <v-card class="mb-4" variant="flat" color="surface">
    <v-card-item class="card-header">
      <v-card-title class="card-title">{{ project.name }}</v-card-title>
      <v-card-subtitle class="path-row">
        <template v-if="repository">
          <v-icon icon="lottie:github" :size="ICON_SIZE.outline" aria-hidden="true" />
          <span class="path" :title="repository.url">{{ displayUrl(repository.url) }}</span>
        </template>
        <span v-else class="path" :title="project.root_path">{{ shortenPath(project.root_path) }}</span>
        <IconButton
          :icon="copied ? 'lottie:check' : 'mdi-content-copy'"
          :label="copied ? 'Copied' : repository ? 'Copy repository URL' : 'Copy full path'"
          :icon-size="ICON_SIZE.outline"
          size="x-small"
          @click="copyLocation"
        />
        <span class="sr-only" aria-live="polite">{{ copied ? `${repository ? 'URL' : 'Path'} copied` : '' }}</span>
        <span v-if="repository" class="sync-info" :title="`Commit ${repository.commit}`">
          {{ repository.branch }} · {{ shortCommit(repository.commit) }} · downloaded {{ formatDate(repository.synced_at) }}
        </span>
      </v-card-subtitle>
      <template #append>
        <div class="d-flex align-center ga-1">
          <v-btn color="primary" variant="flat" :loading="starting" @click="run">
            <template #prepend><v-icon icon="lottie:play" :size="ICON_SIZE.button" /></template>
            Run analysis
          </v-btn>
          <IconButton
            v-if="repository"
            icon="lottie:file-refresh"
            :label="running ? 'Wait for the running analysis to finish before redownloading' : 'Redownload repository'"
            :icon-size="ICON_SIZE.control"
            :disabled="running"
            @click="redownloadOpen = true"
          />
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
              <span v-if="detecting(analysis)" class="phase text-medium-emphasis">
                {{ analysis.conflict_checks_done }}/{{ analysis.conflict_checks_total }} conflict checks
              </span>
            </td>
            <td>{{ analysis.extractor }}</td>
            <td class="text-end">{{ analysis.documents_total }}</td>
            <td class="text-end">
              <span class="sections">
                <template v-if="analysis.sections_failed">
                  <span class="text-error">{{ analysis.sections_failed }} failed</span>
                  <span v-if="canRetry(analysis)" class="retry" @click.stop @keydown.enter.stop>
                    <IconButton
                      icon="lottie:retry"
                      :label="`Retry the ${analysis.sections_failed} failed sections, then detect conflicts again`"
                      :icon-size="ICON_SIZE.outline"
                      size="x-small"
                      :disabled="retrying.has(analysis.id)"
                      @click="retry(analysis)"
                    />
                  </span>
                  <span>·</span>
                </template>
                {{ analysis.sections_done }}/{{ analysis.sections_total }}
              </span>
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
    <RedownloadDialog
      v-if="repository"
      v-model:open="redownloadOpen"
      :project="project"
      @redownloaded="emit('updated', $event)"
    />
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
import { cancelAnalysis, deleteAnalysis, retryAnalysis } from '@/api/analyses'
import { deleteProject, listAnalyses, startAnalysis } from '@/api/projects'
import { usePolling } from '@/composables/usePolling'
import AnalysisStatusChip from '@/components/projects/AnalysisStatusChip.vue'
import RedownloadDialog from '@/components/projects/RedownloadDialog.vue'
import RenameProjectDialog from '@/components/projects/RenameProjectDialog.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import IconButton from '@/components/ui/IconButton.vue'
import { ICON_SIZE } from '@/config/iconSizes'
import { formatDate, shortenPath } from '@/utils/format'
import { displayUrl, shortCommit } from '@/utils/repository'
import { isFinished, type Analysis, type Project } from '@/types/api'

type DeleteTarget = { kind: 'project' } | { kind: 'analysis'; analysis: Analysis }

const props = defineProps<{ project: Project }>()
const emit = defineEmits<{ deleted: [projectId: number]; renamed: [project: Project]; updated: [project: Project] }>()

const router = useRouter()
const analyses = ref<Analysis[]>([])
const error = ref('')
const starting = ref(false)
const polling = usePolling(load)
const renameOpen = ref(false)
const redownloadOpen = ref(false)
const confirmOpen = ref(false)
const deleteTarget = ref<DeleteTarget>({ kind: 'project' })
const deleting = ref(false)
const deleteError = ref('')
const stopping = ref(new Set<number>())
const retrying = ref(new Set<number>())
const copied = ref(false)
const COPIED_RESET_MS = 1500
let copiedTimer: ReturnType<typeof setTimeout> | undefined

const running = computed(() => analyses.value.some((analysis) => !isFinished(analysis.status)))
const repository = computed(() => (props.project.source === 'git' ? props.project.repository : undefined))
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
  const counted = `its ${count} ${count === 1 ? 'analysis' : 'analyses'}`
  return {
    title: `Delete project “${props.project.name}”?`,
    message: repository.value
      ? `This removes the project, ${counted} and the downloaded copy of the repository. The remote repository is not touched.`
      : `This removes the project and ${counted}. ${NOT_TOUCHED}`,
    action: 'Delete project',
  }
})

onMounted(load)
onBeforeUnmount(() => clearTimeout(copiedTimer))

async function copyLocation() {
  try {
    await navigator.clipboard.writeText(repository.value?.url ?? props.project.root_path)
    copied.value = true
    clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => (copied.value = false), COPIED_RESET_MS)
  } catch (failure) {
    error.value = `Could not copy: ${(failure as Error).message}`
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

// Once every section is extracted, a running analysis is checking conflicts, which the Sections column does not show.
function detecting(analysis: Analysis) {
  return !isFinished(analysis.status) && analysis.conflict_checks_total > 0
}
// Matches the backend rule: a retry needs a finished run whose extraction reached every section.
function canRetry(analysis: Analysis) {
  return isFinished(analysis.status) && analysis.sections_done === analysis.sections_total
}
async function retry(analysis: Analysis) {
  retrying.value.add(analysis.id)
  try {
    await retryAnalysis(analysis.id)
    await load()
  } catch (failure) {
    error.value = (failure as Error).message
  } finally {
    retrying.value.delete(analysis.id)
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
.sync-info {
  margin-left: 8px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 0.75rem;
}

.clickable {
  cursor: pointer;
}
/* Inline flex keeps the retry button on the text's centre line without growing the row. */
.sections {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  white-space: nowrap;
}
.phase {
  margin-left: 6px;
  font-size: 0.75rem;
  white-space: nowrap;
}
.retry {
  display: inline-flex;
  margin: -4px -2px;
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
