import client from './client'

export interface RequestLog {
  id: number
  api_format: string
  model: string
  resolved_model: string
  prompt_tokens: number
  completion_tokens: number
  account_email: string
  status: string
  error_message: string
  latency_ms: number
  created_at: string
}

export interface PaginatedLogs {
  data: RequestLog[]
  total: number
  page: number
  size: number
}

export const getLogs = (page = 1, size = 50, model = '', status = '') => {
  const params = new URLSearchParams({ page: String(page), size: String(size) })
  if (model) params.set('model', model)
  if (status) params.set('status', status)
  return client.get<PaginatedLogs>(`/logs?${params}`)
}
