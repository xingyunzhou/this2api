<script setup lang="ts">
import { ref, onMounted, h } from 'vue'
import {
  NCard, NButton, NSpace, NDataTable, NTag, NProgress, NModal,
  NInput, NUpload, useMessage, NPopconfirm, NText, NIcon
} from 'naive-ui'
import { CloudUploadOutline, CloudDownloadOutline, RefreshOutline } from '@vicons/ionicons5'
import {
  getAccounts, deleteAccount, enableAccount, disableAccount,
  refreshAccountQuota, refreshAllQuotas, importAccounts, exportAccounts,
  batchAction, type Account, type AccountImportItem
} from '../api/accounts'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const message = useMessage()
const accounts = ref<Account[]>([])
const loading = ref(false)
const selectedKeys = ref<number[]>([])
const showImport = ref(false)
const importText = ref('')
const importLoading = ref(false)

async function loadAccounts() {
  loading.value = true
  try {
    const { data } = await getAccounts()
    accounts.value = data
  } catch {
    message.error(t('common.error'))
  } finally {
    loading.value = false
  }
}

function statusType(status: string): 'success' | 'warning' | 'error' | 'default' {
  if (status === 'active') return 'success'
  if (status === 'disabled') return 'warning'
  if (status === 'error') return 'error'
  return 'default'
}

function statusLabel(status: string): string {
  if (status === 'active') return t('accounts.active')
  if (status === 'disabled') return t('accounts.disabled')
  if (status === 'error') return t('accounts.errorStatus')
  return status
}

const columns = [
  { type: 'selection' as const },
  { title: () => t('accounts.email'), key: 'email', ellipsis: { tooltip: true }, width: 220 },
  {
    title: () => t('common.status'), key: 'status', width: 100,
    render: (row: Account) => {
      return h(NTag, { type: statusType(row.status), size: 'small', round: true }, { default: () => statusLabel(row.status) })
    }
  },
  {
    title: () => t('accounts.plan'), key: 'plan', width: 80,
    render: (row: Account) => h(NTag, { size: 'small', bordered: false }, { default: () => row.plan || 'free' })
  },
  {
    title: () => t('accounts.quotaRemaining'), key: 'quota_remaining', width: 160,
    render: (row: Account) => {
      const pct = Math.max(0, Math.min(100, Math.round(row.quota_remaining)))
      const color = pct > 60 ? '#18a058' : pct > 30 ? '#f0a020' : '#d03050'
      return h(NProgress, { type: 'line', percentage: pct, color, height: 16, showIndicator: true, indicatorPlacement: 'inside' })
    }
  },
  { title: () => t('accounts.totalRequests'), key: 'total_requests', width: 90 },
  {
    title: () => t('common.actions'), key: 'actions', width: 260,
    render: (row: Account) => {
      return h(NSpace, { size: 4 }, {
        default: () => [
          row.status !== 'active'
            ? h(NButton, { size: 'tiny', type: 'success', quaternary: true, onClick: () => handleEnable(row.id) }, { default: () => t('accounts.enable') })
            : h(NButton, { size: 'tiny', type: 'warning', quaternary: true, onClick: () => handleDisable(row.id) }, { default: () => t('accounts.disable') }),
          h(NButton, { size: 'tiny', quaternary: true, onClick: () => handleRefresh(row.id) }, { default: () => t('accounts.refresh') }),
          h(NPopconfirm, { onPositiveClick: () => handleDelete(row.id) }, {
            trigger: () => h(NButton, { size: 'tiny', type: 'error', quaternary: true }, { default: () => t('common.delete') }),
            default: () => t('accounts.confirmDelete')
          })
        ]
      })
    }
  }
]

async function handleEnable(id: number) {
  try {
    await enableAccount(id)
    loadAccounts()
  } catch {
    message.error(t('common.error'))
  }
}

async function handleDisable(id: number) {
  try {
    await disableAccount(id)
    loadAccounts()
  } catch {
    message.error(t('common.error'))
  }
}

async function handleRefresh(id: number) {
  try {
    await refreshAccountQuota(id)
    loadAccounts()
  } catch {
    message.error(t('common.error'))
  }
}

async function handleDelete(id: number) {
  try {
    await deleteAccount(id)
    loadAccounts()
  } catch {
    message.error(t('common.error'))
  }
}

async function handleRefreshAll() {
  try {
    await refreshAllQuotas()
    message.info(t('accounts.refreshAllStarted'))
  } catch {
    message.error(t('common.error'))
  }
}

async function handleImport() {
  if (!importText.value.trim()) {
    message.warning(t('accounts.importHint'))
    return
  }
  importLoading.value = true
  try {
    const items: AccountImportItem[] = JSON.parse(importText.value)
    const { data } = await importAccounts(items)
    message.success(t('accounts.importSuccess', { count: data.created }))
    showImport.value = false
    importText.value = ''
    loadAccounts()
  } catch (e: any) {
    message.error(t('common.error'))
  } finally {
    importLoading.value = false
  }
}

async function handleExport() {
  try {
    const { data } = await exportAccounts()
    const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = 'accounts.json'
    a.click()
    URL.revokeObjectURL(url)
    message.success(t('accounts.exportSuccess'))
  } catch {
    message.error(t('common.error'))
  }
}

async function handleBatchAction(action: string) {
  if (selectedKeys.value.length === 0) return
  try {
    await batchAction(selectedKeys.value, action)
    selectedKeys.value = []
    loadAccounts()
  } catch {
    message.error(t('common.error'))
  }
}

function handleFileUpload({ file }: { file: { file: File } }) {
  const reader = new FileReader()
  reader.onload = (e) => {
    importText.value = e.target?.result as string
  }
  reader.readAsText(file.file)
  return false
}

onMounted(loadAccounts)
</script>

<template>
  <n-space vertical :size="16">
    <!-- Toolbar -->
    <n-card size="small" class="page-card">
      <n-space justify="space-between" align="center">
        <n-space>
          <n-button type="primary" @click="showImport = true">
            <template #icon><n-icon :component="CloudUploadOutline" /></template>
            {{ t('accounts.import') }}
          </n-button>
          <n-button @click="handleExport">
            <template #icon><n-icon :component="CloudDownloadOutline" /></template>
            {{ t('accounts.export') }}
          </n-button>
          <n-button @click="handleRefreshAll">
            <template #icon><n-icon :component="RefreshOutline" /></template>
            {{ t('accounts.refreshAll') }}
          </n-button>
        </n-space>
        <n-space v-if="selectedKeys.length > 0">
          <n-text depth="3">{{ t('accounts.selected', { count: selectedKeys.length }) }}</n-text>
          <n-button size="small" type="success" quaternary @click="handleBatchAction('enable')">{{ t('accounts.batchEnable') }}</n-button>
          <n-button size="small" type="warning" quaternary @click="handleBatchAction('disable')">{{ t('accounts.batchDisable') }}</n-button>
          <n-popconfirm @positive-click="handleBatchAction('delete')">
            <template #trigger>
              <n-button size="small" type="error" quaternary>{{ t('accounts.batchDelete') }}</n-button>
            </template>
            {{ t('accounts.confirmBatchDelete', { count: selectedKeys.length }) }}
          </n-popconfirm>
        </n-space>
      </n-space>
    </n-card>

    <!-- Accounts Table -->
    <n-card size="small" class="page-card">
      <n-data-table
        :columns="columns"
        :data="accounts"
        :loading="loading"
        :row-key="(row: Account) => row.id"
        v-model:checked-row-keys="selectedKeys"
        :pagination="{ pageSize: 20 }"
        :bordered="false"
        size="small"
        striped
      />
    </n-card>

    <!-- Import Modal -->
    <n-modal v-model:show="showImport" :title="t('accounts.importTitle')" preset="card" style="width: 600px; border-radius: 12px">
      <n-space vertical :size="12">
        <n-text depth="3">{{ t('accounts.importHint') }}</n-text>
        <n-upload :show-file-list="false" accept=".json" :custom-request="handleFileUpload as any">
          <n-button>{{ t('accounts.uploadFile') }}</n-button>
        </n-upload>
        <n-input
          v-model:value="importText"
          type="textarea"
          placeholder='[{"email":"...","password":"..."}]'
          :rows="10"
          style="font-family: monospace; font-size: 12px"
        />
        <n-button type="primary" block :loading="importLoading" @click="handleImport">
          {{ t('accounts.importButton') }}
        </n-button>
      </n-space>
    </n-modal>
  </n-space>
</template>

<style scoped>
.page-card {
  border-radius: 8px;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08);
}
</style>
