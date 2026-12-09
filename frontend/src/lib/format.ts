import type { AdminActionKind, Category, Listing, PricePeriod, Purpose, PropertyType, ListingStatus, Me, ReportReason, ResolvedReportStatus } from '../api/types'

export const CATEGORY_LABEL: Record<Category, string> = {
  sale: 'Venda', giveaway: 'Desapego', service: 'Serviço', wanted: 'Procuro', rent: 'Aluguel', property: 'Imóveis',
}

export const PURPOSE_LABEL: Record<Purpose, string> = { sale: 'Venda', rent: 'Aluguel' }

export const PROPERTY_TYPE_LABEL: Record<PropertyType, string> = {
  house: 'Casa', apartment: 'Apartamento', room: 'Quarto ou kitnet', land: 'Terreno', commercial: 'Comercial',
}

// Categoria como aparece nas listas; em Imóveis diz também finalidade e tipo: "Imóveis · Aluguel · Casa".
export function categoryText(l: Pick<Listing, 'category' | 'purpose' | 'property_type'>): string {
  if (l.category !== 'property') return CATEGORY_LABEL[l.category]
  return [CATEGORY_LABEL.property, l.purpose && PURPOSE_LABEL[l.purpose], l.property_type && PROPERTY_TYPE_LABEL[l.property_type]]
    .filter(Boolean).join(' · ')
}

// Imóvel para alugar paga por período, como a categoria Aluguel.
export function hasPeriod(l: { category: Category; purpose?: Purpose | '' }): boolean {
  return l.category === 'rent' || (l.category === 'property' && l.purpose === 'rent')
}

// Rótulo neutro de cada status, para onde várias categorias se juntam (filtros, contagens, fila
// de denúncias). O valor na API continua `sold`; só o texto muda.
export const STATUS_LABEL: Record<ListingStatus, string> = {
  active: 'Ativo', paused: 'Pausado', sold: 'Encerrado', expired: 'Expirado',
}

// Decisão D2: o encerramento diz o que aconteceu com aquela categoria.
export const CLOSE_LABEL: Record<Category, string> = {
  sale: 'Vendido', giveaway: 'Doado', rent: 'Alugado', service: 'Encerrado', wanted: 'Encerrado', property: 'Encerrado',
}

// Em Imóveis o encerramento segue a finalidade: para venda "Vendido", para aluguel "Alugado".
export function closeLabel(category: Category, purpose?: Purpose): string {
  if (category === 'property') return purpose === 'sale' ? 'Vendido' : purpose === 'rent' ? 'Alugado' : CLOSE_LABEL.property
  return CLOSE_LABEL[category]
}

// Status como aparece num anúncio de categoria conhecida: `sold` vira "Vendido", "Doado", etc.
export function statusLabel(status: ListingStatus, category: Category, purpose?: Purpose): string {
  return status === 'sold' ? closeLabel(category, purpose) : STATUS_LABEL[status]
}

// Ações do histórico do admin; as próximas histórias acrescentam as delas aqui.
export const ADMIN_ACTION_LABEL: Record<AdminActionKind, string> = {
  remove_listing: 'Remover anúncio',
  archive_reports: 'Arquivar denúncias',
  suspend_user: 'Suspender conta',
  reactivate_user: 'Reativar conta',
  promote_user: 'Promover a admin',
  demote_user: 'Rebaixar admin',
  resend_confirmation: 'Reenviar confirmação',
  resend_confirmation_failed: 'Reenvio da confirmação falhou',
  change_user_neighborhood: 'Corrigiu o bairro de uma conta',
  add_border: 'Adicionou fronteira',
  remove_border: 'Removeu fronteira',
  merge_neighborhoods: 'Juntou bairros',
  approve_highlight: 'Aprovou destaque',
  reject_highlight: 'Recusou destaque',
  remove_highlight: 'Tirou destaque do ar',
  set_highlight_price_notice: 'Mudou o aviso de preço dos destaques',
}

// Motivos de denúncia, na ordem em que o formulário os mostra.
export const REPORT_REASON_LABEL: Record<ReportReason, string> = {
  golpe: 'Golpe ou fraude',
  proibido: 'Item proibido',
  ofensivo: 'Conteúdo ofensivo',
  spam: 'Repetido ou spam',
  outro: 'Outro',
}

export const REPORT_STATUS_LABEL: Record<ResolvedReportStatus, string> = {
  procedente: 'Procedente', improcedente: 'Improcedente', apagado_pelo_dono: 'Apagado pelo dono',
}

// Data como o app mostra (dd/mm/aaaa), no fuso de quem vê.
export function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString('pt-BR')
}

// Data e hora (dd/mm/aaaa, hh:mm:ss) no horário de Brasília, o mesmo dos filtros de período do
// histórico do admin: um registro de 02:30 UTC aparece no dia anterior, como o filtro o conta.
export function formatDateTime(iso: string): string {
  return new Date(iso).toLocaleString('pt-BR', { timeZone: 'America/Sao_Paulo' })
}

// Data e hora até os minutos (sem segundos), no horário de Brasília: as datas dos destaques.
export function formatDateTimeMinutes(iso: string): string {
  return new Date(iso).toLocaleString('pt-BR', { timeZone: 'America/Sao_Paulo', day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' })
}

const count = new Intl.NumberFormat('pt-BR')

// Contagem com separador de milhar: 1500000 vira "1.500.000".
export function formatCount(n: number): string {
  return count.format(n)
}

const brl = new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' })

const PERIOD_SUFFIX: Record<PricePeriod, string> = { day: '/dia', week: '/semana', month: '/mês' }

// Aluguel leva o período depois do preço: "R$ 800,00/mês".
export function formatPrice(l: Pick<Listing, 'category' | 'purpose' | 'price' | 'period'>): string {
  if (l.category === 'giveaway') return 'Grátis'
  if (l.price == null) return ''
  const price = brl.format(l.price)
  return hasPeriod(l) && l.period ? price + PERIOD_SUFFIX[l.period] : price
}

// Nome do bairro (do anúncio ou da conta) como o app mostra: o bairro "cidade toda" vira
// "Cunha (cidade toda)". Aceita os campos null do /me de quem não tem bairro ligado.
export function neighborhoodLabel(l: Pick<Me, 'neighborhood_name' | 'neighborhood_kind'>): string | undefined {
  if (!l.neighborhood_name) return undefined
  return l.neighborhood_kind === 'cidade' ? `${l.neighborhood_name} (cidade toda)` : l.neighborhood_name
}

const brtDay = new Intl.DateTimeFormat('en-CA', { timeZone: 'America/Sao_Paulo', year: 'numeric', month: '2-digit', day: '2-digit' })

// Dia de calendário em Brasília como número de dias desde 1970 (evita o salto do horário e das 24 h).
function brtDayNumber(d: Date): number {
  const [y, m, day] = brtDay.format(d).split('-').map(Number)
  return Math.round(Date.UTC(y, m - 1, day) / 86_400_000)
}

// Ano, mês e dia do calendário de Brasília.
function brtYMD(d: Date): [number, number, number] {
  const [y, m, day] = brtDay.format(d).split('-').map(Number)
  return [y, m, day]
}

// Frase de quando o anúncio foi publicado: "Publicado hoje", "Publicado ontem", "Publicado há 3 dias",
// "Publicado há 2 meses" e, a partir de 12 meses completos, "Publicado em dd/mm/aaaa". Dias e meses são
// de calendário em Brasília: o mês fecha quando o dia do mês da publicação chega de novo.
export function formatPublished(iso: string, now: Date = new Date()): string {
  const created = new Date(iso)
  const days = brtDayNumber(now) - brtDayNumber(created)
  if (days <= 0) return 'Publicado hoje'
  if (days === 1) return 'Publicado ontem'
  const [cy, cm, cd] = brtYMD(created)
  const [ny, nm, nd] = brtYMD(now)
  const months = (ny * 12 + nm) - (cy * 12 + cm) - (nd < cd ? 1 : 0)
  if (months < 1) return `Publicado há ${days} dias`
  if (months >= 12) return `Publicado em ${created.toLocaleDateString('pt-BR', { timeZone: 'America/Sao_Paulo' })}`
  return months === 1 ? 'Publicado há 1 mês' : `Publicado há ${months} meses`
}

// CEP para mostrar: "07190050" → "07190-050". Valor fora de 8 dígitos aparece como foi gravado.
export function formatCep(text: string): string {
  const d = text.replace(/\D/g, '')
  return d.length === 8 ? `${d.slice(0, 5)}-${d.slice(5)}` : text
}

const MESES = ['jan', 'fev', 'mar', 'abr', 'mai', 'jun', 'jul', 'ago', 'set', 'out', 'nov', 'dez']

// "2026-11" -> "nov/2026". Montado pelo texto, sem Date, para o fuso não mudar o mês.
export function formatMemberSince(ym: string): string {
  const m = /^(\d{4})-(\d{2})$/.exec(ym)
  const mes = m ? MESES[Number(m[2]) - 1] : undefined
  return m && mes ? `${mes}/${m[1]}` : ''
}
