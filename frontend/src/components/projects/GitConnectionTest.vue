<template>
  <div>
    <v-btn variant="tonal" :loading="testing" :disabled="disabled" @click="run">
      <template #prepend><v-icon icon="lottie:test-tubes" :size="ICON_SIZE.button" /></template>
      {{ label }}
    </v-btn>
    <div aria-live="polite">
      <v-alert v-if="result" type="success" variant="tonal" density="compact" class="mt-3">{{ result }}</v-alert>
      <v-alert v-else-if="error" type="error" variant="tonal" density="compact" class="mt-3">{{ error }}</v-alert>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { ICON_SIZE } from '@/config/iconSizes'
import { describeRemote } from '@/utils/repository'
import type { RemoteInfo } from '@/types/api'

const props = defineProps<{
  test: () => Promise<RemoteInfo>
  label: string
  disabled?: boolean
  /** Any change to the tested input; the shown result is cleared because it no longer applies. */
  inputKey: string
}>()
const emit = defineEmits<{ tested: [info: RemoteInfo] }>()

const testing = ref(false)
const result = ref('')
const error = ref('')

watch(
  () => props.inputKey,
  () => {
    result.value = ''
    error.value = ''
  },
)

async function run() {
  testing.value = true
  result.value = ''
  error.value = ''
  try {
    const info = await props.test()
    result.value = describeRemote(info)
    emit('tested', info)
  } catch (failure) {
    error.value = (failure as Error).message
  } finally {
    testing.value = false
  }
}
</script>
