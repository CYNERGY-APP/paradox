import { createRouter, createWebHistory } from 'vue-router'
import ProjectsView from '@/views/ProjectsView.vue'

// Set while reloading so a page whose code really is broken cannot reload forever.
const RELOAD_FLAG = 'paradox:stale-chunk-reload'
const STALE_CHUNK_ERROR = /Failed to fetch dynamically imported module|Importing a module script failed|error loading dynamically imported module/i

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'projects', component: ProjectsView },
    {
      path: '/analyses/:id',
      name: 'analysis',
      component: () => import('@/views/AnalysisView.vue'),
      props: (route) => ({ id: Number(route.params.id) }),
    },
  ],
})

// A tab opened before new code was built or new dependencies were bundled asks for module
// URLs that no longer exist. Reloading the target page fetches the current ones.
router.onError((error: Error, to) => {
  const alreadyRetried = sessionStorage.getItem(RELOAD_FLAG) === to.fullPath
  if (!STALE_CHUNK_ERROR.test(error.message) || alreadyRetried) {
    console.error('Navigation failed', error)
    return
  }
  sessionStorage.setItem(RELOAD_FLAG, to.fullPath)
  window.location.assign(to.fullPath)
})

router.afterEach(() => sessionStorage.removeItem(RELOAD_FLAG))

export default router
