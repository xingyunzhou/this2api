import client from './client'

export interface ModelAlias {
  id: number
  from_model: string
  to_model: string
  created_at: string
  updated_at: string
}

export function getModelAliases() {
  return client.get<ModelAlias[]>('/model-aliases')
}

export function createModelAlias(from_model: string, to_model: string) {
  return client.post<ModelAlias>('/model-aliases', { from_model, to_model })
}

export function updateModelAlias(id: number, from_model: string, to_model: string) {
  return client.put(`/model-aliases/${id}`, { from_model, to_model })
}

export function deleteModelAlias(id: number) {
  return client.delete(`/model-aliases/${id}`)
}
