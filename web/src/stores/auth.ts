import { defineStore } from 'pinia'
import { ref } from 'vue'
import { ApiError, apiFetch } from '../api/client'

export type Role = 'editor' | 'approver'

export interface User {
  id: number
  email: string
  name: string
  roles: Role[]
}

// useAuthStore, oturumdaki kullaniciyi tutar. Oturum token'i HttpOnly cookie'dedir;
// JavaScript onu goremez, yalnizca /api/me'nin cevabini bilir.
export const useAuthStore = defineStore('auth', () => {
  const user = ref<User | null>(null)
  // loaded: /api/me en az bir kez soruldu mu (guard her navigasyonda sormasin).
  const loaded = ref(false)

  async function fetchMe(): Promise<void> {
    try {
      const res = await apiFetch<{ user: User }>('/me')
      user.value = res.user
    } catch (e) {
      user.value = null
      if (!(e instanceof ApiError && e.status === 401)) {
        throw e
      }
    } finally {
      loaded.value = true
    }
  }

  async function login(email: string, password: string): Promise<void> {
    const res = await apiFetch<{ user: User }>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    })
    user.value = res.user
    loaded.value = true
  }

  async function logout(): Promise<void> {
    try {
      await apiFetch<void>('/auth/logout', { method: 'POST' })
    } finally {
      user.value = null
    }
  }

  return { user, loaded, fetchMe, login, logout }
})
