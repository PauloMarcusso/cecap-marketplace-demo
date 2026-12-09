export type Category = 'sale' | 'giveaway' | 'service' | 'wanted' | 'rent' | 'property'
// Imóveis: finalidade e tipo (só os anúncios dessa categoria têm).
export type Purpose = 'sale' | 'rent'
export type PropertyType = 'house' | 'apartment' | 'room' | 'land' | 'commercial'
// Período do preço do aluguel: só os anúncios de aluguel têm.
export type PricePeriod = 'day' | 'week' | 'month'
export type ListingStatus = 'active' | 'paused' | 'sold' | 'expired'
// neighborhood_only: só moradores do bairro do anúncio; registered: qualquer pessoa com conta.
export type ContactVisibility = 'neighborhood_only' | 'registered'
export type ContactHiddenReason = 'login_required' | 'email_unconfirmed' | 'neighborhood_only' | 'contact_limit'
// cidade: o bairro é a cidade toda (CEP sem bairro), mostrado como "Cunha (cidade toda)".
export type NeighborhoodKind = 'bairro' | 'cidade'

// Quem anuncia, como o detalhe do anúncio mostra (a API antiga pode não mandar). `member_since` é "AAAA-MM".
export interface ListingOwner { first_name: string; member_since: string; active_listings: number }

export interface Listing {
  id: string
  user_id: string
  title: string
  description: string
  price?: number
  period?: PricePeriod
  purpose?: Purpose
  property_type?: PropertyType
  category: Category
  photos: string[]
  contact_phone?: string
  contact_whatsapp?: string
  contact_visibility: ContactVisibility
  contact_hidden_reason?: ContactHiddenReason
  // Bairro do anúncio (id): o app compara com o da conta por ele, não pelo nome.
  neighborhood_id?: string | null
  neighborhood_name?: string
  neighborhood_kind?: NeighborhoodKind
  status: ListingStatus
  expires_at: string
  created_at: string
  owner?: ListingOwner
}

export interface ListingPage { items: Listing[]; has_more: boolean; page_size: number }
// Feed da Home: em "Meu bairro", completed_with_neighbors diz que o bairro tinha poucos
// anúncios e a lista foi completada com os dos vizinhos (os do bairro vêm primeiro).
export interface FeedPage extends ListingPage { completed_with_neighbors: boolean }
export interface Tokens { access_token: string; refresh_token: string }

export interface Me {
  id: string
  name: string
  email: string
  phone: string
  whatsapp: string
  is_admin: boolean
  // Bairro do cadastro (vem do CEP); no bairro "cidade toda", é o nome da cidade.
  neighborhood?: string
  // Bairro ligado à conta (o mesmo do anúncio). Os três vêm null sem bairro ligado e faltam numa
  // sessão guardada antes de o /me ser recarregado.
  neighborhood_id?: string | null
  neighborhood_name?: string | null
  neighborhood_kind?: NeighborhoodKind | null
  // Endereço e data de cadastro: faltam numa sessão guardada antes de o /me ser recarregado.
  cep?: string
  street?: string
  number?: string
  complement?: string
  created_at?: string
  // Ausente numa sessão antiga, antes de o /me ser recarregado: só `false` mostra o aviso.
  email_confirmed?: boolean
  // Só vem quando a pessoa não pode anunciar (cadastro incompleto): a mesma mensagem que a
  // API usa no 403.
  publish_refusal?: string
  // Só vem enquanto a troca de bairro por CEP está no prazo: a data (RFC 3339) em que ela volta a
  // ser liberada. Ausente quando já pode trocar.
  neighborhood_change_available_at?: string
}

// Painel admin (GET /admin/listings): o anúncio inteiro em qualquer status, mais o bairro (id,
// para o filtro) e o dono. Nunca traz telefone nem WhatsApp (só o contact_hidden_reason): o
// contato sai só no detalhe, GET /listings/:id.
export interface AdminListing extends Omit<Listing, 'owner' | 'contact_phone' | 'contact_whatsapp'> {
  neighborhood_id: string | null
  owner: { name: string; email: string }
}
export interface AdminListingPage { items: AdminListing[]; has_more: boolean; page_size: number }

// Ações gravadas no histórico do admin; as próximas histórias acrescentam as delas.
export type AdminActionKind =
  | 'remove_listing' | 'archive_reports'
  | 'suspend_user' | 'reactivate_user' | 'promote_user' | 'demote_user' | 'resend_confirmation' | 'resend_confirmation_failed'
  | 'change_user_neighborhood'
  | 'add_border' | 'remove_border' | 'merge_neighborhoods'
  | 'approve_highlight' | 'reject_highlight' | 'remove_highlight' | 'set_highlight_price_notice'
export type AdminTargetType = 'user' | 'listing' | 'neighborhood' | 'report' | 'highlight' | 'setting'

// Registro do histórico (GET /admin/actions). Os campos do admin vêm null se a conta dele foi
// apagada; `target_label` é o retrato do alvo (título do anúncio), legível depois que ele some.
export interface AdminAction {
  id: string
  admin_id: string | null
  admin_name: string | null
  admin_email: string | null
  action: AdminActionKind
  target_type: AdminTargetType
  target_id: string | null
  reason: string
  target_label: string
  created_at: string
}
export interface AdminActionPage { items: AdminAction[]; has_more: boolean; page_size: number }

// Visão geral do painel: números atuais, pendências, séries de 30 dias (horário de Brasília)
// e o ranking de bairros por anúncios ativos.
export interface OverviewDay { date: string; new_listings: number; new_users: number }
export interface OverviewRankedNeighborhood {
  id: string; name: string; city: string; state: string; kind: 'bairro' | 'cidade'; active_listings: number
}
export interface AdminOverview {
  users: { total: number; confirmed: number; suspended: number; confirmed_percent: number }
  listings: { by_status: Record<ListingStatus, number>; total: number }
  // open_reports: denúncias abertas (menu Admin); listings_with_open_reports: linhas da fila;
  // unconfirmed_accounts: o total de /admin/users?status=nao_confirmado.
  pending: { open_reports: number; listings_with_open_reports: number; unconfirmed_accounts: number }
  // Exatamente 30 dias terminando hoje, do mais antigo ao mais recente, com 0 nos vazios.
  activity_30_days: OverviewDay[]
  // Os 5 primeiros e "others" (anúncios ativos fora deles, inclusive sem bairro).
  top_neighborhoods: { items: OverviewRankedNeighborhood[]; others: number }
  neighborhoods_with_active_listings: number
  last_7_days: { new_users: number; new_listings: number }
  reports: { open: number }
}

// Motivos fixos de uma denúncia (os rótulos estão em REPORT_REASON_LABEL).
export type ReportReason = 'golpe' | 'proibido' | 'ofensivo' | 'spam' | 'outro'
// Situação de uma denúncia resolvida: procedente quando o admin removeu o anúncio,
// improcedente quando arquivou as denúncias, apagado_pelo_dono quando o dono apagou antes.
export type ResolvedReportStatus = 'procedente' | 'improcedente' | 'apagado_pelo_dono'
// Filtro da aba Denúncias: as abertas (a fila) ou as resolvidas, todas ou de um tipo.
export type ReportFilter = 'open' | 'resolved' | ResolvedReportStatus

// Quem aparece na fila do admin (quem denunciou, o dono, quem resolveu). Nunca traz telefone.
export interface ReportPerson { id: string; name: string; email: string }

// Denúncias abertas de um anúncio (GET /admin/reports), na ordem da API: mais denúncias
// primeiro, depois a mais antiga. `reports` vem da mais antiga para a mais nova.
export interface ReportGroup {
  // photo: URL da primeira foto, vazia se o anúncio não tem foto.
  listing: { id: string; title: string; status: ListingStatus; photo: string; owner: ReportPerson }
  count: number
  by_reason: Partial<Record<ReportReason, number>>
  oldest_at: string
  reports: { id: string; reason: ReportReason; details: string; created_at: string; reporter: ReportPerson }[]
}
export interface ReportGroupPage { items: ReportGroup[]; has_more: boolean; page_size: number }

// Denúncia resolvida (GET /admin/reports?status=resolved|procedente|improcedente|apagado_pelo_dono),
// mais recentes primeiro. `listing_id` vem null se o anúncio foi apagado; `listing_owner`, se a
// conta de quem anunciou foi; `resolved_by`, se a conta do admin foi ou se o dono apagou o anúncio.
export interface ResolvedReport {
  id: string
  listing_id: string | null
  listing_title: string
  listing_owner: ReportPerson | null
  reason: ReportReason
  details: string
  created_at: string
  reporter: ReportPerson
  status: ResolvedReportStatus
  resolved_at: string
  resolved_by: ReportPerson | null
  resolution_note: string
}
// Denúncia que a própria pessoa fez (GET /me/reports/made); `listing_id` é null com o anúncio apagado.
export interface MadeReport {
  id: string
  listing_id: string | null
  listing_title: string
  reason: ReportReason
  details: string
  status: 'open' | ResolvedReportStatus
  created_at: string
  resolved_at: string | null
}
export interface MadeReportPage { items: MadeReport[]; has_more: boolean; page_size: number }

// Denúncia procedente sobre um anúncio da pessoa (GET /me/reports/received). Nunca traz quem
// denunciou nem os detalhes.
export interface ReceivedReport {
  id: string
  listing_title: string
  reason: ReportReason
  created_at: string
  result: 'procedente'
  resolved_at: string
}
export interface ReceivedReportPage { items: ReceivedReport[]; has_more: boolean; page_size: number }

export interface ResolvedReportPage { items: ResolvedReport[]; has_more: boolean; page_size: number }

// Filtro de situação da aba Usuários. `admin` pode também estar em `ativo`.
export type AdminUserStatus = 'ativo' | 'nao_confirmado' | 'suspenso' | 'admin'

// Conta como o admin a vê (GET /admin/users). Nunca traz telefone, WhatsApp nem endereço.
// Os campos do bairro vêm null sem bairro ligado; `suspended_at` vem null na conta ativa.
export interface AdminUser {
  id: string
  name: string
  email: string
  email_confirmed: boolean
  cep: string
  neighborhood_id: string | null
  neighborhood_name: string | null
  neighborhood_kind: NeighborhoodKind | null
  is_admin: boolean
  suspended_at: string | null
  created_at: string
}
export interface AdminUserPage { items: AdminUser[]; has_more: boolean; page_size: number }

// Suspensão registrada no histórico; `admin_name` vem null se a conta do admin foi apagada.
export interface UserSuspension { at: string; reason: string; admin_name: string | null }

// Detalhe da conta (GET /admin/users/:id): o mesmo da lista, mais o motivo da suspensão atual,
// os anúncios por situação, as denúncias feitas e recebidas e as suspensões (a atual inclusive),
// mais novas primeiro.
export interface AdminUserDetail extends AdminUser {
  suspension_reason: string
  listings: Record<ListingStatus, number>
  reports_made: number
  reports_received: number
  suspensions: UserSuspension[]
}

// Bairro na aba Bairros do admin (GET /admin/neighborhoods): com quantos usuários, anúncios
// ativos e fronteiras ele conta.
export interface NeighborhoodRef {
  id: string
  name: string
  city: string
  state: string
  kind: NeighborhoodKind
}

export interface AdminNeighborhood extends NeighborhoodRef {
  users: number
  active_listings: number
  borders: number
}

// Prévia (e resultado) da junção: `keep` fica, `leaving` sai; os números são o que muda.
export interface NeighborhoodMerge {
  keep: NeighborhoodRef
  leaving: NeighborhoodRef
  users: number
  listings: number
  borders_moved: number
  borders_discarded: number
}

// Destaques ("Divulgar no bairro"): o pedido de quem tem conta. Espelha domain.Highlight.
export type HighlightKind = 'event' | 'promo'
export type HighlightStatus = 'draft' | 'pending' | 'approved' | 'rejected' | 'ended' | 'removed'

export interface Highlight {
  id: string
  revision_of: string | null
  // Versão em revisão de um aprovado (só na linha principal).
  revision: Highlight | null
  kind: HighlightKind
  status: HighlightStatus
  title: string
  summary: string
  location: string
  ticket_price: string
  description: string
  link_url: string
  starts_at: string
  ends_at: string | null
  show_from: string | null
  neighborhood_id: string
  neighborhood_name: string | null
  neighborhood_kind: NeighborhoodKind | null
  banner_photo: string | null
  photos: string[]
  rejection_reason: string
  approved_at: string | null
  live_from: string | null
  live_until: string | null
  ended_at: string | null
  submitted_at: string | null
  created_at: string
  updated_at: string
}

// Aviso de preço que o dono grava no painel; o formulário mostra o do servidor.
export interface HighlightPriceNotice {
  mode: 'free' | 'negotiable'
  text: string
}

// Destaque como o admin o vê: com quem pediu (nome e e-mail, nunca telefone, WhatsApp nem endereço).
// `approved` é, numa versão em revisão, o aprovado no ar que ela substitui (só no detalhe).
export interface AdminHighlight extends Highlight {
  owner: { name: string; email: string }
  approved?: Highlight
}

// Banner do carrossel da home (GET /highlights/carousel): só o que o banner mostra.
export interface HighlightBanner {
  id: string
  kind: HighlightKind
  title: string
  summary: string
  location: string
  ticket_price: string
  starts_at: string
  ends_at: string | null
  neighborhood_id: string
  neighborhood_name: string | null
  neighborhood_kind: NeighborhoodKind | null
  banner_photo: string | null
  sponsored: true
}

// Página pública do destaque (GET /highlights/:id): sem dados de quem pediu.
export interface HighlightPublic {
  id: string
  kind: HighlightKind
  title: string
  summary: string
  location: string
  ticket_price: string
  description: string
  link_url: string
  starts_at: string
  ends_at: string | null
  neighborhood_id: string
  neighborhood_name: string | null
  neighborhood_kind: NeighborhoodKind | null
  banner_photo: string | null
  photos: string[]
  sponsored: true
}
