<template>
  <div class="details pa-4">
    <div class="d-flex align-start mb-3">
      <div class="flex-grow-1 min-width-0">
        <div class="text-overline">{{ heading }}</div>
        <h2 class="text-h6 label">
          {{ paths[0] }}
          <span class="text-medium-emphasis" aria-label="and">↔</span>
          {{ paths[1] }}
        </h2>
      </div>
      <IconButton icon="lottie:cross" label="Close details" :icon-size="ICON_SIZE.dismiss" @click="emit('close')" />
    </div>
    <ConflictCard v-for="conflict in conflicts" :key="conflict.id" :conflict="conflict" class="mb-3" @open="emit('open', $event)" />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import ConflictCard from '@/components/conflicts/ConflictCard.vue'
import IconButton from '@/components/ui/IconButton.vue'
import { ICON_SIZE } from '@/config/iconSizes'
import { conflictSides } from '@/utils/conflicts'
import type { Conflict, Directive } from '@/types/api'

/** The conflicts between one pair of files, shown when their conflict line is selected on the graph. */
const props = defineProps<{ conflicts: Conflict[] }>()
const emit = defineEmits<{ open: [directive: Directive]; close: [] }>()

const paths = computed(() => {
  const first = props.conflicts[0]
  return first ? conflictSides(first).map((directive) => directive.document_path) : ['', '']
})
const heading = computed(() => {
  const definite = props.conflicts.filter((conflict) => conflict.verdict === 'conflict').length
  const possible = props.conflicts.length - definite
  const parts = [
    definite && `${definite} ${definite === 1 ? 'conflict' : 'conflicts'}`,
    possible && `${possible} possible`,
  ].filter(Boolean)
  return parts.join(' · ')
})
</script>

<style scoped>
.min-width-0 {
  min-width: 0;
}
.label {
  word-break: break-word;
  line-height: 1.3;
}
</style>
