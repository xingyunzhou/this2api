import client from './client'

export interface Account {
  id: number
  email: string
  given_name: string
  family_name: string
  status: string
  plan: string
  quota_used: number
  quota_remaining: number
  quota_updated_at: string | null
  total_requests: number
  total_tokens_used: number
  error_message: string
  registered_at: string | null
  created_at: string
}

export interface AccountImportItem {
  email: string
  password: string
  given_name?: string
  family_name?: string
  id_token?: string
  access_token?: string
  refresh_token?: string
  registered_at?: string
}

export const getAccounts = () => client.get<Account[]>('/accounts')
export const createAccount = (data: { email: string; password: string; given_name?: string; family_name?: string }) => client.post('/accounts', data)
export const importAccounts = (data: AccountImportItem[]) => client.post('/accounts/import', data)
export const exportAccounts = () => client.get<AccountImportItem[]>('/accounts/export')
export const updateAccount = (id: number, data: Partial<Account>) => client.put(`/accounts/${id}`, data)
export const deleteAccount = (id: number) => client.delete(`/accounts/${id}`)
export const enableAccount = (id: number) => client.post(`/accounts/${id}/enable`)
export const disableAccount = (id: number) => client.post(`/accounts/${id}/disable`)
export const refreshAccountQuota = (id: number) => client.post(`/accounts/${id}/refresh`)
export const refreshAllQuotas = () => client.post('/accounts/refresh-all')
export const batchAction = (ids: number[], action: string) => client.post('/accounts/batch', { ids, action })
