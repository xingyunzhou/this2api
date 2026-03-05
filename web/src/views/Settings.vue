<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { NCard, NForm, NFormItem, NInput, NButton, NSpace, NText, NInputNumber, NDivider, NRadioGroup, NRadioButton, NSwitch, NPopconfirm, useMessage } from 'naive-ui'
import { useI18n } from 'vue-i18n'
import client from '../api/client'
import { getSettings, updateLogRetention, cleanupLogs, updateSchedulingMode, updateAntiTruncation } from '../api/settings'
import { getModelAliases, createModelAlias, deleteModelAlias, type ModelAlias } from '../api/model_aliases'

const { t } = useI18n()
const message = useMessage()

// Password form
const form = ref({ old_password: '', new_password: '', confirm_password: '' })
const loading = ref(false)

// Log management
const retentionDays = ref(30)
const logRetentionLoading = ref(false)
const cleanupLoading = ref(false)

// Anti-truncation mode
const antiTruncation = ref<boolean | null>(null) // null = loading, avoid initial animation
const antiTruncationLoading = ref(false)

// Scheduling mode
const schedulingMode = ref('deplete_first')
const schedulingModeLoading = ref(false)

// Model aliases
const aliases = ref<ModelAlias[]>([])
const aliasLoading = ref(false)
const newAliasFrom = ref('')
const newAliasTo = ref('')

async function loadSettings() {
  try {
    const { data } = await getSettings()
    retentionDays.value = data.log_retention_days || 30
    schedulingMode.value = data.scheduling_mode || 'deplete_first'
    antiTruncation.value = data.anti_truncation ?? true
  } catch {
    // ignore
  }
}

async function handleChangePassword() {
  if (!form.value.old_password || !form.value.new_password) {
    message.warning(t('settings.fillAllFields'))
    return
  }
  if (form.value.new_password !== form.value.confirm_password) {
    message.error(t('settings.passwordMismatch'))
    return
  }
  loading.value = true
  try {
    await client.post('/settings/password', {
      old_password: form.value.old_password,
      new_password: form.value.new_password,
    })
    message.success(t('settings.passwordUpdated'))
    form.value = { old_password: '', new_password: '', confirm_password: '' }
  } catch (e: any) {
    message.error(e.response?.data?.error || t('common.error'))
  } finally {
    loading.value = false
  }
}

async function handleSaveRetention() {
  logRetentionLoading.value = true
  try {
    await updateLogRetention(retentionDays.value)
    message.success(t('settings.retentionUpdated'))
  } catch {
    message.error(t('common.error'))
  } finally {
    logRetentionLoading.value = false
  }
}

async function handleCleanup() {
  cleanupLoading.value = true
  try {
    const { data } = await cleanupLogs()
    message.success(t('settings.cleanupSuccess', { count: data.deleted }))
  } catch {
    message.error(t('common.error'))
  } finally {
    cleanupLoading.value = false
  }
}

async function handleToggleAntiTruncation(value: boolean) {
  antiTruncationLoading.value = true
  try {
    await updateAntiTruncation(value)
    antiTruncation.value = value
    message.success(t('settings.antiTruncationUpdated'))
  } catch {
    // Revert on failure
    antiTruncation.value = !value
    message.error(t('common.error'))
  } finally {
    antiTruncationLoading.value = false
  }
}

async function handleSaveSchedulingMode() {
  schedulingModeLoading.value = true
  try {
    await updateSchedulingMode(schedulingMode.value)
    message.success(t('settings.schedulingModeUpdated'))
  } catch {
    message.error(t('common.error'))
  } finally {
    schedulingModeLoading.value = false
  }
}

onMounted(loadSettings)
onMounted(loadAliases)

async function loadAliases() {
  aliasLoading.value = true
  try {
    const { data } = await getModelAliases()
    aliases.value = data
  } catch {
    // ignore
  } finally {
    aliasLoading.value = false
  }
}

async function handleAddAlias() {
  const from = newAliasFrom.value.trim()
  const to = newAliasTo.value.trim()
  if (!from || !to) return
  try {
    await createModelAlias(from, to)
    message.success(t('settings.aliasAdded'))
    newAliasFrom.value = ''
    newAliasTo.value = ''
    loadAliases()
  } catch (e: any) {
    if (e.response?.status === 409) {
      message.error(t('settings.aliasExists'))
    } else {
      message.error(t('common.error'))
    }
  }
}

async function handleDeleteAlias(id: number) {
  try {
    await deleteModelAlias(id)
    message.success(t('settings.aliasDeleted'))
    loadAliases()
  } catch {
    message.error(t('common.error'))
  }
}
</script>

<template>
  <div style="max-width: 600px; margin: 0 auto">
    <n-space vertical :size="16">
      <!-- Anti-Truncation Mode -->
      <n-card :title="t('settings.antiTruncation')" size="small" class="page-card">
        <n-space vertical :size="12">
          <n-text depth="3" style="font-size: 13px">{{ t('settings.antiTruncationHint') }}</n-text>
          <n-space align="center" :size="12">
            <n-switch
              v-if="antiTruncation !== null"
              :value="antiTruncation"
              :loading="antiTruncationLoading"
              @update:value="handleToggleAntiTruncation"
            />
            <n-text>{{ antiTruncation ? t('settings.antiTruncationOn') : t('settings.antiTruncationOff') }}</n-text>
          </n-space>
        </n-space>
      </n-card>

      <!-- Scheduling Mode -->
      <n-card :title="t('settings.schedulingMode')" size="small" class="page-card">
        <n-space vertical :size="12">
          <n-text depth="3" style="font-size: 13px">{{ t('settings.schedulingModeHint') }}</n-text>
          <n-radio-group v-model:value="schedulingMode">
            <n-space vertical :size="8">
              <n-radio-button value="round_robin">
                {{ t('settings.roundRobin') }}
              </n-radio-button>
              <n-radio-button value="deplete_first">
                {{ t('settings.depleteFirst') }}
              </n-radio-button>
            </n-space>
          </n-radio-group>
          <n-text depth="3" style="font-size: 12px">
            {{ schedulingMode === 'round_robin' ? t('settings.roundRobinDesc') : t('settings.depleteFirstDesc') }}
          </n-text>
          <n-button type="primary" :loading="schedulingModeLoading" @click="handleSaveSchedulingMode">
            {{ t('common.save') }}
          </n-button>
        </n-space>
      </n-card>

      <!-- Model Name Mapping -->
      <n-card :title="t('settings.modelAliases')" size="small" class="page-card">
        <n-space vertical :size="12">
          <n-text depth="3" style="font-size: 13px">{{ t('settings.modelAliasesHint') }}</n-text>
          <!-- Add new alias -->
          <n-space :size="8" align="center">
            <n-input v-model:value="newAliasFrom" :placeholder="t('settings.aliasFromPlaceholder')" style="width: 200px" size="small" />
            <n-text depth="3">→</n-text>
            <n-input v-model:value="newAliasTo" :placeholder="t('settings.aliasToPlaceholder')" style="width: 200px" size="small" @keyup.enter="handleAddAlias" />
            <n-button type="primary" size="small" @click="handleAddAlias" :disabled="!newAliasFrom.trim() || !newAliasTo.trim()">
              {{ t('settings.addAlias') }}
            </n-button>
          </n-space>
          <!-- Existing aliases -->
          <div v-if="aliases.length > 0" class="alias-list">
            <div v-for="alias in aliases" :key="alias.id" class="alias-item">
              <code class="alias-model">{{ alias.from_model }}</code>
              <n-text depth="3" style="margin: 0 8px">→</n-text>
              <code class="alias-model">{{ alias.to_model }}</code>
              <n-popconfirm @positive-click="handleDeleteAlias(alias.id)">
                <template #trigger>
                  <n-button size="tiny" type="error" quaternary style="margin-left: auto">{{ t('common.delete') }}</n-button>
                </template>
                {{ t('settings.confirmDeleteAlias') }}
              </n-popconfirm>
            </div>
          </div>
          <n-text v-else-if="!aliasLoading" depth="3" style="font-size: 13px">{{ t('common.noData') }}</n-text>
        </n-space>
      </n-card>

      <!-- Change Password -->
      <n-card :title="t('settings.changePassword')" size="small" class="page-card">
        <n-form @submit.prevent="handleChangePassword">
          <n-form-item :label="t('settings.currentPassword')">
            <n-input v-model:value="form.old_password" type="password" show-password-on="click" />
          </n-form-item>
          <n-form-item :label="t('settings.newPassword')">
            <n-input v-model:value="form.new_password" type="password" show-password-on="click" />
          </n-form-item>
          <n-form-item :label="t('settings.confirmPassword')">
            <n-input v-model:value="form.confirm_password" type="password" show-password-on="click" @keyup.enter="handleChangePassword" />
          </n-form-item>
          <n-button type="primary" :loading="loading" @click="handleChangePassword">
            {{ t('settings.updatePassword') }}
          </n-button>
        </n-form>
      </n-card>

      <!-- Log Management -->
      <n-card :title="t('settings.logManagement')" size="small" class="page-card">
        <n-space vertical :size="16">
          <n-form-item :label="t('settings.retentionDays')">
            <n-space>
              <n-input-number v-model:value="retentionDays" :min="1" :max="365" style="width: 120px" />
              <n-button type="primary" :loading="logRetentionLoading" @click="handleSaveRetention">
                {{ t('settings.saveRetention') }}
              </n-button>
            </n-space>
          </n-form-item>
          <n-text depth="3" style="font-size: 13px">{{ t('settings.retentionHint') }}</n-text>
          <n-divider style="margin: 8px 0" />
          <n-button :loading="cleanupLoading" @click="handleCleanup">
            {{ t('settings.cleanupNow') }}
          </n-button>
        </n-space>
      </n-card>

      <!-- About -->
      <n-card :title="t('settings.about')" size="small" class="page-card">
        <n-space vertical>
          <n-text>this2api — {{ t('settings.aboutDesc') }}</n-text>
          <n-text depth="3">{{ t('settings.version') }}: 1.0.0</n-text>
        </n-space>
      </n-card>
    </n-space>
  </div>
</template>

<style scoped>
.page-card {
  border-radius: 8px;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08);
}
.alias-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.alias-item {
  display: flex;
  align-items: center;
  padding: 6px 10px;
  background: #f9f9fb;
  border-radius: 6px;
  border: 1px solid #eee;
}
.alias-model {
  font-size: 13px;
  color: #333;
  background: #e8edf3;
  padding: 2px 8px;
  border-radius: 4px;
}
</style>
