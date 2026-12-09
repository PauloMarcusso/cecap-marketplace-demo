import type { Highlight, HighlightKind } from '../api/types'
import type { HighlightInput } from '../api/highlights'

// Valores do formulário "Divulgar no bairro". Datas e horas são as do relógio de Brasília
// (o servidor também conta o dia do evento em Brasília, que não tem horário de verão).
export interface HighlightFormValues {
  kind: HighlightKind
  title: string
  summary: string
  location: string
  ticket_price: string
  description: string
  link_url: string
  starts_at: string // aaaa-mm-ddThh:mm
  ends_at: string // aaaa-mm-ddThh:mm (opcional no evento)
  show_from: string // aaaa-mm-dd (só no evento, opcional)
}

export type HighlightFormErrors = Partial<Record<keyof HighlightFormValues | 'banner_photo' | 'accept_rules', string>>

export const LIMITS = { title: 100, summary: 140, location: 120, ticket_price: 60, description: 2000 } as const

const BRASILIA_OFFSET_MS = 3 * 60 * 60 * 1000

// "2026-12-01T20:00" (relógio de Brasília) -> instante em ISO.
export function brasiliaToISO(local: string): string {
  return new Date(`${local.length === 10 ? `${local}T00:00` : local}:00-03:00`).toISOString()
}

// Instante em ISO -> "aaaa-mm-ddThh:mm" no relógio de Brasília.
export function isoToBrasilia(iso: string | null | undefined): string {
  if (!iso) return ''
  return new Date(new Date(iso).getTime() - BRASILIA_OFFSET_MS).toISOString().slice(0, 16)
}

export function emptyHighlight(kind: HighlightKind): HighlightFormValues {
  return { kind, title: '', summary: '', location: '', ticket_price: '', description: '', link_url: '', starts_at: '', ends_at: '', show_from: '' }
}

export function toFormValues(h: Highlight): HighlightFormValues {
  return {
    kind: h.kind, title: h.title, summary: h.summary, location: h.location, ticket_price: h.ticket_price,
    description: h.description, link_url: h.link_url, starts_at: isoToBrasilia(h.starts_at),
    ends_at: isoToBrasilia(h.ends_at), show_from: isoToBrasilia(h.show_from).slice(0, 10),
  }
}

// Confere o que dá para conferir sem o servidor; a API repete as regras e vale mais.
export function validateHighlight(v: HighlightFormValues): HighlightFormErrors {
  const e: HighlightFormErrors = {}
  const event = v.kind === 'event'
  if (!v.title.trim()) e.title = 'Informe o título'
  else if ([...v.title.trim()].length > LIMITS.title) e.title = `Título: no máximo ${LIMITS.title} caracteres`
  if (!v.link_url.trim()) e.link_url = 'Informe o link do destaque'
  else if (!v.link_url.trim().startsWith('https://')) e.link_url = 'O link precisa começar com https://'
  if (!v.starts_at) e.starts_at = event ? 'Informe a data e a hora de início do evento' : 'Informe o início da divulgação'
  if (event) {
    if (!v.location.trim()) e.location = 'Informe o local do evento'
    if (v.ends_at && v.starts_at && v.ends_at < v.starts_at) e.ends_at = 'O fim do evento não pode ser antes do início'
    if (v.show_from && v.starts_at && v.show_from > v.starts_at.slice(0, 10)) e.show_from = 'A data para começar a mostrar não pode ser depois do evento'
  } else {
    if (!v.summary.trim()) e.summary = 'Informe o texto curto da divulgação'
    else if ([...v.summary.trim()].length > LIMITS.summary) e.summary = `Texto curto: no máximo ${LIMITS.summary} caracteres`
    if (!v.ends_at) e.ends_at = 'Informe o fim da divulgação'
    else if (v.starts_at && v.ends_at <= v.starts_at) e.ends_at = 'O fim da divulgação precisa ser depois do início'
  }
  return e
}

// Corpo da API: só os campos do tipo (a API ignora o resto, mas não há por que mandar).
export function toHighlightInput(v: HighlightFormValues): HighlightInput {
  const event = v.kind === 'event'
  return {
    kind: v.kind, title: v.title.trim(), summary: event ? '' : v.summary.trim(), location: event ? v.location.trim() : '',
    ticket_price: event ? v.ticket_price.trim() : '', description: v.description.trim(), link_url: v.link_url.trim(),
    starts_at: brasiliaToISO(v.starts_at),
    ends_at: v.ends_at ? brasiliaToISO(v.ends_at) : undefined,
    show_from: event && v.show_from ? brasiliaToISO(v.show_from) : undefined,
  }
}

export const STATUS_LABEL: Record<Highlight['status'], string> = {
  draft: 'Rascunho', pending: 'Aguardando aprovação', approved: 'Aprovado', rejected: 'Recusado',
  ended: 'Encerrado', removed: 'Tirado do ar',
}
