<template>
  <v-dialog v-model="open" max-width="480" :persistent="loading">
    <v-card :title="title">
      <v-card-text>
        <p class="text-body-1">{{ message }}</p>
        <v-alert v-if="error" type="error" variant="tonal" density="compact" class="mt-4">{{ error }}</v-alert>
      </v-card-text>
      <v-card-actions>
        <v-spacer />
        <v-btn variant="tonal" :disabled="loading" @click="open = false">Cancel</v-btn>
        <v-btn color="danger" variant="flat" :loading="loading" @click="emit('confirm')">
          <template #prepend><v-icon icon="lottie:trash" :size="ICON_SIZE.confirm" /></template>
          {{ confirmLabel }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { ICON_SIZE } from '@/config/iconSizes'
const open = defineModel<boolean>('open', { required: true })

defineProps<{ title: string; message: string; confirmLabel: string; loading?: boolean; error?: string }>()
const emit = defineEmits<{ confirm: [] }>()
</script>
