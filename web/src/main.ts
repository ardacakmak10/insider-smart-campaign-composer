import { createPinia } from 'pinia'
import { createApp } from 'vue'
import App from './App.vue'
import { setUnauthorizedHandler } from './api/client'
import { router } from './router'
import { useAuthStore } from './stores/auth'
import './style.css'

const pinia = createPinia()
const app = createApp(App).use(pinia).use(router)

// Oturum kullanim sirasinda duserse (suresi doldu, baska sekmede cikis) herhangi
// bir 401 kullaniciyi giris ekranina, bulundugu sayfaya donecek sekilde gonderir.
// Ilk acilistaki /api/me 401'ini guard zaten ele alir; user yokken bir sey yapilmaz.
setUnauthorizedHandler(() => {
  const auth = useAuthStore(pinia)
  if (!auth.user) {
    return
  }
  auth.user = null
  const current = router.currentRoute.value
  if (!current.meta.public) {
    void router.push({ path: '/login', query: { redirect: current.fullPath } })
  }
})

app.mount('#app')
