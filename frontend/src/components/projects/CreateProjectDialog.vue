<template>
  <v-dialog v-model="open" max-width="560">
    <v-card title="New project">
      <v-card-text>
        <v-form ref="form" @submit.prevent="submit">
          <v-text-field v-model="name" label="Name" :rules="[required]" autofocus />
          <v-text-field
            v-model="rootPath"
            label="Agent configuration folder"
            hint="Absolute path on the machine running the backend"
            persistent-hint
            :rules="[required, absolute]"
          />
        </v-form>
        <v-alert v-if="error" type="error" variant="tonal" density="compact" class="mt-4">{{ error }}</v-alert>
      </v-card-text>
      <v-card-actions>
        <v-spacer />
        <v-btn variant="tonal" @click="open = false">Cancel</v-btn>
        <v-btn color="primary" variant="flat" :loading="saving" @click="submit">Create</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { createProject } from '@/api/projects'
import type { Project } from '@/types/api'

const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ created: [project: Project] }>()

const form = ref<{ validate: () => Promise<{ valid: boolean }> }>()
const name = ref('')
const rootPath = ref('')
const saving = ref(false)
const error = ref('')

const required = (value: string) => !!value.trim() || 'Required'
const absolute = (value: string) => value.trim().startsWith('/') || 'Must be an absolute path'

watch(open, (isOpen) => {
  if (!isOpen) return
  name.value = ''
  rootPath.value = ''
  error.value = ''
})

async function submit() {
  const result = await form.value?.validate()
  if (!result?.valid) return
  saving.value = true
  error.value = ''
  try {
    const project = await createProject(name.value.trim(), rootPath.value.trim())
    emit('created', project)
    open.value = false
  } catch (failure) {
    error.value = (failure as Error).message
  } finally {
    saving.value = false
  }
}
</script>
