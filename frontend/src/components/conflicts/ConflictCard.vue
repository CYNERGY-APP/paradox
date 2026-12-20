<template>
  <article class="card" :class="conflict.verdict" :aria-label="cardLabel">
    <div class="card-header mb-3">
      <v-chip size="small" variant="flat" :color="CONFLICT_VERDICT_STYLE[conflict.verdict].color">
        {{ CONFLICT_VERDICT_STYLE[conflict.verdict].label }}
      </v-chip>
      <v-chip size="small" variant="outlined">{{ CONFLICT_KIND_LABELS[conflict.kind] }}</v-chip>
      <span class="text-caption text-medium-emphasis">Confidence {{ conflict.confidence.toFixed(2) }}</span>
      <v-menu location="bottom end">
        <template #activator="{ props: menu }">
          <v-btn
            v-bind="menu"
            size="small"
            variant="tonal"
            color="primary"
            prepend-icon="lottie:network"
            append-icon="mdi-menu-down"
            class="show-button"
          >
            Show in graph
          </v-btn>
        </template>
        <v-list density="compact" aria-label="Open a directive in the graph">
          <v-list-item
            v-for="side in sides"
            :key="side.id"
            :title="`${side.document_path}:${side.line_start}`"
            :subtitle="MODALITY_STYLE[side.modality].label"
            @click="emit('open', side)"
          >
            <template #prepend>
              <GraphSymbol :shape="MODALITY_STYLE[side.modality].shape" :color="MODALITY_STYLE[side.modality].color" class="mr-3" />
            </template>
          </v-list-item>
        </v-list>
      </v-menu>
    </div>
    <div class="sides">
      <div v-for="side in sides" :key="side.id" class="side">
        <div class="d-flex align-center ga-2 mb-1">
          <GraphSymbol :shape="MODALITY_STYLE[side.modality].shape" :color="MODALITY_STYLE[side.modality].color" />
          <span class="text-body-2 font-weight-medium">{{ MODALITY_STYLE[side.modality].label }}</span>
          <span class="text-caption text-medium-emphasis location">{{ side.document_path }}:{{ side.line_start }}</span>
        </div>
        <blockquote class="quote">{{ side.quote }}</blockquote>
      </div>
    </div>
    <p v-if="conflict.explanation" class="text-body-2 mt-3">{{ conflict.explanation }}</p>
    <p v-if="conflict.resolution" class="resolution text-body-2 mt-2">
      <span class="font-weight-medium">Resolution:</span> {{ conflict.resolution }}
    </p>
  </article>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import GraphSymbol from '@/components/ui/GraphSymbol.vue'
import { CONFLICT_KIND_LABELS, CONFLICT_VERDICT_STYLE, MODALITY_STYLE } from '@/lib/graphStyle'
import { conflictSides } from '@/utils/conflicts'
import type { Conflict, Directive } from '@/types/api'

const props = defineProps<{ conflict: Conflict }>()
const emit = defineEmits<{ open: [directive: Directive] }>()

const sides = computed(() => conflictSides(props.conflict))
const cardLabel = computed(() => {
  const [a, b] = sides.value
  return `${CONFLICT_VERDICT_STYLE[props.conflict.verdict].label} between ${a.document_path} line ${a.line_start} and ${b.document_path} line ${b.line_start}`
})
</script>

<style scoped>
.card {
  padding: 12px 14px;
  border: 1px solid rgba(255, 255, 255, 0.12);
  border-left: 3px solid rgb(var(--v-theme-error));
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.03);
  container-type: inline-size;
}
.card.possible {
  border-left-color: rgb(var(--v-theme-warning));
}
.card-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
/* Pinned to the card's top-right corner, whatever the header wraps to. */
.show-button {
  margin-inline-start: auto;
}
.sides {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}
/* The card is wide in the conflict list and narrow in the side panel, so it adapts to its own width. */
@container (max-width: 560px) {
  .sides {
    grid-template-columns: 1fr;
  }
}
.side {
  min-width: 0;
}
.location {
  word-break: break-all;
}
.quote {
  border-left: 3px solid rgba(255, 255, 255, 0.3);
  padding-left: 10px;
  font-style: italic;
  word-break: break-word;
}
.resolution {
  opacity: 0.85;
}
</style>
