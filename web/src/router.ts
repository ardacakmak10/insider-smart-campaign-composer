import { createRouter, createWebHistory } from 'vue-router'
import HomeView from './views/HomeView.vue'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: HomeView },
    // Bilinmeyen adresler ana sayfaya doner (nginx her yolu index.html'e verir).
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})
