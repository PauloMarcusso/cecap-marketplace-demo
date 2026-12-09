import { apiClient } from './client'
import type { FeedScope } from '../lib/feedScope'
import type { Category, ReportReason, PricePeriod, Purpose, PropertyType, ContactVisibility, FeedPage, Listing, MadeReportPage, ReceivedReportPage, ListingPage, ListingStatus } from './types'

export interface ListingInput {
  title: string
  description: string
  price?: number
  period?: PricePeriod
  purpose?: Purpose
  property_type?: PropertyType
  category: Category
  contact_phone?: string
  contact_whatsapp?: string
  contact_visibility: ContactVisibility
}

export const listingsApi = {
  // Sem `scope`, a API devolve "Todos"; "bairro" e "vizinhos" exigem sessão.
  // `q` busca no título e na descrição (2 a 100 caracteres; fora disso, 400 em `q`).
  feed: (params: { scope?: FeedScope; category?: Category; purpose?: Purpose; property_type?: PropertyType; q?: string; page?: number }) =>
    apiClient.get<FeedPage>('/listings', { params }).then(r => r.data),
  get: (id: string) => apiClient.get<Listing>(`/listings/${id}`).then(r => r.data),
  create: (input: ListingInput) => apiClient.post<Listing>('/listings', input).then(r => r.data),
  update: (id: string, input: ListingInput) => apiClient.patch<Listing>(`/listings/${id}`, input).then(r => r.data),
  // `url` confere a foto com a posição: se as fotos mudaram, a API responde 409.
  removePhoto: (id: string, index: number, url: string) =>
    apiClient.delete<Listing>(`/listings/${id}/photos/${index}`, { params: { url } }).then(r => r.data),
  // Troca a foto `index` pelo arquivo ajustado, no mesmo lugar; `url` confere a posição (409 se mudou).
  replacePhoto: (id: string, index: number, url: string, file: File) => {
    const fd = new FormData()
    fd.append('photo', file)
    return apiClient.put<Listing>(`/listings/${id}/photos/${index}`, fd, { params: { url } }).then(r => r.data)
  },
  // Baixa uma foto publicada para o editor. Direto do armazenamento (sem o token da API) e
  // sem cache: a cópia que a <img> guardou não tem os cabeçalhos de CORS que o fetch exige.
  downloadPhoto: async (url: string) => {
    const res = await fetch(url, { cache: 'no-store' })
    if (!res.ok) throw new Error(`foto ${res.status}`)
    const blob = await res.blob()
    return new File([blob], url.split('/').pop() || 'foto', { type: blob.type })
  },
  uploadPhotos: (id: string, files: File[]) => {
    const fd = new FormData()
    files.forEach(f => fd.append('photos', f))
    return apiClient.post<Listing>(`/listings/${id}/photos`, fd).then(r => r.data)
  },
  mine: (page = 1, status?: ListingStatus) =>
    apiClient.get<ListingPage>('/me/listings', { params: { page, status } }).then(r => r.data),
  renew: (id: string) => apiClient.patch<Listing>(`/listings/${id}/renew`).then(r => r.data),
  setStatus: (id: string, status: ListingStatus) =>
    apiClient.patch<Listing>(`/listings/${id}/status`, { status }).then(r => r.data),
  // Leva o anúncio para o bairro atual do dono (a API não aceita bairro vindo do navegador).
  moveToMyNeighborhood: (id: string) =>
    apiClient.post<Listing>(`/listings/${id}/move-to-my-neighborhood`).then(r => r.data),
  remove: (id: string) => apiClient.delete(`/listings/${id}`).then(() => undefined),
  // Denuncia o anúncio; devolve a mensagem de agradecimento da API.
  report: (id: string, reason: ReportReason, details: string) =>
    apiClient.post<{ message: string }>(`/listings/${id}/reports`, { reason, details }).then(r => r.data.message),
  // Denúncias que a pessoa fez e as procedentes sobre os anúncios dela (mais novas primeiro).
  reportsMade: (page = 1) => apiClient.get<MadeReportPage>('/me/reports/made', { params: { page } }).then(r => r.data),
  reportsReceived: (page = 1) => apiClient.get<ReceivedReportPage>('/me/reports/received', { params: { page } }).then(r => r.data),
}
