<template>
  <component :is="tag" class="lottie-icon">
    <span ref="host" class="lottie-host" />
  </component>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import lottie, { type AnimationItem } from 'lottie-web/build/player/lottie_light'
import { hoverSegment, loadIcon, revealSegment, type LottieData, type Segment } from '@/lib/lottieIcons'

// Rendered by Vuetify for every `lottie:<name>` icon value.
const props = defineProps<{ tag: string; icon?: unknown }>()

// Hovering any of these plays the animation, so the whole control reacts, not just the glyph.
// `data-lottie-trigger` marks custom controls that are none of these, such as a bare search field.
const TRIGGER_SELECTOR =
  'button, a, [role="button"], [role="link"], tr, .v-list-item, .v-chip, .v-field, [data-lottie-trigger]'

const host = ref<HTMLSpanElement>()
let animation: AnimationItem | null = null
let rest: Segment | null = null
let hover: Segment | null = null
let trigger: Element | null = null
let disposed = false

const reducedMotion = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches

onMounted(render)
watch(() => props.icon, render)
onBeforeUnmount(() => {
  disposed = true
  teardown()
})

async function render() {
  teardown()
  const element = host.value
  const name = typeof props.icon === 'string' ? props.icon : ''
  if (!element || !name) return
  try {
    const data = await loadIcon(name)
    if (disposed || host.value !== element) return
    hover = hoverSegment(data)
    rest = hover ?? { from: 0, to: 0 }
    animation = lottie.loadAnimation({
      container: element,
      renderer: 'svg',
      loop: false,
      autoplay: false,
      animationData: data,
      rendererSettings: { preserveAspectRatio: 'xMidYMid meet' },
    })
    attach(element, data)
  } catch (error) {
    console.error(`Could not render icon "${name}"`, error)
  }
}

function attach(element: HTMLElement, data: LottieData) {
  if (!animation || !rest) return
  trigger = element.closest(TRIGGER_SELECTOR)
  const reveal = revealSegment(data)
  if (!trigger && reveal && !reducedMotion()) {
    play(reveal)
  } else {
    animation.goToAndStop(rest.from, true)
  }
  const target = trigger ?? element
  target.addEventListener('mouseenter', playHover)
  target.addEventListener('focusin', playHover)
}

function play(segment: Segment) {
  animation?.playSegments([segment.from, segment.to], true)
}

function playHover() {
  if (hover && !reducedMotion()) play(hover)
}

function teardown() {
  const target = trigger ?? host.value
  target?.removeEventListener('mouseenter', playHover)
  target?.removeEventListener('focusin', playHover)
  animation?.destroy()
  animation = null
  trigger = null
}
</script>

<style scoped>
.lottie-icon {
  /* The Lordicon artwork leaves wide margins inside its canvas, so it is drawn larger than the
     Material icons it replaced to look the same size. */
  --v-icon-size-multiplier: 1.2;
  display: inline-flex;
  vertical-align: middle;
  align-items: center;
  justify-content: center;
}
.lottie-host {
  display: block;
  width: 100%;
  height: 100%;
  pointer-events: none;
}
/* lottie inserts an inline SVG; as a block it adds no line spacing below the icon. */
.lottie-host :deep(svg) {
  display: block;
}
</style>
