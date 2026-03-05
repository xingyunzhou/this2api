import client from './client'

export interface QuotaOverview {
  avg_used: number
  avg_remaining: number
  total_accounts: number
}

export interface RecentAccount {
  id: number
  email: string
  status: string
  plan: string
  quota_remaining: number
  total_requests: number
  total_tokens_used: number
  last_used: string
  recent_requests: number
}

export interface Dashboard {
  total_accounts: number
  active_accounts: number
  disabled_accounts: number
  error_accounts: number
  exhausted_accounts: number
  today_requests: number
  success_rate: number
  model_distribution: Record<string, number>
  today_total_tokens: number
  today_avg_latency: number
  status_distribution: Record<string, number>
  quota_overview: QuotaOverview
  recent_accounts: RecentAccount[]
}

export const getDashboard = () => client.get<Dashboard>('/dashboard')
