<script setup lang="ts">
import { ref, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { NCard, NForm, NFormItem, NInput, NButton, NText, NCheckbox, NSpace, useMessage } from 'naive-ui'
import { useAuthStore } from '../stores/auth'
import { useI18n } from 'vue-i18n'
import client from '../api/client'

const { t } = useI18n()
const router = useRouter()
const auth = useAuthStore()
const message = useMessage()

const form = ref({ username: '', password: '' })
const rememberMe = ref(false)
const loading = ref(false)
const lockoutSeconds = ref(0)
let lockoutTimer: ReturnType<typeof setInterval> | null = null

function startLockoutCountdown(seconds: number) {
  lockoutSeconds.value = seconds
  if (lockoutTimer) clearInterval(lockoutTimer)
  lockoutTimer = setInterval(() => {
    lockoutSeconds.value--
    if (lockoutSeconds.value <= 0) {
      if (lockoutTimer) clearInterval(lockoutTimer)
      lockoutTimer = null
    }
  }, 1000)
}

onUnmounted(() => {
  if (lockoutTimer) {
    clearInterval(lockoutTimer)
    lockoutTimer = null
  }
})

async function handleLogin() {
  if (lockoutSeconds.value > 0) {
    message.warning(t('login.tooManyAttempts', { seconds: lockoutSeconds.value }))
    return
  }
  if (!form.value.username || !form.value.password) {
    message.warning(t('login.fillRequired'))
    return
  }
  loading.value = true
  try {
    const { data } = await client.post('/login', {
      ...form.value,
      remember_me: rememberMe.value,
    })
    auth.setToken(data.token)
    message.success(t('login.loginSuccess'))
    router.push('/')
  } catch (e: any) {
    if (e.response?.status === 429) {
      const retryAfter = e.response.data?.retry_after || 300
      startLockoutCountdown(retryAfter)
      message.error(t('login.tooManyAttempts', { seconds: retryAfter }))
    } else {
      message.error(t('login.invalidCredentials'))
    }
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <n-card class="login-card" :bordered="false">
      <template #header>
        <div style="text-align: center; padding-top: 8px">
          <n-text style="font-size: 28px; font-weight: 700; color: #2080f0">{{ t('login.title') }}</n-text>
          <br />
          <n-text depth="3" style="font-size: 14px">{{ t('login.subtitle') }}</n-text>
        </div>
      </template>
      <n-form @submit.prevent="handleLogin">
        <n-form-item :label="t('login.username')">
          <n-input v-model:value="form.username" placeholder="admin" :disabled="lockoutSeconds > 0" />
        </n-form-item>
        <n-form-item :label="t('login.password')">
          <n-input
            v-model:value="form.password"
            type="password"
            show-password-on="click"
            :placeholder="t('login.password')"
            :disabled="lockoutSeconds > 0"
            @keyup.enter="handleLogin"
          />
        </n-form-item>
        <n-space justify="space-between" align="center" style="margin-bottom: 16px">
          <n-checkbox v-model:checked="rememberMe">{{ t('login.rememberMe') }}</n-checkbox>
        </n-space>
        <n-button
          type="primary"
          block
          :loading="loading"
          :disabled="lockoutSeconds > 0"
          @click="handleLogin"
        >
          {{ lockoutSeconds > 0 ? t('login.tooManyAttempts', { seconds: lockoutSeconds }) : t('login.loginButton') }}
        </n-button>
      </n-form>
    </n-card>
  </div>
</template>

<style scoped>
.login-page {
  display: flex;
  justify-content: center;
  align-items: center;
  height: 100vh;
  background: #f5f7fa;
}

.login-card {
  width: 400px;
  border-radius: 12px;
  box-shadow: 0 2px 12px rgba(0, 0, 0, 0.08);
}
</style>
