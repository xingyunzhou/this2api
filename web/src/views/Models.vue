<script setup lang="ts">
import { ref, onMounted, computed } from 'vue'
import { NCard, NSpace, NText, NTag, NCode, NDivider, NCollapse, NCollapseItem, NTabs, NTabPane, useMessage } from 'naive-ui'
import { useI18n } from 'vue-i18n'
import client from '../api/client'

const { t } = useI18n()
const message = useMessage()

interface ModelInfo {
  id: string
  object: string
  owned_by: string
  tier?: string // free | pro
}

interface ModelListResponse {
  object: string
  data: ModelInfo[]
}

const models = ref<ModelInfo[]>([])
const loading = ref(true)

const providerColors: Record<string, string> = {
  'Anthropic': '#d4770c',
  'OpenAI': '#10a37f',
  'Google': '#4285f4',
  'Meta': '#0668e1',
  'xAI': '#1d1d1f',
  'Mistral AI': '#ff7000',
  'Amazon': '#ff9900',
  'Cohere': '#39594d',
  'AI21 Labs': '#6c63ff',
}

function getProviderColor(name: string): string {
  return providerColors[name] || '#8c8c8c'
}

const modelGroups = computed(() => {
  const groups: Record<string, ModelInfo[]> = {}
  // Group by owned_by (provider from upstream)
  for (const m of models.value) {
    const provider = m.owned_by || 'Other'
    if (!groups[provider]) groups[provider] = []
    groups[provider]!.push(m)
  }
  // Sort by provider importance, then alphabetically
  const priorityOrder = ['Anthropic', 'OpenAI', 'Google', 'Meta', 'xAI', 'Mistral AI', 'Amazon', 'Cohere', 'AI21 Labs']
  const result: { name: string; models: ModelInfo[] }[] = []
  for (const name of priorityOrder) {
    if (groups[name]) {
      result.push({ name, models: groups[name] })
      delete groups[name]
    }
  }
  // Remaining providers
  for (const name of Object.keys(groups).sort()) {
    result.push({ name, models: groups[name]! })
  }
  return result
})

async function loadModels() {
  loading.value = true
  try {
    const { data } = await client.get<ModelListResponse>('/models')
    models.value = data.data || []
  } catch {
    message.error(t('common.error'))
  } finally {
    loading.value = false
  }
}

function copyText(text: string) {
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
  textarea.style.position = 'fixed'
  textarea.style.left = '-9999px'
  document.body.appendChild(textarea)
  textarea.select()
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

// --- Terminal config constants ---

// PowerShell
const psOpenai = [
  '$env:OPENAI_BASE_URL="http://YOUR_HOST:8000/v1"',
  '$env:OPENAI_API_KEY="sk-your-api-key"',
].join('\n')

const psAnthropic = [
  '$env:ANTHROPIC_BASE_URL="http://YOUR_HOST:8000"',
  '$env:ANTHROPIC_API_KEY="sk-your-api-key"',
].join('\n')

// Bash / Linux / macOS
const bashOpenai = [
  'export OPENAI_BASE_URL="http://YOUR_HOST:8000/v1"',
  'export OPENAI_API_KEY="sk-your-api-key"',
].join('\n')

const bashAnthropic = [
  'export ANTHROPIC_BASE_URL="http://YOUR_HOST:8000"',
  'export ANTHROPIC_API_KEY="sk-your-api-key"',
].join('\n')

// curl examples
const curlOpenaiExample = `curl http://YOUR_HOST:8000/v1/chat/completions \\
  -H 'Authorization: Bearer sk-your-api-key' \\
  -H 'Content-Type: application/json' \\
  -d '{
    "model": "claude-sonnet-4-5",
    "messages": [{"role": "user", "content": "Hello"}]
  }'`

const curlAnthropicExample = `curl http://YOUR_HOST:8000/v1/messages \\
  -H 'x-api-key: sk-your-api-key' \\
  -H 'Content-Type: application/json' \\
  -H 'anthropic-version: 2023-06-01' \\
  -d '{
    "model": "claude-sonnet-4-5",
    "max_tokens": 1024,
    "messages": [{"role": "user", "content": "Hello"}]
  }'`

onMounted(loadModels)
</script>

<template>
  <div style="max-width: 780px; margin: 0 auto">
    <n-space vertical :size="16">
      <!-- Quick Setup -->
      <n-card :title="t('models.quickSetup')" size="small" class="page-card">
        <n-text depth="3" style="font-size: 13px; display: block; margin-bottom: 12px">
          {{ t('models.quickSetupHint') }}
        </n-text>

        <n-tabs type="line" size="small" style="margin-bottom: -8px">
          <!-- PowerShell -->
          <n-tab-pane name="powershell" tab="PowerShell">
            <n-space vertical :size="12">
              <div>
                <n-space align="center" :size="8" style="margin-bottom: 6px">
                  <n-tag type="success" size="small" :bordered="false">OpenAI</n-tag>
                  <n-text depth="3" style="font-size: 12px">ChatGPT / OpenAI SDK / Cursor</n-text>
                </n-space>
                <div class="code-block" @click="copyText(psOpenai)">
                  <pre class="code-pre">{{ psOpenai }}</pre>
                  <span class="copy-hint">{{ t('models.clickToCopy') }}</span>
                </div>
              </div>
              <div>
                <n-space align="center" :size="8" style="margin-bottom: 6px">
                  <n-tag type="warning" size="small" :bordered="false">Anthropic</n-tag>
                  <n-text depth="3" style="font-size: 12px">Claude Code / Claude SDK</n-text>
                </n-space>
                <div class="code-block" @click="copyText(psAnthropic)">
                  <pre class="code-pre">{{ psAnthropic }}</pre>
                  <span class="copy-hint">{{ t('models.clickToCopy') }}</span>
                </div>
              </div>
            </n-space>
          </n-tab-pane>

          <!-- Bash -->
          <n-tab-pane name="bash" tab="Bash / Linux / macOS">
            <n-space vertical :size="12">
              <div>
                <n-space align="center" :size="8" style="margin-bottom: 6px">
                  <n-tag type="success" size="small" :bordered="false">OpenAI</n-tag>
                  <n-text depth="3" style="font-size: 12px">ChatGPT / OpenAI SDK / Cursor</n-text>
                </n-space>
                <div class="code-block" @click="copyText(bashOpenai)">
                  <pre class="code-pre">{{ bashOpenai }}</pre>
                  <span class="copy-hint">{{ t('models.clickToCopy') }}</span>
                </div>
              </div>
              <div>
                <n-space align="center" :size="8" style="margin-bottom: 6px">
                  <n-tag type="warning" size="small" :bordered="false">Anthropic</n-tag>
                  <n-text depth="3" style="font-size: 12px">Claude Code / Claude SDK</n-text>
                </n-space>
                <div class="code-block" @click="copyText(bashAnthropic)">
                  <pre class="code-pre">{{ bashAnthropic }}</pre>
                  <span class="copy-hint">{{ t('models.clickToCopy') }}</span>
                </div>
              </div>
            </n-space>
          </n-tab-pane>
        </n-tabs>

        <n-divider style="margin: 12px 0 8px" />
        <n-text depth="3" style="font-size: 12px; line-height: 1.6; display: block">
          {{ t('models.envNote') }}
        </n-text>
      </n-card>

      <!-- API Endpoints -->
      <n-card :title="t('models.connectionGuide')" size="small" class="page-card">
        <n-space vertical :size="16">
          <div>
            <n-space align="center" :size="8" style="margin-bottom: 8px">
              <n-tag type="success" size="small" :bordered="false">OpenAI</n-tag>
              <n-text strong>{{ t('models.openaiFormat') }}</n-text>
            </n-space>
            <n-text depth="3" style="font-size: 13px; display: block; margin-bottom: 6px">
              {{ t('models.openaiDesc') }}
            </n-text>
            <div class="code-block" @click="copyText('POST /v1/chat/completions')">
              <code>POST /v1/chat/completions</code>
              <span class="copy-hint">{{ t('models.clickToCopy') }}</span>
            </div>
          </div>
          <n-divider style="margin: 4px 0" />
          <div>
            <n-space align="center" :size="8" style="margin-bottom: 8px">
              <n-tag type="warning" size="small" :bordered="false">Anthropic</n-tag>
              <n-text strong>{{ t('models.anthropicFormat') }}</n-text>
            </n-space>
            <n-text depth="3" style="font-size: 13px; display: block; margin-bottom: 6px">
              {{ t('models.anthropicDesc') }}
            </n-text>
            <div class="code-block" @click="copyText('POST /v1/messages')">
              <code>POST /v1/messages</code>
              <span class="copy-hint">{{ t('models.clickToCopy') }}</span>
            </div>
          </div>
        </n-space>
      </n-card>

      <!-- curl Examples -->
      <n-card :title="t('models.quickExamples')" size="small" class="page-card">
        <n-collapse>
          <n-collapse-item :title="t('models.curlOpenai')" name="curl-openai">
            <div class="code-block" @click="copyText(curlOpenaiExample)">
              <pre class="code-pre">{{ curlOpenaiExample }}</pre>
              <span class="copy-hint">{{ t('models.clickToCopy') }}</span>
            </div>
          </n-collapse-item>
          <n-collapse-item :title="t('models.curlAnthropic')" name="curl-anthropic">
            <div class="code-block" @click="copyText(curlAnthropicExample)">
              <pre class="code-pre">{{ curlAnthropicExample }}</pre>
              <span class="copy-hint">{{ t('models.clickToCopy') }}</span>
            </div>
          </n-collapse-item>
        </n-collapse>
      </n-card>

      <!-- Model List -->
      <n-card :title="t('models.availableModels')" size="small" class="page-card">
        <n-text depth="3" style="font-size: 13px; display: block; margin-bottom: 12px">
          {{ t('models.modelCount', { count: models.length }) }}
        </n-text>
        <div class="provider-list">
          <div v-for="group in modelGroups" :key="group.name" class="provider-section">
            <div class="provider-header">
              <span class="provider-dot" :style="{ background: getProviderColor(group.name) }"></span>
              <n-text strong style="font-size: 14px">{{ group.name }}</n-text>
              <n-tag size="tiny" :bordered="false" round style="margin-left: 6px">{{ group.models.length }}</n-tag>
            </div>
            <div class="model-grid">
              <div
                v-for="m in group.models"
                :key="m.id"
                class="model-item"
                :class="{ 'model-pro': m.tier === 'pro' }"
                @click="copyText(m.id)"
              >
                <n-code style="font-size: 13px">{{ m.id }}</n-code>
                <span v-if="m.tier === 'pro'" class="tier-badge">PRO</span>
              </div>
            </div>
          </div>
        </div>
      </n-card>
    </n-space>
  </div>
</template>

<style scoped>
.page-card {
  border-radius: 8px;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08);
}

.code-block {
  position: relative;
  background: #f6f8fa;
  border: 1px solid #e8e8e8;
  border-radius: 6px;
  padding: 8px 12px;
  cursor: pointer;
  transition: background 0.2s;
  font-family: 'SF Mono', Monaco, Consolas, 'Courier New', monospace;
  font-size: 13px;
  color: #24292f;
}

.code-block:hover {
  background: #eef1f5;
}

.code-block:hover .copy-hint {
  opacity: 1;
}

.copy-hint {
  position: absolute;
  right: 8px;
  top: 8px;
  font-size: 11px;
  color: #999;
  opacity: 0;
  transition: opacity 0.2s;
  font-family: -apple-system, BlinkMacSystemFont, sans-serif;
}

.code-pre {
  margin: 0;
  white-space: pre-wrap;
  font-size: 12px;
  font-family: inherit;
  line-height: 1.6;
}

.provider-list {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.provider-section {
  padding: 12px;
  background: #fafbfc;
  border-radius: 8px;
  border: 1px solid #f0f0f0;
}

.provider-header {
  display: flex;
  align-items: center;
  margin-bottom: 10px;
}

.provider-dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  margin-right: 8px;
  flex-shrink: 0;
}

.model-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.model-item {
  background: #f6f8fa;
  border: 1px solid #e8e8e8;
  border-radius: 6px;
  padding: 4px 10px;
  cursor: pointer;
  transition: all 0.2s;
}

.model-item:hover {
  background: #e8f4fd;
  border-color: #91caff;
}

.model-pro {
  border-color: #ffd666;
}

.tier-badge {
  display: inline-block;
  margin-left: 4px;
  padding: 0 4px;
  font-size: 10px;
  font-weight: 600;
  line-height: 16px;
  border-radius: 3px;
  background: #fff7e6;
  color: #d48806;
  font-family: -apple-system, BlinkMacSystemFont, sans-serif;
  vertical-align: middle;
}
</style>
