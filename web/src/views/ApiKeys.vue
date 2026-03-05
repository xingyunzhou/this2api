<script setup lang="ts">
import { ref, onMounted, h } from 'vue'
import { NCard, NButton, NSpace, NDataTable, NInput, NModal, NPopconfirm, NAlert, useMessage } from 'naive-ui'
import { getAPIKeys, createAPIKey, deleteAPIKey, type APIKey } from '../api/apikeys'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const message = useMessage()
const keys = ref<APIKey[]>([])
const loading = ref(false)
const showCreate = ref(false)
const showCreatedKey = ref(false)
const createdKey = ref('')
const newKeyName = ref('')

async function loadKeys() {
  loading.value = true
  try {
    const { data } = await getAPIKeys()
    keys.value = data
  } catch {
    message.error(t('common.error'))
  } finally {
    loading.value = false
  }
}

function copyToClipboard(text: string) {
  if (navigator.clipboard && window.isSecureContext) {
    navigator.clipboard.writeText(text).then(() => {
      message.success(t('common.copied'))
    }).catch(() => {
      fallbackCopy(text)
    })
  } else {
    fallbackCopy(text)
  }
}

function fallbackCopy(text: string) {
  const textarea = document.createElement('textarea')
  textarea.value = text
  // Must be visible and focusable for execCommand to work inside modals
  textarea.setAttribute('readonly', '')
  textarea.style.position = 'fixed'
  textarea.style.left = '0'
  textarea.style.top = '0'
  textarea.style.opacity = '0'
  document.body.appendChild(textarea)
  textarea.focus()
  textarea.setSelectionRange(0, text.length)
  try {
    const success = document.execCommand('copy')
    if (success) {
      message.success(t('common.copied'))
    } else {
      message.error(t('common.copyFailed'))
    }
  } catch {
    message.error(t('common.copyFailed'))
  }
  document.body.removeChild(textarea)
}

const columns = [
  { title: () => t('common.name'), key: 'name', width: 160 },
  {
    title: () => t('apiKeys.key'), key: 'key', minWidth: 280,
    render: (row: APIKey) => {
      const keyText = row.key || row.key_prefix
      return h('div', { style: 'display: flex; align-items: center; gap: 8px' }, [
        h('code', { style: 'font-size: 12px; color: #555; word-break: break-all; flex: 1' }, keyText),
        h(NButton, {
          size: 'tiny',
          quaternary: true,
          onClick: () => copyToClipboard(keyText),
        }, { default: () => t('common.copy') }),
      ])
    }
  },
  { title: () => t('apiKeys.requests'), key: 'total_requests', width: 100 },
  {
    title: () => t('apiKeys.lastUsed'), key: 'last_used_at', width: 170,
    render: (row: APIKey) => row.last_used_at ? new Date(row.last_used_at).toLocaleString() : '-'
  },
  {
    title: () => t('common.created'), key: 'created_at', width: 170,
    render: (row: APIKey) => new Date(row.created_at).toLocaleString()
  },
  {
    title: () => t('common.actions'), key: 'actions', width: 100,
    render: (row: APIKey) => {
      return h(NPopconfirm, { onPositiveClick: () => handleDelete(row.id) }, {
        trigger: () => h(NButton, { size: 'tiny', type: 'error', quaternary: true }, { default: () => t('common.delete') }),
        default: () => t('apiKeys.confirmDelete')
      })
    }
  }
]

async function handleCreate() {
  if (!newKeyName.value.trim()) {
    message.warning(t('apiKeys.nameRequired'))
    return
  }
  try {
    const { data } = await createAPIKey(newKeyName.value)
    newKeyName.value = ''
    showCreate.value = false
    createdKey.value = data.key
    showCreatedKey.value = true
    loadKeys()
  } catch {
    message.error(t('common.error'))
  }
}

async function handleDelete(id: number) {
  try {
    await deleteAPIKey(id)
    message.success(t('common.success'))
    loadKeys()
  } catch {
    message.error(t('common.error'))
  }
}

onMounted(loadKeys)
</script>

<template>
  <n-space vertical :size="16">
    <n-card size="small" class="page-card">
      <n-space>
        <n-button type="primary" @click="showCreate = true">{{ t('apiKeys.create') }}</n-button>
      </n-space>
    </n-card>

    <n-card size="small" class="page-card">
      <n-data-table
        :columns="columns"
        :data="keys"
        :loading="loading"
        :bordered="false"
        size="small"
        striped
      />
    </n-card>

    <!-- Create Modal -->
    <n-modal v-model:show="showCreate" :title="t('apiKeys.createTitle')" preset="card" style="width: 450px; border-radius: 12px">
      <n-space vertical :size="12">
        <n-input v-model:value="newKeyName" :placeholder="t('apiKeys.namePlaceholder')" @keyup.enter="handleCreate" />
        <n-button type="primary" block @click="handleCreate">{{ t('apiKeys.createButton') }}</n-button>
      </n-space>
    </n-modal>

    <!-- Created Key Modal -->
    <n-modal v-model:show="showCreatedKey" :title="t('apiKeys.createSuccess')" preset="card" style="width: 550px; border-radius: 12px">
      <n-space vertical :size="12">
        <n-alert type="warning" :show-icon="true">
          {{ t('apiKeys.copyWarning') }}
        </n-alert>
        <div class="created-key-box">
          <code class="created-key-text">{{ createdKey }}</code>
        </div>
        <n-button type="primary" block @click="copyToClipboard(createdKey)">{{ t('common.copy') }}</n-button>
      </n-space>
    </n-modal>
  </n-space>
</template>

<style scoped>
.page-card {
  border-radius: 8px;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08);
}
.created-key-box {
  background: #f5f5f5;
  border: 1px solid #e0e0e0;
  border-radius: 6px;
  padding: 12px;
  word-break: break-all;
  user-select: all;
}
.created-key-text {
  font-size: 13px;
  color: #333;
  line-height: 1.6;
}
</style>
