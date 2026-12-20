<template>
  <v-dialog v-model="open" max-width="560" :persistent="saving" scrollable>
    <v-card title="Redownload repository">
      <v-card-text v-if="repository">
        <p class="text-body-1 mb-4">
          Replaces the local copy with a fresh download of
          <strong>{{ repository.requested_branch || `the default branch (${repository.branch})` }}</strong>.
          Existing analyses are kept.
        </p>
        <dl class="facts text-body-2 mb-4">
          <dt>Repository</dt>
          <dd class="mono">{{ displayUrl(repository.url) }}</dd>
          <dt>Current commit</dt>
          <dd class="mono">{{ shortCommit(repository.commit) }}</dd>
          <dt>Downloaded</dt>
          <dd>{{ formatDate(repository.synced_at) }}</dd>
          <dt>Credentials</dt>
          <dd>{{ savedCredentials }}</dd>
        </dl>

        <v-switch
          v-model="replaceCredentials"
          :label="repository.has_credentials ? 'Use different credentials' : 'Add credentials'"
          color="primary"
          density="compact"
          hide-details
          :disabled="saving"
          class="mb-2"
        />
        <GitCredentialFields
          v-if="replaceCredentials"
          v-model:username="username"
          v-model:token="token"
          token-hint="Saved, encrypted, only after the download succeeds."
          class="mb-4"
        />
        <GitConnectionTest
          :test="test"
          :label="replaceCredentials ? 'Test new credentials' : repository.has_credentials ? 'Test saved credentials' : 'Test connection'"
          :disabled="saving || (replaceCredentials && !token.trim())"
          :input-key="credentialsKey"
        />
        <p v-if="saving" class="text-body-2 text-medium-emphasis mt-4" aria-live="polite">
          Downloading the repository. Large repositories can take a minute.
        </p>
        <v-alert v-if="error" type="error" variant="tonal" density="compact" class="mt-4">{{ error }}</v-alert>
      </v-card-text>
      <v-card-actions>
        <v-spacer />
        <v-btn variant="tonal" :disabled="saving" @click="open = false">Cancel</v-btn>
        <v-btn
          color="primary"
          variant="flat"
          :loading="saving"
          :disabled="replaceCredentials && !token.trim()"
          @click="redownload"
        >
          <template #prepend><v-icon icon="lottie:file-refresh" :size="ICON_SIZE.confirm" /></template>
          Redownload
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { redownloadProject, testProjectRemote } from '@/api/projects'
import GitConnectionTest from '@/components/projects/GitConnectionTest.vue'
import GitCredentialFields from '@/components/projects/GitCredentialFields.vue'
import { ICON_SIZE } from '@/config/iconSizes'
import { formatDate } from '@/utils/format'
import { displayUrl, shortCommit } from '@/utils/repository'
import type { GitCredentials, Project } from '@/types/api'

const props = defineProps<{ project: Project }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ redownloaded: [project: Project] }>()

const replaceCredentials = ref(false)
const username = ref('')
const token = ref('')
const saving = ref(false)
const error = ref('')

const repository = computed(() => props.project.repository)

const savedCredentials = computed(() => {
  const repo = repository.value
  if (!repo?.has_credentials) return 'None (public repository)'
  return repo.username ? `Token for ${repo.username}` : 'Token'
})

// An empty token tells the backend to use the saved credentials.
const credentials = computed<GitCredentials>(() =>
  replaceCredentials.value ? { username: username.value.trim(), token: token.value.trim() } : { username: '', token: '' },
)
const credentialsKey = computed(() => JSON.stringify(credentials.value))

watch(open, (isOpen) => {
  if (!isOpen) return
  replaceCredentials.value = false
  username.value = repository.value?.username ?? ''
  token.value = ''
  error.value = ''
})

const test = () => testProjectRemote(props.project.id, credentials.value)

async function redownload() {
  saving.value = true
  error.value = ''
  try {
    emit('redownloaded', await redownloadProject(props.project.id, credentials.value))
    open.value = false
  } catch (failure) {
    error.value = (failure as Error).message
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.facts {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 4px 16px;
}

.facts dt {
  color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
}

.facts dd {
  min-width: 0;
  overflow-wrap: anywhere;
}

.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}
</style>
