<script setup lang="ts">
import { ref, onMounted, computed, h } from 'vue'
import {
  NGrid, NGridItem, NCard, NText, NSpace, NSpin, NProgress,
  NDataTable, NTag, useMessage
} from 'naive-ui'
import { getDashboard, type Dashboard, type RecentAccount } from '../api/dashboard'
import { useI18n } from 'vue-i18n'
import VChart from 'vue-echarts'
import { use } from 'echarts/core'
import { PieChart } from 'echarts/charts'
import { TitleComponent, TooltipComponent, LegendComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'

use([PieChart, TitleComponent, TooltipComponent, LegendComponent, CanvasRenderer])

const { t } = useI18n()
const message = useMessage()
const dashboard = ref<Dashboard | null>(null)
const loading = ref(true)

async function loadData() {
  loading.value = true
  try {
    const res = await getDashboard()
    dashboard.value = res.data
  } catch (e) {
    console.error(e)
    message.error(t('common.error'))
  } finally {
    loading.value = false
  }
}

function formatTokens(n: number): string {
  if (n >= 1000000) return (n / 1000000).toFixed(1) + 'M'
  if (n >= 1000) return (n / 1000).toFixed(1) + 'K'
  return String(n)
}

function formatLatency(ms: number): string {
  if (ms >= 1000) return (ms / 1000).toFixed(1) + 's'
  return Math.round(ms) + 'ms'
}

function statusType(status: string): 'success' | 'warning' | 'error' | 'default' {
  if (status === 'active') return 'success'
  if (status === 'disabled') return 'warning'
  if (status === 'error') return 'error'
  return 'default'
}

function timeAgo(dateStr: string): string {
  if (!dateStr) return '-'
  const normalized = dateStr.replace(' ', 'T')
  const date = new Date(normalized)
  if (isNaN(date.getTime())) return dateStr
  const now = new Date()
  const diffMs = now.getTime() - date.getTime()
  if (diffMs < 0) return t('dashboard.justNow')
  const diffSec = Math.floor(diffMs / 1000)
  if (diffSec < 60) return t('dashboard.justNow')
  const diffMin = Math.floor(diffSec / 60)
  if (diffMin < 60) return t('dashboard.minutesAgo', { n: diffMin })
  const diffHour = Math.floor(diffMin / 60)
  if (diffHour < 24) return t('dashboard.hoursAgo', { n: diffHour })
  const diffDay = Math.floor(diffHour / 24)
  return t('dashboard.daysAgo', { n: diffDay })
}

// --- Account overview grid (waffle chart) ---
const accountGrid = computed(() => {
  const d = dashboard.value
  if (!d) return []
  const cells: string[] = []
  for (let i = 0; i < d.active_accounts; i++) cells.push('active')
  for (let i = 0; i < d.disabled_accounts; i++) cells.push('disabled')
  for (let i = 0; i < d.error_accounts; i++) cells.push('error')
  return cells
})

// --- Pie charts ---
const statusColorMap: Record<string, string> = { success: '#18a058', error: '#d03050' }

const statusPieOption = computed(() => {
  const dist = dashboard.value?.status_distribution || {}
  const data = Object.entries(dist).map(([name, value]) => ({
    name: name === 'success' ? t('common.success') : name === 'error' ? t('common.error') : name,
    value,
    itemStyle: { color: statusColorMap[name] || '#999' },
  }))
  if (data.length === 0) return null
  return {
    tooltip: { trigger: 'item', formatter: '{b}: {c} ({d}%)' },
    legend: { orient: 'vertical' as const, right: 16, top: 'center', textStyle: { fontSize: 12, color: '#666' } },
    series: [{
      type: 'pie', radius: ['45%', '70%'], center: ['35%', '50%'],
      avoidLabelOverlap: true,
      itemStyle: { borderRadius: 6, borderColor: '#fff', borderWidth: 2 },
      label: { show: false },
      emphasis: { label: { show: true, fontSize: 14, fontWeight: 'bold' } },
      data,
    }],
  }
})

const quotaPieOption = computed(() => {
  const overview = dashboard.value?.quota_overview
  if (!overview || overview.total_accounts === 0) return null
  return {
    tooltip: { trigger: 'item', formatter: '{b}: {c}% ({d}%)' },
    legend: { orient: 'vertical' as const, right: 16, top: 'center', textStyle: { fontSize: 12, color: '#666' } },
    series: [{
      type: 'pie', radius: ['45%', '70%'], center: ['35%', '50%'],
      avoidLabelOverlap: true,
      itemStyle: { borderRadius: 6, borderColor: '#fff', borderWidth: 2 },
      label: { show: false },
      emphasis: { label: { show: true, fontSize: 14, fontWeight: 'bold' } },
      data: [
        { name: t('dashboard.quotaRemaining'), value: Math.round(overview.avg_remaining * 10) / 10, itemStyle: { color: '#18a058' } },
        { name: t('dashboard.quotaUsed'), value: Math.round(overview.avg_used * 10) / 10, itemStyle: { color: '#f0a020' } },
      ],
    }],
  }
})

const modelPieOption = computed(() => {
  const dist = dashboard.value?.model_distribution || {}
  const data = Object.entries(dist).map(([name, value]) => ({ name, value }))
  if (data.length === 0) return null
  return {
    tooltip: { trigger: 'item', formatter: '{b}: {c} ({d}%)' },
    legend: { orient: 'vertical' as const, right: 16, top: 'center', textStyle: { fontSize: 12, color: '#666' } },
    series: [{
      type: 'pie', radius: ['45%', '70%'], center: ['35%', '50%'],
      avoidLabelOverlap: true,
      itemStyle: { borderRadius: 6, borderColor: '#fff', borderWidth: 2 },
      label: { show: false },
      emphasis: { label: { show: true, fontSize: 14, fontWeight: 'bold' } },
      data,
    }],
    color: ['#2080f0', '#18a058', '#f0a020', '#d03050', '#722ed1', '#13c2c2', '#eb2f96', '#faad14'],
  }
})

const recentAccountColumns = computed(() => [
  {
    title: () => t('accounts.email'), key: 'email', ellipsis: { tooltip: true }, width: 200, align: 'center' as const,
  },
  {
    title: () => t('common.status'), key: 'status', width: 80, align: 'center' as const,
    render: (row: RecentAccount) => h(NTag, { type: statusType(row.status), size: 'small', round: true }, { default: () => row.status }),
  },
  {
    title: () => t('accounts.plan'), key: 'plan', width: 70, align: 'center' as const,
    render: (row: RecentAccount) => h(NTag, { size: 'small', bordered: false }, { default: () => row.plan || 'free' }),
  },
  {
    title: () => t('accounts.quotaRemaining'), key: 'quota_remaining', width: 130,
    render: (row: RecentAccount) => {
      const pct = Math.max(0, Math.min(100, Math.round(row.quota_remaining)))
      const color = pct > 60 ? '#18a058' : pct > 30 ? '#f0a020' : '#d03050'
      return h(NProgress, { type: 'line', percentage: pct, color, height: 14, showIndicator: true, indicatorPlacement: 'inside' })
    },
  },
  {
    title: () => t('dashboard.recentRequests'), key: 'recent_requests', width: 100, align: 'center' as const,
    render: (row: RecentAccount) => h(NText, {}, { default: () => `${row.recent_requests} ${t('dashboard.requestUnit')}` }),
  },
  {
    title: () => t('dashboard.lastUsed'), key: 'last_used', width: 110, align: 'center' as const,
    render: (row: RecentAccount) => h(NText, { depth: 3 }, { default: () => timeAgo(row.last_used) }),
  },
])

onMounted(loadData)
</script>

<template>
  <n-spin :show="loading">
    <n-space vertical :size="20">
      <!-- 5 Stat Cards -->
      <n-grid :cols="5" :x-gap="12" :y-gap="12" responsive="screen" item-responsive>
        <n-grid-item span="5 m:1">
          <div class="metric-card metric-blue">
            <div class="metric-label">{{ t('dashboard.activeAccounts') }}</div>
            <div class="metric-value">{{ dashboard?.active_accounts ?? 0 }}<span class="metric-suffix"> / {{ dashboard?.total_accounts ?? 0 }}</span></div>
          </div>
        </n-grid-item>
        <n-grid-item span="5 m:1">
          <div class="metric-card metric-green">
            <div class="metric-label">{{ t('dashboard.todayRequests') }}</div>
            <div class="metric-value">{{ dashboard?.today_requests ?? 0 }}</div>
          </div>
        </n-grid-item>
        <n-grid-item span="5 m:1">
          <div class="metric-card metric-teal">
            <div class="metric-label">{{ t('dashboard.successRate') }}</div>
            <div class="metric-value">{{ (dashboard?.success_rate ?? 0).toFixed(1) }}<span class="metric-unit">%</span></div>
          </div>
        </n-grid-item>
        <n-grid-item span="5 m:1">
          <div class="metric-card metric-purple">
            <div class="metric-label">{{ t('dashboard.totalTokens') }}</div>
            <div class="metric-value">{{ formatTokens(dashboard?.today_total_tokens ?? 0) }}</div>
          </div>
        </n-grid-item>
        <n-grid-item span="5 m:1">
          <div class="metric-card metric-orange">
            <div class="metric-label">{{ t('dashboard.avgLatency') }}</div>
            <div class="metric-value">{{ formatLatency(dashboard?.today_avg_latency ?? 0) }}</div>
          </div>
        </n-grid-item>
      </n-grid>

      <!-- Account Overview — Grid Style -->
      <n-card :title="t('dashboard.accountOverview')" size="small" class="stat-card">
        <template #header-extra>
          <n-text depth="3" style="font-size: 12px; font-family: 'SF Mono', Monaco, Consolas, monospace">
            {{ dashboard?.total_accounts ?? 0 }} {{ t('common.total') }}
          </n-text>
        </template>
        <div class="account-grid">
          <span
            v-for="(status, i) in accountGrid"
            :key="i"
            class="grid-cell"
            :class="'cell-' + status"
          ></span>
        </div>
        <div class="grid-legend">
          <span class="legend-item">
            <span class="legend-dot cell-active"></span>
            {{ t('dashboard.active') }}
            <span class="legend-count">{{ dashboard?.active_accounts ?? 0 }}</span>
          </span>
          <span class="legend-item">
            <span class="legend-dot cell-disabled"></span>
            {{ t('dashboard.disabledExhausted') }}
            <span class="legend-count">{{ dashboard?.disabled_accounts ?? 0 }}</span>
          </span>
          <span class="legend-item">
            <span class="legend-dot cell-error"></span>
            {{ t('dashboard.error') }}
            <span class="legend-count">{{ dashboard?.error_accounts ?? 0 }}</span>
          </span>
        </div>
      </n-card>

      <!-- Three Pie Charts -->
      <n-grid :cols="3" :x-gap="16" :y-gap="16" responsive="screen" item-responsive>
        <n-grid-item span="3 m:1">
          <n-card :title="t('dashboard.requestStatus')" size="small" class="stat-card">
            <div v-if="statusPieOption" style="height: 280px">
              <v-chart :option="statusPieOption" autoresize />
            </div>
            <div v-else style="text-align: center; padding: 40px 0">
              <n-text depth="3">{{ t('dashboard.noRequests') }}</n-text>
            </div>
          </n-card>
        </n-grid-item>
        <n-grid-item span="3 m:1">
          <n-card :title="t('dashboard.quotaOverview')" size="small" class="stat-card">
            <div v-if="quotaPieOption" style="height: 280px">
              <v-chart :option="quotaPieOption" autoresize />
            </div>
            <div v-else style="text-align: center; padding: 40px 0">
              <n-text depth="3">{{ t('common.noData') }}</n-text>
            </div>
            <template #header-extra v-if="dashboard?.quota_overview">
              <n-text depth="3" style="font-size: 12px">
                {{ t('dashboard.totalAccountsCount', { count: dashboard.quota_overview.total_accounts }) }}
              </n-text>
            </template>
          </n-card>
        </n-grid-item>
        <n-grid-item span="3 m:1">
          <n-card :title="t('dashboard.modelUsage')" size="small" class="stat-card">
            <div v-if="modelPieOption" style="height: 280px">
              <v-chart :option="modelPieOption" autoresize />
            </div>
            <div v-else style="text-align: center; padding: 40px 0">
              <n-text depth="3">{{ t('dashboard.noRequests') }}</n-text>
            </div>
          </n-card>
        </n-grid-item>
      </n-grid>

      <!-- Recent Used Accounts -->
      <n-card :title="t('dashboard.recentAccounts')" size="small" class="stat-card">
        <template #header-extra v-if="dashboard?.recent_accounts?.length">
          <n-text depth="3" style="font-size: 12px">
            {{ t('dashboard.totalCount', { count: dashboard.recent_accounts.length }) }}
          </n-text>
        </template>
        <n-data-table
          v-if="dashboard?.recent_accounts && dashboard.recent_accounts.length > 0"
          :columns="recentAccountColumns"
          :data="dashboard.recent_accounts"
          :bordered="false"
          size="small"
          :pagination="false"
          :max-height="400"
          striped
          :row-key="(row: RecentAccount) => row.id"
        />
        <div v-else style="text-align: center; padding: 30px 0">
          <n-text depth="3">{{ t('dashboard.noRecentAccounts') }}</n-text>
        </div>
      </n-card>
    </n-space>
  </n-spin>
</template>

<style scoped>
.stat-card {
  border-radius: 8px;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08);
}

/* --- Metric Cards --- */
.metric-card {
  background: #fff;
  border-radius: 8px;
  padding: 16px 18px;
  border-left: 3px solid #ccc;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08);
  transition: box-shadow 0.2s;
}
.metric-card:hover {
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.12);
}
.metric-label {
  font-size: 12px;
  color: #888;
  margin-bottom: 6px;
  letter-spacing: 0.3px;
}
.metric-value {
  font-size: 26px;
  font-weight: 700;
  font-family: 'SF Mono', Monaco, Consolas, 'Courier New', monospace;
  line-height: 1.1;
  color: #1a1a1a;
}
.metric-suffix {
  font-size: 14px;
  font-weight: 400;
  color: #999;
}
.metric-unit {
  font-size: 16px;
  font-weight: 400;
  color: #999;
  margin-left: 1px;
}

.metric-blue   { border-left-color: #2080f0; }
.metric-green  { border-left-color: #18a058; }
.metric-teal   { border-left-color: #0e7a6e; }
.metric-purple { border-left-color: #722ed1; }
.metric-orange { border-left-color: #f0a020; }

/* --- Account Grid (waffle chart) --- */
.account-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 2px;
  padding: 4px 0 12px;
}
.grid-cell {
  width: 8px;
  height: 8px;
  border-radius: 2px;
}
.cell-active    { background: #18a058; }
.cell-disabled  { background: #c0c0c0; }
.cell-error     { background: #d03050; }

.grid-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
  font-size: 12px;
  color: #666;
  font-family: 'SF Mono', Monaco, Consolas, 'Courier New', monospace;
}
.legend-item {
  display: flex;
  align-items: center;
  gap: 4px;
}
.legend-dot {
  display: inline-block;
  width: 10px;
  height: 10px;
  border-radius: 2px;
}
.legend-count {
  font-weight: 600;
  color: #333;
  margin-left: 2px;
}
</style>
