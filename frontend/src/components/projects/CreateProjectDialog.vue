<template>
  <v-dialog v-model="open" max-width="600" :persistent="saving" scrollable>
    <v-card title="New project">
      <v-card-text>
        <v-btn-toggle
          v-model="source"
          mandatory
          density="compact"
          variant="outlined"
          divided
          class="mb-5"
          aria-label="Project source"
          :disabled="saving"
        >
          <v-btn value="local" prepend-icon="lottie:folder-upload">Local folder</v-btn>
          <v-btn value="git" prepend-icon="lottie:github">Git repository</v-btn>
        </v-btn-toggle>

        <v-form ref="form" :disabled="saving" @submit.prevent="submit">
          <v-text-field
            v-model="name"
            label="Name"
            :placeholder="defaultName"
            :persistent-placeholder="!!defaultName"
            :hint="defaultName ? 'Leave empty to use the placeholder' : ''"
            :rules="[nameRule]"
            autofocus
          />

          <template v-if="source === 'local'">
            <v-text-field
              v-model="rootPath"
              label="Agent configuration folder"
              hint="Absolute path on the machine running the backend"
              persistent-hint
              spellcheck="false"
              :rules="[required, absolute]"
            >
              <template #append-inner>
                <IconButton
                  icon="lottie:folder-upload"
                  label="Browse folders"
                  :icon-size="ICON_SIZE.control"
                  @click="pickerOpen = true"
                />
              </template>
            </v-text-field>
          </template>

          <template v-else>
            <v-text-field
              v-model="url"
              label="Repository URL"
              placeholder="https://github.com/owner/repo.git"
              hint="HTTPS address of a public or private repository"
              persistent-hint
              spellcheck="false"
              :rules="[required, https]"
              class="mb-2"
            />
            <v-text-field
              v-model="branch"
              label="Branch"
              :placeholder="defaultBranch || 'Default branch'"
              persistent-placeholder
              hint="Leave empty to use the repository's default branch"
              persistent-hint
              spellcheck="false"
              class="mb-2"
            />
            <v-switch v-model="isPrivate" label="Private repository" color="primary" density="compact" hide-details class="mb-2" />
            <GitCredentialFields
              v-if="isPrivate"
              v-model:username="username"
              v-model:token="token"
              token-hint="Needs read access to the repository. Stored encrypted on the backend."
              class="mb-4"
            />
            <GitConnectionTest
              :test="test"
              :label="isPrivate ? 'Test credentials' : 'Test connection'"
              :disabled="!isHttps || saving"
              :input-key="remoteKey"
              @tested="defaultBranch = $event.default_branch"
            />
          </template>
        </v-form>
        <p v-if="saving && source === 'git'" class="text-body-2 text-medium-emphasis mt-4" aria-live="polite">
          Downloading the repository. Large repositories can take a minute.
        </p>
        <v-alert v-if="error" type="error" variant="tonal" density="compact" class="mt-4">{{ error }}</v-alert>
      </v-card-text>
      <v-card-actions>
        <v-spacer />
        <v-btn variant="tonal" :disabled="saving" @click="open = false">Cancel</v-btn>
        <v-btn color="primary" variant="flat" :loading="saving" @click="submit">
          {{ source === 'git' ? 'Download and create' : 'Create' }}
        </v-btn>
      </v-card-actions>
    </v-card>

    <FolderPickerDialog v-model:open="pickerOpen" :initial-path="rootPath" @selected="rootPath = $event" />
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { createGitProject, createProject, testRemote, type GitRemoteInput } from '@/api/projects'
import FolderPickerDialog from '@/components/projects/FolderPickerDialog.vue'
import GitConnectionTest from '@/components/projects/GitConnectionTest.vue'
import GitCredentialFields from '@/components/projects/GitCredentialFields.vue'
import IconButton from '@/components/ui/IconButton.vue'
import { ICON_SIZE } from '@/config/iconSizes'
import { folderName, repositoryName } from '@/utils/repository'
import type { Project, ProjectSource } from '@/types/api'

const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ created: [project: Project] }>()

const form = ref<{ validate: () => Promise<{ valid: boolean }> }>()
const source = ref<ProjectSource>('local')
const name = ref('')
const rootPath = ref('')
const url = ref('')
const branch = ref('')
const isPrivate = ref(false)
const username = ref('')
const token = ref('')
const defaultBranch = ref('')
const pickerOpen = ref(false)
const saving = ref(false)
const error = ref('')

const required = (value: string) => !!value.trim() || 'Required'
const absolute = (value: string) => value.trim().startsWith('/') || 'Must be an absolute path'
const https = (value: string) => /^https:\/\/\S+$/i.test(value.trim()) || 'Must start with https://'

const isHttps = computed(() => https(url.value) === true)
const defaultName = computed(() => (source.value === 'git' ? repositoryName(url.value) : folderName(rootPath.value)))
const nameRule = (value: string) => !!value.trim() || !!defaultName.value || 'Required'

const remote = computed<GitRemoteInput>(() => ({
  url: url.value.trim(),
  branch: branch.value.trim(),
  username: isPrivate.value ? username.value.trim() : '',
  token: isPrivate.value ? token.value.trim() : '',
}))
const remoteKey = computed(() => JSON.stringify(remote.value))

watch(open, (isOpen) => {
  if (!isOpen) return
  source.value = 'local'
  name.value = ''
  rootPath.value = ''
  url.value = ''
  branch.value = ''
  isPrivate.value = false
  username.value = ''
  token.value = ''
  defaultBranch.value = ''
  error.value = ''
})

watch(source, () => (error.value = ''))
watch(url, () => (defaultBranch.value = ''))

const test = () => testRemote(remote.value)

async function submit() {
  const result = await form.value?.validate()
  if (!result?.valid) return
  saving.value = true
  error.value = ''
  const projectName = name.value.trim() || defaultName.value
  try {
    const project =
      source.value === 'git'
        ? await createGitProject(projectName, remote.value)
        : await createProject(projectName, rootPath.value.trim())
    emit('created', project)
    open.value = false
  } catch (failure) {
    error.value = (failure as Error).message
  } finally {
    saving.value = false
  }
}
</script>
