<template>
  <v-app>
    <v-app-bar density="compact" flat border>
      <v-app-bar-title>
        <router-link to="/" class="brand" aria-label="Paradox, go to projects">
          <img :src="logo" alt="" class="brand-mark" aria-hidden="true" /><span class="brand-text" aria-hidden="true"><span
              v-for="(letter, index) in letters"
              :key="index"
              :style="{ textShadow: letter.shadow }"
            >{{ letter.char }}</span></span>
        </router-link>
      </v-app-bar-title>
      <v-spacer />
      <div :id="APP_BAR_STATUS_ID" class="mr-4" />
      <ProjectTrends v-if="analysisId" :analysis-id="analysisId" class="mr-4 d-none d-md-flex" />
    </v-app-bar>
    <v-main>
      <router-view />
    </v-main>
  </v-app>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import logo from '@/assets/icons/logo/plogog.svg'
import ProjectTrends from '@/components/projects/ProjectTrends.vue'
import { APP_BAR_STATUS_ID } from '@/config/layout'

const route = useRoute()
// Trends belong to one project, so they show only on an analysis page.
const analysisId = computed(() => (route.name === 'analysis' ? Number(route.params.id) || null : null))

const BRAND_REST = 'aradox'
const NEON_YELLOW = '#fff01f'
const SHADE_OFFSET_PX = 2

// Every second letter, starting with "r", gets a solid shade in its own random direction,
// chosen again on every page load.
const isShaded = (index: number) => index % 2 === 1

const letters = [...BRAND_REST].map((char, index) => {
  if (!isShaded(index)) return { char, shadow: 'none' }
  const angle = Math.random() * 2 * Math.PI
  const x = (Math.cos(angle) * SHADE_OFFSET_PX).toFixed(2)
  const y = (Math.sin(angle) * SHADE_OFFSET_PX).toFixed(2)
  return { char, shadow: `${x}px ${y}px 0 ${NEON_YELLOW}` }
})
</script>

<style scoped>
/* The mark is the "P". In its 320-unit viewBox the stem runs x 59–103 down to y 277, and the top
   of the P reaches x 261. The text starts a little right of the stem, on the stem's baseline, so it
   sits tucked under the top of the P. */
.brand {
  --mark: 2.6em;
  color: inherit;
  text-decoration: none;
  font-weight: 600;
  white-space: nowrap;
}
.brand-mark {
  height: var(--mark);
  width: var(--mark);
  margin-left: calc(var(--mark) * -59 / 320);
  /* Drops the image by its bottom padding so the glyph's bottom edge (y 277) is on the baseline. */
  vertical-align: calc(var(--mark) * -43 / 320);
}
.brand-text {
  /* Starts at x 124 of the mark, leaving a gap of about 20 units after the stem. */
  margin-left: calc(var(--mark) * (124 - 320) / 320);
  /* Sits slightly above the stem's foot rather than exactly on it. */
  position: relative;
  top: -2px;
}
</style>
