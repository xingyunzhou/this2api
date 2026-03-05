import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../stores/auth'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'Login',
      component: () => import('../views/Login.vue'),
    },
    {
      path: '/',
      component: () => import('../layouts/AdminLayout.vue'),
      meta: { requiresAuth: true },
      children: [
        { path: '', name: 'Dashboard', component: () => import('../views/Dashboard.vue') },
        { path: 'accounts', name: 'Accounts', component: () => import('../views/Accounts.vue') },
        { path: 'apikeys', name: 'ApiKeys', component: () => import('../views/ApiKeys.vue') },
        { path: 'logs', name: 'Logs', component: () => import('../views/Logs.vue') },
        { path: 'models', name: 'Models', component: () => import('../views/Models.vue') },
        { path: 'settings', name: 'Settings', component: () => import('../views/Settings.vue') },
      ],
    },
  ],
})

router.beforeEach((to, _from, next) => {
  const auth = useAuthStore()
  if (to.meta.requiresAuth && !auth.isAuthenticated) {
    next('/login')
  } else {
    next()
  }
})

export default router
