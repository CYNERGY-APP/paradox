<template>
  <v-dialog v-model="open" max-width="480">
    <v-card title="Rename project">
      <v-card-text>
        <v-form ref="form" @submit.prevent="submit">
          <v-text-field
            v-model="name"
            label="Name"
            :rules="[required, maxLength]"
            :counter="MAX_NAME_LENGTH"
            autofocus
            @focus="selectAll"
          />
        </v-form>
        <v-alert v-if="error" type="error" variant="tonal" density="compact" class="mt-4">{{ error }}</v-alert>
      </v-card-text>
      <v-card-actions>
        <v-spacer />
        <v-btn variant="tonal" @click="open = false">Cancel</v-btn>
        <v-btn color="primary" variant="flat" :loading="saving" @click="submit">Save</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { renameProject } from '@/api/projects'
import type { Project } from '@/types/api'

// Matches maxProjectNameLength in the backend.
const MAX_NAME_LENGTH = 200

const props = defineProps<{ project: Project }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ renamed: [project: Project] }>()

const form = ref<{ validate: () => Promise<{ valid: boolean }> }>()
const name = ref('')
const saving = ref(false)
const error = ref('')

const required = (value: string) => !!value.trim() || 'Required'
const maxLength = (value: string) =>
  [...value.trim()].length <= MAX_NAME_LENGTH || `At most ${MAX_NAME_LENGTH} characters`

watch(open, (isOpen) => {
  if (!isOpen) return
  name.value = props.project.name
  error.value = ''
})

function selectAll(event: FocusEvent) {
  ;(event.target as HTMLInputElement).select()
}

async function submit() {
  const result = await form.value?.validate()
  if (!result?.valid) return
  const trimmed = name.value.trim()
  if (trimmed === props.project.name) {
    open.value = false
    return
  }
  saving.value = true
  error.value = ''
  try {
    emit('renamed', await renameProject(props.project.id, trimmed))
    open.value = false
  } catch (failure) {
    error.value = (failure as Error).message
  } finally {
    saving.value = false
  }
}
</script>
