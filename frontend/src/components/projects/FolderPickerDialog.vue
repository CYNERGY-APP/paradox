<template>
  <v-dialog v-model="open" max-width="640" scrollable>
    <v-card title="Select a folder">
      <v-card-text class="picker">
        <p class="text-body-2 text-medium-emphasis mb-3">
          Folders on the machine running the backend. Open a folder, then select it.
        </p>
        <div class="d-flex align-center ga-2 mb-2">
          <IconButton
            icon="mdi-arrow-up"
            label="Parent folder"
            :disabled="!listing?.parent || loading"
            :icon-size="ICON_SIZE.control"
            @click="go(listing!.parent)"
          />
          <v-text-field
            v-model="typedPath"
            density="compact"
            variant="outlined"
            label="Path"
            hide-details
            spellcheck="false"
            @keydown.enter.prevent="go(typedPath)"
          />
        </div>
        <div v-if="listing?.shortcuts.length" class="d-flex flex-wrap ga-2 mb-2">
          <v-chip
            v-for="shortcut in listing.shortcuts"
            :key="shortcut"
            size="small"
            variant="outlined"
            :color="shortcut === listing.path ? 'primary' : undefined"
            @click="go(shortcut)"
          >
            {{ shortcut }}
          </v-chip>
        </div>
        <v-switch v-model="showHidden" label="Show hidden folders" density="compact" color="primary" hide-details />
        <v-progress-linear v-if="loading" indeterminate class="my-2" />
        <v-alert v-if="error" type="error" variant="tonal" density="compact" class="my-2">{{ error }}</v-alert>
        <v-list v-if="listing" density="compact" class="folders" aria-label="Sub-folders">
          <v-list-item
            v-for="folder in visibleFolders"
            :key="folder.path"
            :title="folder.name"
            prepend-icon="mdi-folder-outline"
            :class="{ 'text-medium-emphasis': folder.hidden }"
            @click="go(folder.path)"
          />
          <v-list-item v-if="!visibleFolders.length" disabled title="No sub-folders" />
        </v-list>
        <p v-if="listing?.truncated" class="text-caption text-medium-emphasis mt-1">
          Only the first {{ listing.folders.length }} folders are shown. Type a path to go further.
        </p>
      </v-card-text>
      <v-divider />
      <v-card-actions>
        <span v-if="listing" class="text-body-2 text-medium-emphasis ml-2" aria-live="polite">{{ markdownSummary }}</span>
        <v-spacer />
        <v-btn variant="tonal" @click="open = false">Cancel</v-btn>
        <v-btn color="primary" variant="flat" :disabled="!listing || loading" @click="select">Select this folder</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { listFolders } from '@/api/folders'
import IconButton from '@/components/ui/IconButton.vue'
import { ICON_SIZE } from '@/config/iconSizes'
import type { FolderListing } from '@/types/api'

const open = defineModel<boolean>('open', { required: true })
const props = defineProps<{ initialPath?: string }>()
const emit = defineEmits<{ selected: [path: string] }>()

const listing = ref<FolderListing>()
const typedPath = ref('')
const showHidden = ref(false)
const loading = ref(false)
const error = ref('')
// Only the latest navigation may update the view, so a slow listing cannot overwrite a newer one.
let requestId = 0

const visibleFolders = computed(() => (listing.value?.folders ?? []).filter((folder) => showHidden.value || !folder.hidden))

const markdownSummary = computed(() => {
  const count = listing.value?.markdown_files ?? 0
  if (!count) return 'No Markdown files directly in this folder'
  return `${count} Markdown ${count === 1 ? 'file' : 'files'} directly in this folder`
})

watch(open, (isOpen) => {
  if (!isOpen) return
  error.value = ''
  go(props.initialPath?.trim() ?? '')
})

async function go(path: string) {
  const id = ++requestId
  loading.value = true
  error.value = ''
  try {
    const result = await listFolders(path.trim())
    if (id !== requestId) return
    listing.value = result
    typedPath.value = result.path
  } catch (failure) {
    if (id !== requestId) return
    error.value = (failure as Error).message
    // A bad start path (for example a deleted folder) falls back to the first shortcut.
    if (!listing.value && path) await go('')
  } finally {
    if (id === requestId) loading.value = false
  }
}

function select() {
  if (!listing.value) return
  emit('selected', listing.value.path)
  open.value = false
}
</script>

<style scoped>
.picker {
  min-height: 420px;
}

.folders {
  max-height: 320px;
  overflow-y: auto;
  background: transparent;
  border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  border-radius: 4px;
  margin-top: 8px;
}
</style>
