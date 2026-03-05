import client from './client'

export interface APIKey {
  id: number
  name: string
  key_prefix: string
  key: string
  is_active: boolean
  rate_limit: number
  total_requests: number
  last_used_at: string | null
  created_at: string
}

export interface CreatedAPIKey {
  id: number
  name: string
  key_prefix: string
  key: string
}

export const getAPIKeys = () => client.get<APIKey[]>('/apikeys')
export const createAPIKey = (name: string) => client.post<CreatedAPIKey>('/apikeys', { name })
export const deleteAPIKey = (id: number) => client.delete(`/apikeys/${id}`)
