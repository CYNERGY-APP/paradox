<template>
  <v-tooltip :text="label" location="bottom">
    <template #activator="{ props: tooltip }">
      <!-- The wrapper keeps the tooltip working while the button is disabled. -->
      <span v-bind="tooltip" class="d-inline-flex">
        <v-btn
          :icon="iconSize ? true : icon"
          :to="to"
          :aria-label="label"
          :disabled="disabled"
          :color="color"
          :size="size"
          variant="text"
          density="comfortable"
          @click="emit('click')"
        >
          <!-- Only pass a slot when sizing the icon: any default slot makes v-btn ignore its icon prop. -->
          <template v-if="iconSize" #default>
            <v-icon :icon="icon" :size="iconSize" />
          </template>
        </v-btn>
      </span>
    </template>
  </v-tooltip>
</template>

<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'

defineProps<{
  icon: string
  label: string
  to?: RouteLocationRaw
  disabled?: boolean
  color?: string
  size?: string
  /** Icon size in px, for buttons that must stay smaller than Vuetify's size steps allow. */
  iconSize?: number
}>()
const emit = defineEmits<{ click: [] }>()
</script>
