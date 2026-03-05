import { defineStore } from 'pinia'
import { ref, computed } from 'vue'

export const useAuthStore = defineStore('auth', () => {
  const token = ref(localStorage.getItem('this2api_token') || '')

  const isAuthenticated = computed(() => !!token.value)

  function setToken(t: string) {
    token.value = t
    localStorage.setItem('this2api_token', t)
  }

  function logout() {
    token.value = ''
    localStorage.removeItem('this2api_token')
  }

  return { token, isAuthenticated, setToken, logout }
})
