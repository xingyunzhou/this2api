import client from './client'

export interface Settings {
  max_fail_count: number
  cooldown_seconds: number
  quota_check_interval: string
  token_refresh_interval: string
  log_retention_days: number
  scheduling_mode: string
  anti_truncation: boolean
}

export const getSettings = () => client.get<Settings>('/settings')
export const updateLogRetention = (days: number) => client.post('/settings/log-retention', { retention_days: days })
export const cleanupLogs = () => client.post<{ deleted: number; message: string }>('/settings/cleanup-logs')
export const updateSchedulingMode = (mode: string) => client.post('/settings/scheduling-mode', { scheduling_mode: mode })
export const updateAntiTruncation = (enabled: boolean) => client.post('/settings/anti-truncation', { anti_truncation: enabled })
