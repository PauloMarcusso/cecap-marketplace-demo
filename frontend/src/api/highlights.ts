import { apiClient } from './client'
import type { Highlight, HighlightBanner, HighlightKind, HighlightPriceNotice, HighlightPublic } from './types'

// Corpo de criar e editar. O bairro nunca vai: a API usa o da conta.
export interface HighlightInput {
  kind: HighlightKind
  title: string
  summary: string
  location: string
  ticket_price: string
  description: string
  link_url: string
  starts_at: string
  ends_at?: string
  show_from?: string
  // Só vale ao editar um aprovado (a versão em revisão volta para a aprovação).
  accept_rules?: boolean
}

export const highlightsApi = {
  // Página pública: 404 se não está aprovado, no período e de conta ativa.
  publicGet: (id: string) => apiClient.get<HighlightPublic>(`/highlights/${id}`).then(r => r.data),
  // Carrossel da home: a API sorteia a ordem a cada chamada; o app não guarda nem reordena.
  carousel: () => apiClient.get<{ items: HighlightBanner[] }>('/highlights/carousel').then(r => r.data.items),
  priceNotice: () => apiClient.get<HighlightPriceNotice>('/highlights/price-notice').then(r => r.data),
  mine: () => apiClient.get<{ items: Highlight[] }>('/me/highlights').then(r => r.data.items),
  get: (id: string) => apiClient.get<Highlight>(`/me/highlights/${id}`).then(r => r.data),
  create: (input: HighlightInput) => apiClient.post<Highlight>('/me/highlights', input).then(r => r.data),
  update: (id: string, input: HighlightInput) => apiClient.patch<Highlight>(`/me/highlights/${id}`, input).then(r => r.data),
  submit: (id: string, acceptRules: boolean) =>
    apiClient.post<Highlight>(`/me/highlights/${id}/submit`, { accept_rules: acceptRules }).then(r => r.data),
  end: (id: string) => apiClient.post<Highlight>(`/me/highlights/${id}/end`).then(r => r.data),
  remove: (id: string) => apiClient.delete(`/me/highlights/${id}`).then(() => undefined),
  setBanner: (id: string, file: File) => {
    const fd = new FormData()
    fd.append('photo', file)
    return apiClient.post<Highlight>(`/me/highlights/${id}/banner`, fd).then(r => r.data)
  },
  addPhotos: (id: string, files: File[]) => {
    const fd = new FormData()
    files.forEach(f => fd.append('photos', f))
    return apiClient.post<Highlight>(`/me/highlights/${id}/photos`, fd).then(r => r.data)
  },
  // `url` confere a foto com a posição: se as fotos mudaram, a API responde 409.
  removePhoto: (id: string, index: number, url: string) =>
    apiClient.delete<Highlight>(`/me/highlights/${id}/photos/${index}`, { params: { url } }).then(r => r.data),
}
