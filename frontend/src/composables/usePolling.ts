import { onBeforeUnmount, ref } from 'vue'

const DEFAULT_INTERVAL_MS = 1500

/** Runs task repeatedly until stop() is called or the component unmounts. */
export function usePolling(task: () => Promise<void>, intervalMs = DEFAULT_INTERVAL_MS) {
  const active = ref(false)
  let timer: ReturnType<typeof setTimeout> | undefined

  const tick = async () => {
    try {
      await task()
    } catch (error) {
      console.error('Polling task failed', error)
    } finally {
      if (active.value) timer = setTimeout(tick, intervalMs)
    }
  }

  const start = () => {
    if (active.value) return
    active.value = true
    timer = setTimeout(tick, intervalMs)
  }

  const stop = () => {
    active.value = false
    clearTimeout(timer)
  }

  onBeforeUnmount(stop)
  return { active, start, stop }
}
