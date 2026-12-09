import { apiClient } from './client'
import type {
  AdminActionKind, AdminActionPage, AdminListingPage, AdminOverview, AdminUserDetail, AdminUserPage, AdminUserStatus,
  AdminHighlight, AdminNeighborhood, Category, HighlightPriceNotice, ListingStatus, NeighborhoodMerge, NeighborhoodRef, ReportGroupPage, ResolvedReportPage, ResolvedReportStatus,
} from './types'

// Filtros da lista de anúncios do admin. `q` segue a busca do feed (2 a 100 caracteres).
export interface AdminListingFilters {
  status?: ListingStatus
  category?: Category
  neighborhood_id?: string
  user_id?: string
  q?: string
}

// Filtros do histórico. `from` e `to` são AAAA-MM-DD, dias inteiros no horário de Brasília.
export interface AdminActionFilters {
  admin_id?: string
  action?: AdminActionKind
  from?: string
  to?: string
}

// Filtros da aba Usuários. `q` busca no nome e no e-mail (2 a 100 caracteres).
export interface AdminUserFilters {
  q?: string
  neighborhood_id?: string
  status?: AdminUserStatus
}

// Ações sobre uma conta. Só a suspensão exige motivo; nas outras ele é uma nota opcional.
export type AdminUserAction = 'suspend' | 'reactivate' | 'promote' | 'demote' | 'resend-confirmation'

export const adminApi = {
  overview: () => apiClient.get<AdminOverview>('/admin/overview').then(r => r.data),
  listings: (filters: AdminListingFilters, page: number) =>
    apiClient.get<AdminListingPage>('/admin/listings', { params: { ...filters, page } }).then(r => r.data),
  actions: (filters: AdminActionFilters, page: number) =>
    apiClient.get<AdminActionPage>('/admin/actions', { params: { ...filters, page } }).then(r => r.data),
  removeListing: (id: string, reason: string) =>
    apiClient.post(`/admin/listings/${id}/remove`, { reason }).then(() => undefined),
  // Fila de denúncias abertas, um item por anúncio.
  openReports: (page: number) =>
    apiClient.get<ReportGroupPage>('/admin/reports', { params: { status: 'open', page } }).then(r => r.data),
  resolvedReports: (status: 'resolved' | ResolvedReportStatus, page: number) =>
    apiClient.get<ResolvedReportPage>('/admin/reports', { params: { status, page } }).then(r => r.data),
  // Quantas denúncias estão abertas: o número do item "Admin" do menu.
  openReportCount: () => apiClient.get<{ open: number }>('/admin/reports/open-count').then(r => r.data.open),
  // Arquiva as denúncias abertas do anúncio como improcedentes; a nota é opcional.
  archiveReports: (listingId: string, note: string) =>
    apiClient.post(`/admin/listings/${listingId}/reports/archive`, note ? { note } : {}).then(() => undefined),
  users: (filters: AdminUserFilters, page: number) =>
    apiClient.get<AdminUserPage>('/admin/users', { params: { ...filters, page } }).then(r => r.data),
  user: (id: string) => apiClient.get<AdminUserDetail>(`/admin/users/${id}`).then(r => r.data),
  // Corrige o bairro da conta pelo CEP: sem senha, sem prazo, e os anúncios não vão junto.
  setUserNeighborhood: (id: string, cep: string, reason: string) =>
    apiClient.post(`/admin/users/${id}/neighborhood`, reason ? { cep, reason } : { cep }).then(() => undefined),
  userAction: (id: string, action: AdminUserAction, reason: string) =>
    apiClient.post(`/admin/users/${id}/${action}`, reason ? { reason } : {}).then(() => undefined),
  neighborhoods: (q?: string) =>
    apiClient.get<{ items: AdminNeighborhood[] }>('/admin/neighborhoods', { params: { q } }).then(r => r.data.items),
  borders: (id: string) =>
    apiClient.get<{ items: NeighborhoodRef[] }>(`/admin/neighborhoods/${id}/borders`).then(r => r.data.items),
  addBorder: (id: string, neighborId: string, reason: string) =>
    apiClient.post(`/admin/neighborhoods/${id}/borders`, reason ? { neighbor_id: neighborId, reason } : { neighbor_id: neighborId })
      .then(() => undefined),
  removeBorder: (id: string, neighborId: string, reason: string) =>
    apiClient.post(`/admin/neighborhoods/${id}/borders/remove`, reason ? { neighbor_id: neighborId, reason } : { neighbor_id: neighborId })
      .then(() => undefined),
  // `id` é o bairro que fica; `fromId`, o que sai.
  mergePreview: (id: string, fromId: string) =>
    apiClient.get<NeighborhoodMerge>(`/admin/neighborhoods/${id}/merge-preview`, { params: { from_id: fromId } }).then(r => r.data),
  merge: (id: string, fromId: string, reason: string) =>
    apiClient.post<NeighborhoodMerge>(`/admin/neighborhoods/${id}/merge`, reason ? { from_id: fromId, reason } : { from_id: fromId })
      .then(r => r.data),
  // Fila de destaques: aguardando e versões em revisão, os mais antigos primeiro (sem página).
  highlightQueue: () => apiClient.get<{ items: AdminHighlight[] }>('/admin/highlights').then(r => r.data.items),
  highlightLive: () => apiClient.get<{ items: AdminHighlight[] }>('/admin/highlights', { params: { status: 'approved' } }).then(r => r.data.items),
  highlight: (id: string) => apiClient.get<AdminHighlight>(`/admin/highlights/${id}`).then(r => r.data),
  // `updatedAt` é a string do JSON, sem passar por Date: a API compara com a precisão do banco.
  approveHighlight: (id: string, updatedAt: string) =>
    apiClient.post(`/admin/highlights/${id}/approve`, { updated_at: updatedAt }).then(() => undefined),
  rejectHighlight: (id: string, updatedAt: string, reason: string) =>
    apiClient.post(`/admin/highlights/${id}/reject`, { updated_at: updatedAt, reason }).then(() => undefined),
  removeHighlight: (id: string, reason: string) =>
    apiClient.post(`/admin/highlights/${id}/remove`, { reason }).then(() => undefined),
  setHighlightPriceNotice: (input: Pick<HighlightPriceNotice, 'mode' | 'text'>) =>
    apiClient.post<HighlightPriceNotice>('/admin/highlights/price-notice', input).then(r => r.data),
}
