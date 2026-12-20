<template>
  <BackgroundShapes :content-width="CONTENT_MAX_WIDTH" />
  <v-container :max-width="CONTENT_MAX_WIDTH" class="projects">
    <div class="d-flex align-center mb-4">
      <h1 class="text-h5">Projects</h1>
      <v-spacer />
      <v-btn variant="tonal" class="solid-tonal" @click="dialogOpen = true">
        <template #prepend><v-icon icon="lottie:plus" :size="ICON_SIZE.button" /></template>
        New project
      </v-btn>
    </div>
    <v-progress-linear v-if="loading" indeterminate class="mb-4" />
    <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>
    <v-empty-state
      v-if="!loading && !error && !projects.length"
      icon="lottie:network-alt"
      title="No projects yet"
      text="Add a folder or a Git repository with your agent's Markdown files (SOUL.md, AGENTS.md, workflows, skills) to analyze it."
    />
    <ProjectCard
      v-for="project in projects"
      :key="project.id"
      :project="project"
      @deleted="onDeleted"
      @renamed="onUpdated"
      @updated="onUpdated"
    />
    <CreateProjectDialog v-model:open="dialogOpen" @created="onCreated" />
  </v-container>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { listProjects } from '@/api/projects'
import { ICON_SIZE } from '@/config/iconSizes'
import BackgroundShapes from '@/components/ui/BackgroundShapes.vue'
import CreateProjectDialog from '@/components/projects/CreateProjectDialog.vue'
import ProjectCard from '@/components/projects/ProjectCard.vue'
import type { Project } from '@/types/api'

const CONTENT_MAX_WIDTH = 1100
const projects = ref<Project[]>([])
const loading = ref(true)
const error = ref('')
const dialogOpen = ref(false)

onMounted(async () => {
  try {
    projects.value = await listProjects()
  } catch (failure) {
    error.value = (failure as Error).message
  } finally {
    loading.value = false
  }
})

function onDeleted(projectId: number) {
  projects.value = projects.value.filter((project) => project.id !== projectId)
}

function onUpdated(updated: Project) {
  projects.value = projects.value.map((project) => (project.id === updated.id ? updated : project))
}

function onCreated(project: Project) {
  projects.value = [project, ...projects.value]
}
</script>
<style scoped>
/* Keeps the page above the fixed background shapes. */
.projects {
  position: relative;
  z-index: 1;
}
/* Tonal buttons are a translucent tint over whatever is behind them. Backing it with the page
   colour keeps the same look without the background figures showing through. */
.solid-tonal {
  background-color: rgb(var(--v-theme-background));
}
</style>
