<script setup lang="ts">
import { ref, onMounted, h } from 'vue'
import { NCard, NDataTable, NTag, NSelect, NSpace, NText, useMessage } from 'naive-ui'
import { getLogs, type RequestLog } from '../api/logs'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const logs = ref<RequestLog[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(50)
const loading = ref(false)
const filterStatus = ref('')

const message = useMessage()

const statusOptions = [
  { label: () => t('logs.all'), value: '' },
  { label: () => t('common.success'), value: 'success' },
  { label: () => t('common.error'), value: 'error' },
]

async function loadLogs() {
  loading.value = true
  try {
    const { data } = await getLogs(page.value, pageSize.value, '', filterStatus.value)
    logs.value = data.data
    total.value = data.total
  } catch {
    message.error(t('common.error'))
  } finally {
    loading.value = false
  }
}

const columns = [
  {
    title: () => t('logs.time'), key: 'created_at', width: 170,
    render: (row: RequestLog) => new Date(row.created_at).toLocaleString()
  },
  {
    title: () => t('logs.model'), key: 'model', width: 200,
    render: (row: RequestLog) => {
      if (row.resolved_model && row.resolved_model !== row.model) {
        return h('span', {}, [
          h('span', {}, row.model),
          h('span', { style: 'margin: 0 4px; opacity: 0.5' }, ' → '),
          h(NTag, { size: 'tiny', type: 'info', round: true }, { default: () => row.resolved_model }),
        ])
      }
      return row.model
    }
  },
  { title: () => t('logs.format'), key: 'api_format', width: 90 },
  { title: () => t('logs.account'), key: 'account_email', width: 180, ellipsis: { tooltip: true } },
  {
    title: () => t('common.status'), key: 'status', width: 90,
    render: (row: RequestLog) => h(NTag, {
      type: row.status === 'success' ? 'success' : 'error',
      size: 'small', round: true
    }, { default: () => row.status === 'success' ? t('common.success') : t('common.error') })
  },
  { title: () => t('logs.inputTokens'), key: 'prompt_tokens', width: 110 },
  { title: () => t('logs.outputTokens'), key: 'completion_tokens', width: 110 },
  {
    title: () => t('logs.latency'), key: 'latency_ms', width: 90,
    render: (row: RequestLog) => row.latency_ms ? `${row.latency_ms}ms` : '-'
  },
  {
    title: () => t('logs.errorMessage'), key: 'error_message', width: 200,
    ellipsis: { tooltip: true },
    render: (row: RequestLog) => row.error_message || '-'
  },
]

function handlePageChange(p: number) {
  page.value = p
  loadLogs()
}

onMounted(loadLogs)
</script>

<template>
  <n-space vertical :size="16">
    <n-card size="small" class="page-card">
      <n-space>
        <n-select
          v-model:value="filterStatus"
          :options="statusOptions"
          :placeholder="t('logs.filterStatus')"
          style="width: 140px"
          @update:value="loadLogs"
        />
        <n-text depth="3" style="line-height: 34px">{{ t('common.total') }}: {{ total }}</n-text>
      </n-space>
    </n-card>

    <n-card size="small" class="page-card">
      <n-data-table
        :columns="columns"
        :data="logs"
        :loading="loading"
        :bordered="false"
        :pagination="{
          page: page,
          pageSize: pageSize,
          itemCount: total,
          onUpdatePage: handlePageChange,
          showSizePicker: false,
        }"
        size="small"
        striped
        remote
      />
    </n-card>
  </n-space>
</template>

<style scoped>
.page-card {
  border-radius: 8px;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08);
}
</style>
