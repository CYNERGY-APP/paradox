<template>
  <div class="search-bar" role="search">
    <!-- The label is the magnifier's trigger: hovering or focusing the field plays its animation. -->
    <label class="query" data-lottie-trigger>
      <v-icon icon="lottie:magnifier" :size="ICON_SIZE.outline" class="magnifier" aria-hidden="true" />
      <input
        ref="field"
        v-model="query"
        class="field"
        type="text"
        placeholder="Search in file"
        aria-label="Search in file"
        spellcheck="false"
        autocomplete="off"
        @keydown.enter.exact.prevent="emit('next')"
        @keydown.shift.enter.prevent="emit('previous')"
      />
    </label>
    <IconButton v-if="query" icon="lottie:cross" label="Clear search" :icon-size="ICON_SIZE.outline" @click="clear" />
    <div class="toggles">
      <v-tooltip v-for="toggle in TOGGLES" :key="toggle.key" :text="toggle.label" location="bottom">
        <template #activator="{ props: tooltip }">
          <v-btn
            v-bind="tooltip"
            class="toggle text-none"
            variant="text"
            size="small"
            density="comfortable"
            :active="options[toggle.key]"
            :aria-pressed="options[toggle.key]"
            :aria-label="toggle.label"
            @click="flip(toggle.key)"
          >
            {{ toggle.text }}
          </v-btn>
        </template>
      </v-tooltip>
    </div>
    <span class="count" :class="{ 'text-error': status.error }" aria-live="polite">{{ status.text }}</span>
    <IconButton icon="lottie:arrow-long-up" label="Previous match (Shift+Enter)" :icon-size="ICON_SIZE.outline" :disabled="!total" @click="emit('previous')" />
    <IconButton icon="lottie:arrow-long-down" label="Next match (Enter)" :icon-size="ICON_SIZE.outline" :disabled="!total" @click="emit('next')" />
    <!-- Extra controls for the content below, such as a view switch. -->
    <div v-if="$slots.default" class="extra">
      <slot />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import IconButton from '@/components/ui/IconButton.vue'
import { ICON_SIZE } from '@/config/iconSizes'
import type { SearchOptions } from '@/utils/textSearch'

const props = defineProps<{
  total: number
  /** 0-based index of the selected match. */
  current: number
  invalid: boolean
  /** True when the search stopped at the match limit, so `total` is a lower bound. */
  capped: boolean
}>()
const emit = defineEmits<{ next: []; previous: [] }>()
const query = defineModel<string>('query', { required: true })
const options = defineModel<SearchOptions>('options', { required: true })

const TOGGLES: { key: keyof SearchOptions; text: string; label: string }[] = [
  { key: 'matchCase', text: 'Cc', label: 'Match case' },
  { key: 'wholeWord', text: 'W', label: 'Words' },
  { key: 'regex', text: '.*', label: 'Regex' },
]

const field = ref<HTMLInputElement | null>(null)

const status = computed(() => {
  if (!query.value) return { text: '', error: false }
  if (props.invalid) return { text: 'Invalid regex', error: true }
  if (!props.total) return { text: '0 results', error: true }
  return { text: `${props.current + 1}/${props.total}${props.capped ? '+' : ''}`, error: false }
})

function flip(key: keyof SearchOptions) {
  options.value = { ...options.value, [key]: !options.value[key] }
}

function clear() {
  query.value = ''
  field.value?.focus()
}

defineExpose({
  focus: () => {
    field.value?.focus()
    field.value?.select()
  },
})
</script>

<style scoped>
.search-bar {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 4px 12px 4px 16px;
  background: rgba(0, 0, 0, 0.18);
}
.query {
  display: flex;
  flex: 1;
  align-items: center;
  min-width: 0;
  cursor: text;
}
.magnifier {
  margin-right: 10px;
  opacity: 0.7;
}
.field {
  flex: 1;
  min-width: 0;
  height: 32px;
  color: inherit;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 13px;
  background: none;
  border: none;
  outline: none;
}
.field::placeholder {
  color: rgba(var(--v-theme-on-surface), 0.45);
}
.toggles {
  display: flex;
  gap: 2px;
  margin: 0 8px;
  padding: 0 8px;
  border-left: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  border-right: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}
.toggle {
  min-width: 32px !important;
  padding: 0 6px !important;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 13px;
  letter-spacing: 0;
}
.extra {
  display: flex;
  align-items: center;
  margin-left: 8px;
  padding-left: 12px;
  border-left: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}
.count {
  min-width: 88px;
  padding: 0 8px;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  text-align: right;
  color: rgba(var(--v-theme-on-surface), 0.65);
}
</style>
