<template>
  <v-tooltip :text="analysis.error" :disabled="!analysis.error" location="top">
    <template #activator="{ props: tooltip }">
      <v-chip v-bind="tooltip" size="small" :color="STATUS_COLORS[analysis.status]" variant="tonal">
        {{ analysis.status }}
      </v-chip>
    </template>
  </v-tooltip>
</template>

<script setup lang="ts">
import type { Analysis, AnalysisStatus } from '@/types/api'

defineProps<{ analysis: Analysis }>()

const STATUS_COLORS: Record<AnalysisStatus, string> = {
  pending: 'grey',
  running: 'info',
  completed: 'success',
  failed: 'error',
  stopped: 'warning',
}
</script>
