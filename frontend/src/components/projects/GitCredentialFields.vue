<template>
  <div>
    <v-text-field
      v-model="username"
      label="Username"
      hint="Required for Bitbucket. GitHub and GitLab accept any value with a token."
      persistent-hint
      autocomplete="off"
      spellcheck="false"
      class="mb-2"
    />
    <v-text-field
      v-model="token"
      label="Access token or password"
      :hint="tokenHint"
      persistent-hint
      :type="showToken ? 'text' : 'password'"
      autocomplete="new-password"
      spellcheck="false"
      :append-inner-icon="showToken ? 'mdi-eye-off-outline' : 'mdi-eye-outline'"
      @click:append-inner="showToken = !showToken"
    />
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'

const username = defineModel<string>('username', { required: true })
const token = defineModel<string>('token', { required: true })
defineProps<{ tokenHint: string }>()

const showToken = ref(false)
</script>
