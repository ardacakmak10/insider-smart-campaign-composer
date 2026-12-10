import { createRouter, createWebHistory, type RouterHistory } from 'vue-router'
import { resolveConfirm } from './composables/useConfirm'
import { useAuthStore } from './stores/auth'
import CampaignListView from './views/CampaignListView.vue'
import CampaignView from './views/CampaignView.vue'
import LoginView from './views/LoginView.vue'

declare module 'vue-router' {
  interface RouteMeta {
    // public: giris yapmadan acilabilir.
    public?: boolean
  }
}

// safeRedirect, giristen sonra gidilecek adresi dogrular. Yalnizca bu sitedeki
// bir yol kabul edilir; "//evil.example" ya da "/\evil.example" tarayicida baska
// siteye gider (acik yonlendirme), bunlar ve gecersiz degerler "/" olur.
export function safeRedirect(target: unknown): string {
  if (typeof target !== 'string' || !target.startsWith('/') || target.startsWith('//') || target.startsWith('/\\')) {
    return '/'
  }
  return target
}

export function createAppRouter(history: RouterHistory) {
  const router = createRouter({
    history,
    routes: [
      { path: '/', component: CampaignListView },
      { path: '/campaigns/:id(\\d+)', component: CampaignView },
      { path: '/login', component: LoginView, meta: { public: true } },
      // Bilinmeyen adresler ana sayfaya doner (nginx her yolu index.html'e verir).
      { path: '/:pathMatch(.*)*', redirect: '/' },
    ],
  })

  // Sayfa degisince acik onay penceresi vazgecilmis sayilir: bir kampanyanin
  // penceresi baska bir kampanyaya uygulanamaz (D73; final review, Important 3).
  router.afterEach(() => resolveConfirm(false))

  router.beforeEach(async (to) => {
    const auth = useAuthStore()
    if (!auth.loaded) {
      // Sunucuya ulasilamazsa girissiz sayilir; giris ekrani hatayi gosterir.
      await auth.fetchMe().catch(() => {})
    }
    if (to.meta.public) {
      if (to.path === '/login' && auth.user) {
        return safeRedirect(to.query.redirect)
      }
      return true
    }
    if (!auth.user) {
      return { path: '/login', query: { redirect: to.fullPath } }
    }
    return true
  })

  return router
}

export const router = createAppRouter(createWebHistory())
