import { isAxiosError } from 'axios'
import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { adminApi } from '../../api/admin'
import { highlightsApi } from '../../api/highlights'
import type { AdminHighlight, Highlight, HighlightPriceNotice } from '../../api/types'
import { apiErrorMessage } from '../../lib/apiError'
import { formatDateTimeMinutes, neighborhoodLabel } from '../../lib/format'
import { inputClass, surfaceClass } from '../../lib/ui'
import { usePendingHighlightsStore } from '../../store/pendingHighlightsStore'
import Badge from '../Badge'
import Button from '../Button'
import ConfirmDialog from '../ConfirmDialog'
import AdminList from './AdminList'
import { AdminActions } from './AdminActions'
import ReasonAction from './ReasonAction'
import { usePagedList } from './usePagedList'

const MAX_NOTICE = 300

const MODES: { value: HighlightPriceNotice['mode']; label: string }[] = [
  { value: 'free', label: 'Gratuito por enquanto' },
  { value: 'negotiable', label: 'Valor a combinar comigo' },
]

type Section = 'pedidos' | 'no-ar' | 'aviso'

const SECTIONS: { id: Section; label: string }[] = [
  { id: 'pedidos', label: 'Pedidos para aprovar' },
  { id: 'no-ar', label: 'Destaques no ar' },
  { id: 'aviso', label: 'Aviso de preço' },
]

// Aba Destaques do painel, em três partes, uma por vez: os pedidos que esperam decisão, os
// destaques no ar (de onde o admin tira um do ar) e o aviso de preço do formulário. A parte
// fica no endereço (`?secao=`), como a aba, para recarregar e voltar manterem a escolha.
export default function HighlightAdmin() {
  const [searchParams, setSearchParams] = useSearchParams()
  const active = SECTIONS.find(s => s.id === searchParams.get('secao'))?.id ?? 'pedidos'
  const select = (id: Section) => {
    const next = new URLSearchParams(searchParams)
    next.set('secao', id)
    setSearchParams(next)
  }
  const pending = usePendingHighlightsStore(st => st.pending) ?? 0
  return (
    <div className="space-y-6">
      <div role="group" aria-label="Partes de Destaques" className="flex flex-wrap gap-2">
        {SECTIONS.map(s => (
          <Button key={s.id} variant={active === s.id ? 'primary' : 'secondary'} aria-pressed={active === s.id}
            onClick={() => select(s.id)}>
            {s.label}
            {s.id === 'pedidos' && pending > 0 && (
              <span className="min-w-[1.25rem] rounded-full bg-danger px-1.5 text-center text-xs font-semibold text-white tabular-nums">
                {pending} <span className="sr-only">{pending === 1 ? 'pedido aguardando' : 'pedidos aguardando'}</span>
              </span>
            )}
          </Button>
        ))}
      </div>
      {active === 'pedidos' && <HighlightQueue />}
      {active === 'no-ar' && <HighlightLive />}
      {active === 'aviso' && <PriceNoticeEditor />}
    </div>
  )
}

function PriceNoticeEditor() {
  const [mode, setMode] = useState<HighlightPriceNotice['mode']>('free')
  const [text, setText] = useState('')
  const [loaded, setLoaded] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)

  useEffect(() => {
    let cancelled = false
    highlightsApi.priceNotice()
      .then(n => { if (!cancelled) { setMode(n.mode); setText(n.text); setLoaded(true) } })
      .catch(() => { if (!cancelled) { setError('Não foi possível carregar o aviso de preço.'); setLoaded(true) } })
    return () => { cancelled = true }
  }, [])

  const trimmed = text.trim()
  const invalid = trimmed === '' || [...trimmed].length > MAX_NOTICE

  const save = async () => {
    setError('')
    setSaved(false)
    setBusy(true)
    try {
      const n = await adminApi.setHighlightPriceNotice({ mode, text: trimmed })
      setMode(n.mode)
      setText(n.text)
      setSaved(true)
    } catch (err) {
      setError(apiErrorMessage(err, 'Não foi possível salvar o aviso de preço.'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="aviso-preco-titulo" className={`${surfaceClass} space-y-3 p-4 sm:p-5`}>
      <div>
        <h2 id="aviso-preco-titulo" className="text-lg font-semibold text-ink">Aviso de preço</h2>
        <p className="text-sm text-ink-muted">Aparece no formulário "Divulgar no bairro". A mudança vale na hora, sem deploy.</p>
      </div>
      <fieldset className="space-y-1" disabled={!loaded}>
        <legend className="text-sm font-medium text-ink">Modo</legend>
        {MODES.map(m => (
          <label key={m.value} className="flex min-h-9 items-center gap-2 text-sm text-ink">
            <input type="radio" name="aviso-modo" value={m.value} checked={mode === m.value}
              onChange={() => { setMode(m.value); setSaved(false) }} />
            {m.label}
          </label>
        ))}
      </fieldset>
      <label className="block">
        <span className="text-sm font-medium text-ink">Texto do aviso</span>
        <textarea value={text} rows={3} maxLength={MAX_NOTICE} disabled={!loaded}
          onChange={e => { setText(e.target.value); setSaved(false) }} className={inputClass} />
      </label>
      <p className="-mt-2 text-xs text-ink-muted">{[...text].length}/{MAX_NOTICE}</p>
      {error && <p role="alert" className="text-sm text-danger">{error}</p>}
      {saved && <p role="status" className="text-sm text-success">Aviso salvo. O formulário já mostra o novo texto.</p>}
      <Button disabled={!loaded || invalid} loading={busy} onClick={() => void save()}>Salvar aviso</Button>
    </section>
  )
}

// Aprovado com início no futuro ainda não está no ar: só entra quando chegar a hora.
const isFuture = (iso: string | null) => !!iso && new Date(iso).getTime() > Date.now()

// Quando o destaque pedido entra no ar se for aprovado agora (mesma regra do servidor, livePeriod):
// a divulgação, no início pedido; o evento, no "mostrar a partir de" (sem ele, na aprovação).
function approvalEntry(h: Highlight): string {
  const from = h.kind === 'promo' ? h.starts_at : h.show_from
  return isFuture(from) ? `Entra no ar em ${formatDateTimeMinutes(from!)}` : 'Entra no ar ao aprovar'
}

const kindLabel = (h: Highlight) => (h.kind === 'event' ? 'Evento' : 'Divulgação')

// Período que a pessoa pediu, na linguagem do tipo.
function period(h: Highlight): string {
  const from = formatDateTimeMinutes(h.starts_at)
  if (h.kind === 'promo') return `De ${from} até ${h.ends_at ? formatDateTimeMinutes(h.ends_at) : '—'}`
  return h.ends_at ? `De ${from} até ${formatDateTimeMinutes(h.ends_at)}` : from
}

// O link só vira link clicável se for https (o servidor já exige): o admin o vê inteiro e o abre
// em outra aba antes de aprovar.
function LinkLine({ url }: { url: string }) {
  return (
    <p className="text-sm text-ink [overflow-wrap:anywhere]">
      Link: {/^https:\/\//i.test(url)
        ? <a href={url} target="_blank" rel="noopener noreferrer" className="text-primary underline">{url}</a>
        : <span>{url}</span>}
    </p>
  )
}

function HighlightFacts({ h }: { h: Highlight }) {
  const place = neighborhoodLabel({ neighborhood_name: h.neighborhood_name, neighborhood_kind: h.neighborhood_kind })
  return (
    <div className="space-y-1 text-sm text-ink">
      <p className="text-ink-muted">{[kindLabel(h), place].filter(Boolean).join(' · ')}</p>
      <p>Período pedido: {period(h)}</p>
      {h.kind === 'event' && h.show_from && <p>Mostrar a partir de: {formatDateTimeMinutes(h.show_from)}</p>}
      {h.location && <p>Local: {h.location}</p>}
      {h.ticket_price && <p>Ingresso: {h.ticket_price}</p>}
      {h.summary && <p>Texto curto: {h.summary}</p>}
      {h.description && <p className="whitespace-pre-line [overflow-wrap:anywhere]">{h.description}</p>}
      <LinkLine url={h.link_url} />
    </div>
  )
}

function Pictures({ h }: { h: Highlight }) {
  const all = [h.banner_photo, ...h.photos].filter((u): u is string => !!u)
  if (all.length === 0) return null
  return (
    <ul className="flex flex-wrap gap-2" aria-label="Fotos do pedido">
      {all.map((u, i) => (
        <li key={u}>
          <img src={u} alt={i === 0 && h.banner_photo ? 'Foto de fundo do banner' : `Foto ${i}`} loading="lazy"
            className="h-20 w-auto max-w-[10rem] rounded-control border border-line object-cover" />
        </li>
      ))}
    </ul>
  )
}

type ConfirmAction = 'approve' | 'reject' | 'remove'

const CONFIRM_TEXT: Record<ConfirmAction, { title: string; message: string; label: string; danger: boolean }> = {
  approve: { title: 'Aprovar destaque', message: 'Tem certeza que deseja aprovar o destaque?', label: 'Aprovar', danger: false },
  reject: { title: 'Recusar destaque', message: 'Tem certeza que deseja recusar o destaque?', label: 'Recusar', danger: true },
  remove: { title: 'Tirar destaque do ar', message: 'Tem certeza que deseja tirar o destaque do ar?', label: 'Tirar do ar', danger: true },
}

// Confirmação antes de aprovar, recusar ou tirar do ar: mostra o destaque e, se houver, o motivo digitado.
function HighlightConfirm({ action, h, reason, onConfirm, onCancel }: {
  action: ConfirmAction
  h: Highlight
  reason?: string
  onConfirm: () => void
  onCancel: () => void
}) {
  const t = CONFIRM_TEXT[action]
  const place = neighborhoodLabel({ neighborhood_name: h.neighborhood_name, neighborhood_kind: h.neighborhood_kind })
  return (
    <ConfirmDialog title={t.title} message={t.message} confirmLabel={t.label} danger={t.danger}
      onConfirm={onConfirm} onCancel={onCancel}>
      <dl className="space-y-1 rounded-control bg-neutral-100 p-3 text-sm text-ink [overflow-wrap:anywhere]">
        <div><dt className="inline font-medium">Título: </dt><dd className="inline">{h.title}</dd></div>
        <div><dt className="inline font-medium">Tipo: </dt><dd className="inline">{kindLabel(h)}</dd></div>
        {place && <div><dt className="inline font-medium">Bairro: </dt><dd className="inline">{place}</dd></div>}
        <div><dt className="inline font-medium">{h.live_from && h.live_until
          ? (isFuture(h.live_from) ? 'Entra no ar: ' : 'No ar: ') : 'Período: '}</dt>
          <dd className="inline">{h.live_from && h.live_until
            ? (isFuture(h.live_from)
              ? `em ${formatDateTimeMinutes(h.live_from)}, até ${formatDateTimeMinutes(h.live_until)}`
              : `de ${formatDateTimeMinutes(h.live_from)} até ${formatDateTimeMinutes(h.live_until)}`)
            : period(h)}</dd></div>
        {action === 'approve' && <div><dt className="inline font-medium">Quando: </dt><dd className="inline">{approvalEntry(h)}</dd></div>}
        {reason !== undefined && <div><dt className="inline font-medium">Motivo: </dt><dd className="inline">{reason}</dd></div>}
      </dl>
    </ConfirmDialog>
  )
}

function HighlightQueue() {
  // A fila vem inteira, sem páginas: o formato de página só reaproveita a recarga da lista.
  const list = usePagedList<AdminHighlight>(() => adminApi.highlightQueue().then(items => ({ items, has_more: false })), 'fila')
  const [open, setOpen] = useState<string | null>(null)
  const refreshPending = usePendingHighlightsStore(st => st.refresh)
  // O contador da aba acompanha a fila a cada carga e a cada decisão.
  useEffect(() => { void refreshPending() }, [list.items, refreshPending])

  return (
    <section aria-labelledby="fila-destaques-titulo" className="space-y-3">
      <div>
        <h2 id="fila-destaques-titulo" className="text-lg font-semibold text-ink">Pedidos aguardando aprovação</h2>
        <p className="text-sm text-ink-muted">Os mais antigos primeiro. Confira o conteúdo e o link antes de aprovar.</p>
      </div>
      <AdminList list={list} empty="Nenhum destaque aguardando aprovação."
        loadingLabel="Carregando destaques" errorFallback="Não foi possível carregar os destaques.">
        <ul className="space-y-3">
          {list.items.map(h => (
            <li key={h.id}>
              <QueueItem item={h} expanded={open === h.id}
                onToggle={() => setOpen(o => (o === h.id ? null : h.id))}
                onDone={async () => { setOpen(null); await list.reload().catch(() => list.removeWhere(i => i.id === h.id)) }}
                onReload={async () => { await list.reload().catch(() => undefined) }} />
            </li>
          ))}
        </ul>
      </AdminList>
    </section>
  )
}

// Em que momento do período o aprovado está: no carrossel agora, agendado ou com o período já
// acabado (o job de hora em hora ainda vai encerrá-lo). Mesma regra do servidor: live_from <= agora < live_until.
type LiveStage = 'now' | 'scheduled' | 'over'

function liveStage(h: AdminHighlight, now: number): LiveStage {
  if (h.live_from && new Date(h.live_from).getTime() > now) return 'scheduled'
  if (h.live_until && new Date(h.live_until).getTime() <= now) return 'over'
  return 'now'
}

// Quanto falta, em palavras curtas: "em 3 h", "em 1 dia", "em 12 dias".
function untilText(iso: string, now: number): string {
  const ms = new Date(iso).getTime() - now
  if (ms <= 0) return 'agora'
  const hours = Math.ceil(ms / 3_600_000)
  if (hours < 24) return `em ${hours} h`
  const days = Math.floor(ms / 86_400_000)
  return `em ${days} ${days === 1 ? 'dia' : 'dias'}`
}

const byTime = (key: 'live_from' | 'live_until') => (a: AdminHighlight, b: AdminHighlight) =>
  new Date(a[key] ?? 0).getTime() - new Date(b[key] ?? 0).getTime()

const GROUPS: { stage: LiveStage; title: string; hint: string; empty?: string }[] = [
  { stage: 'now', title: 'No carrossel agora', hint: 'Aparecem na home do bairro e dos vizinhos. Os que saem primeiro vêm antes.', empty: 'Nenhum destaque no carrossel agora.' },
  { stage: 'scheduled', title: 'Agendados', hint: 'Aprovados que ainda vão entrar. Os que entram primeiro vêm antes.', empty: 'Nenhum destaque agendado.' },
  { stage: 'over', title: 'Período terminado', hint: 'Já não aparecem no carrossel e serão encerrados na próxima verificação (de hora em hora).' },
]

function HighlightLive() {
  const list = usePagedList<AdminHighlight>(() => adminApi.highlightLive().then(items => ({ items, has_more: false })), 'no ar')
  // A hora de referência é a de quando a seção abriu: trocar de seção e voltar atualiza.
  const [now] = useState(Date.now)
  const groups = GROUPS.map(g => ({
    ...g,
    items: list.items.filter(h => liveStage(h, now) === g.stage)
      .sort(byTime(g.stage === 'scheduled' ? 'live_from' : 'live_until')),
  }))
  return (
    <section aria-labelledby="no-ar-titulo" className="space-y-3">
      <div>
        <h2 id="no-ar-titulo" className="text-lg font-semibold text-ink">Destaques no ar</h2>
        <p className="text-sm text-ink-muted">Separados entre o que está no carrossel agora e o que já foi aprovado para entrar depois. Tirar do ar é definitivo e exige motivo.</p>
      </div>
      <AdminList list={list} empty="Nenhum destaque no ar."
        loadingLabel="Carregando destaques no ar" errorFallback="Não foi possível carregar os destaques no ar.">
        <div className="space-y-6">
          {groups.filter(g => g.items.length > 0 || g.empty).map(g => (
            <section key={g.stage} aria-labelledby={`no-ar-${g.stage}`} className="space-y-3">
              <div>
                <h3 id={`no-ar-${g.stage}`} className="flex items-center gap-2 text-base font-semibold text-ink">
                  {g.title}
                  <span aria-hidden="true" className="rounded-full bg-neutral-100 px-2 py-0.5 text-xs font-medium text-ink-muted">{g.items.length}</span>
                  <span className="sr-only">{`, ${g.items.length} ${g.items.length === 1 ? 'destaque' : 'destaques'}`}</span>
                </h3>
                <p className="text-sm text-ink-muted">{g.hint}</p>
              </div>
              {g.items.length === 0
                ? <p className="text-sm text-ink-muted">{g.empty}</p>
                : (
                  <ul className="space-y-3">
                    {g.items.map(h => (
                      <li key={h.id}>
                        <LiveItem item={h} stage={g.stage} now={now}
                          onDone={async () => { await list.reload().catch(() => list.removeWhere(i => i.id === h.id)) }} />
                      </li>
                    ))}
                  </ul>
                )}
            </section>
          ))}
        </div>
      </AdminList>
    </section>
  )
}

// As datas do período em destaque: a que importa agora (quando sai ou quando entra) vem grande.
function LiveDates({ item, stage, now }: { item: AdminHighlight; stage: LiveStage; now: number }) {
  if (!item.live_from || !item.live_until) return null
  const main = stage === 'scheduled'
    ? { label: 'Entra no ar', iso: item.live_from, tone: 'border-warning-line bg-warning-light text-warning' }
    : stage === 'now'
      ? { label: 'Sai do ar', iso: item.live_until, tone: 'border-success/25 bg-success-light text-success' }
      : { label: 'Período terminou', iso: item.live_until, tone: 'border-line bg-neutral-100 text-ink-muted' }
  const other = stage === 'scheduled'
    ? { label: 'Fica até', iso: item.live_until }
    : { label: 'No ar desde', iso: item.live_from }
  return (
    <dl className="grid gap-2 sm:grid-cols-2">
      <div className={`rounded-control border p-3 ${main.tone}`}>
        <dt className="text-xs font-medium uppercase tracking-wide">{main.label}</dt>
        <dd className="text-lg font-semibold">{formatDateTimeMinutes(main.iso)}</dd>
        {stage !== 'over' && <dd className="text-sm">{untilText(main.iso, now)}</dd>}
      </div>
      <div className="rounded-control border border-line p-3 text-ink">
        <dt className="text-xs font-medium uppercase tracking-wide text-ink-muted">{other.label}</dt>
        <dd className="text-lg font-semibold">{formatDateTimeMinutes(other.iso)}</dd>
      </div>
    </dl>
  )
}

// A data que importa numa linha, para o cartão recolhido: "Sai do ar em 28/11/2026, 00:00 · em 1 dia".
function dateSummary(item: AdminHighlight, stage: LiveStage, now: number): string {
  if (!item.live_from || !item.live_until) return ''
  if (stage === 'scheduled') return `Entra no ar em ${formatDateTimeMinutes(item.live_from)} · ${untilText(item.live_from, now)}`
  if (stage === 'now') return `Sai do ar em ${formatDateTimeMinutes(item.live_until)} · ${untilText(item.live_until, now)}`
  return `Período terminou em ${formatDateTimeMinutes(item.live_until)}`
}

const STAGE_BADGE: Record<LiveStage, { tone: 'success' | 'warning' | 'neutral'; text: string }> = {
  now: { tone: 'success', text: 'No carrossel' },
  scheduled: { tone: 'warning', text: 'Agendado' },
  over: { tone: 'neutral', text: 'Período terminado' },
}

function LiveItem({ item, stage, now, onDone }: { item: AdminHighlight; stage: LiveStage; now: number; onDone: () => Promise<void> }) {
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [confirming, setConfirming] = useState<string | null>(null)
  const [open, setOpen] = useState(false)

  const remove = async (text: string) => {
    setError('')
    setBusy(true)
    try {
      await adminApi.removeHighlight(item.id, text)
      setReason('')
      await onDone()
    } catch (err) {
      setError(apiErrorMessage(err, 'Não foi possível tirar o destaque do ar.'))
      if (isAxiosError(err) && err.response?.status === 409) await onDone() // já saiu do ar: a lista se corrige
    }
    setBusy(false)
  }

  const place = neighborhoodLabel({ neighborhood_name: item.neighborhood_name, neighborhood_kind: item.neighborhood_kind })
  const bodyId = `destaque-no-ar-${item.id}`
  return (
    <article className={`${surfaceClass} p-4 sm:p-5`}>
      {/* Recolhido por padrão: o cabeçalho já diz o título, o estado e a data que importa. */}
      <button type="button" aria-expanded={open} aria-controls={bodyId} onClick={() => setOpen(o => !o)}
        className="flex w-full items-start justify-between gap-3 text-left">
        <span className="min-w-0 space-y-1">
          <span className="block font-semibold text-ink [overflow-wrap:anywhere]">{item.title}</span>
          <span className="block text-sm text-ink-muted">{dateSummary(item, stage, now)}</span>
        </span>
        <span className="flex shrink-0 flex-wrap items-center justify-end gap-1">
          <Badge tone={STAGE_BADGE[stage].tone}>{STAGE_BADGE[stage].text}</Badge>
          {item.revision?.status === 'pending' && <Badge tone="primary">Nova versão aguardando</Badge>}
          <svg aria-hidden="true" viewBox="0 0 20 20" fill="currentColor"
            className={`h-5 w-5 text-ink-muted transition-transform ${open ? 'rotate-180' : ''}`}>
            <path fillRule="evenodd" d="M5.23 7.21a.75.75 0 0 1 1.06.02L10 11.17l3.71-3.94a.75.75 0 1 1 1.08 1.04l-4.25 4.5a.75.75 0 0 1-1.08 0l-4.25-4.5a.75.75 0 0 1 .02-1.06Z" clipRule="evenodd" />
          </svg>
        </span>
      </button>
      {open && (
        <div id={bodyId} className="mt-3 space-y-3">
          <LiveDates item={item} stage={stage} now={now} />
          <div className="space-y-0.5 text-sm text-ink-muted">
            <p>{[kindLabel(item), place].filter(Boolean).join(' · ')}</p>
            <p>Pedido por {item.owner.name || 'conta sem nome'}{item.owner.email ? ` (${item.owner.email})` : ''}</p>
          </div>
          <LinkLine url={item.link_url} />
          <AdminActions label={`Tirar do ar "${item.title}"`}>
            <ReasonAction label="Motivo para tirar do ar" action="Tirar do ar" value={reason} onChange={setReason}
              busy={busy} required danger onSubmit={setConfirming} />
          </AdminActions>
          {confirming !== null && (
            <HighlightConfirm action="remove" h={item} reason={confirming}
              onCancel={() => setConfirming(null)}
              onConfirm={() => { const text = confirming; setConfirming(null); void remove(text) }} />
          )}
        </div>
      )}
      {error && <p role="alert" className="mt-3 text-sm text-danger">{error}</p>}
    </article>
  )
}

function QueueItem({ item, expanded, onToggle, onDone, onReload }: {
  item: AdminHighlight
  expanded: boolean
  onToggle: () => void
  onDone: () => Promise<void>
  onReload: () => Promise<void>
}) {
  const [detail, setDetail] = useState<AdminHighlight | null>(null)
  const [loadError, setLoadError] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [rejectReason, setRejectReason] = useState('')
  const [removeReason, setRemoveReason] = useState('')
  const [confirm, setConfirm] = useState<{ action: ConfirmAction; reason?: string } | null>(null)
  const isRevision = item.revision_of !== null

  // Ao abrir, busca o pedido de novo: aprovar e recusar valem para a versão que o admin viu.
  useEffect(() => {
    if (!expanded) return
    let cancelled = false
    setDetail(null)
    setLoadError('')
    adminApi.highlight(item.id)
      .then(d => { if (!cancelled) setDetail(d) })
      .catch(err => { if (!cancelled) setLoadError(apiErrorMessage(err, 'Não foi possível abrir o pedido.')) })
    return () => { cancelled = true }
  }, [expanded, item.id])

  const act = async (call: () => Promise<void>, failure: string) => {
    setError('')
    setBusy(true)
    try {
      await call()
      await onDone()
    } catch (err) {
      setError(apiErrorMessage(err, failure))
      if (isAxiosError(err) && err.response?.status === 404) {
        // Já não existe (outro admin agiu ou quem pediu apagou): sai da fila.
        await onReload()
        onToggle()
      } else if (isAxiosError(err) && err.response?.status === 409) {
        // Sem vaga ou o pedido mudou: o conteúdo na tela é reaberto, para o admin decidir sobre o que vale.
        void onReload()
        adminApi.highlight(item.id).then(setDetail).catch(() => undefined)
      }
    }
    setBusy(false)
  }

  const live = detail?.approved
  return (
    <article className={`${surfaceClass} space-y-3 p-4 sm:p-5`}>
      <div className="flex flex-wrap items-start justify-between gap-2">
        <p className="font-semibold text-ink [overflow-wrap:anywhere]">{item.title}</p>
        <Badge tone={isRevision ? 'primary' : 'warning'}>{isRevision ? 'Nova versão de um aprovado' : 'Novo pedido'}</Badge>
      </div>
      <div className="space-y-0.5 text-sm text-ink-muted">
        <p>Pedido por {item.owner.name || 'conta sem nome'}{item.owner.email ? ` (${item.owner.email})` : ''}</p>
        <p>{[kindLabel(item), neighborhoodLabel({ neighborhood_name: item.neighborhood_name, neighborhood_kind: item.neighborhood_kind })].filter(Boolean).join(' · ')}</p>
        <p>Período pedido: {period(item)}</p>
        {item.submitted_at && <p>Enviado em {formatDateTimeMinutes(item.submitted_at)}</p>}
      </div>
      <LinkLine url={item.link_url} />
      <Button variant="secondary" aria-expanded={expanded} aria-label={`${expanded ? 'Fechar' : 'Conferir'} o pedido "${item.title}"`}
        onClick={onToggle}>{expanded ? 'Fechar' : 'Conferir e decidir'}</Button>

      {expanded && (
        <div className="space-y-4 border-t border-line pt-4">
          {loadError && <p role="alert" className="text-sm text-danger">{loadError}</p>}
          {!loadError && !detail && <p role="status" className="text-sm text-ink-muted">Abrindo o pedido…</p>}
          {detail && (
            <>
              <HighlightFacts h={detail} />
              <Pictures h={detail} />
              {live && (
                <div className="space-y-2 rounded-control bg-neutral-100 p-3">
                  <p className="text-sm font-medium text-ink">Versão no ar agora: {live.title}</p>
                  <HighlightFacts h={live} />
                  <Pictures h={live} />
                  <AdminActions label={`Tirar do ar "${live.title}"`}>
                    <ReasonAction label="Motivo para tirar do ar" action="Tirar do ar" value={removeReason}
                      onChange={setRemoveReason} busy={busy} required danger
                      onSubmit={reason => setConfirm({ action: 'remove', reason })} />
                  </AdminActions>
                </div>
              )}
              <div className="space-y-2">
                <label className="block">
                  <span className="text-sm font-medium text-ink">Motivo da recusa</span>
                  <input value={rejectReason} onChange={e => setRejectReason(e.target.value)} className={inputClass} />
                </label>
                <AdminActions label={`Decidir sobre "${detail.title}"`}>
                  <Button disabled={busy} onClick={() => setConfirm({ action: 'approve' })}>Aprovar</Button>
                  <Button variant="danger" disabled={busy || rejectReason.trim() === ''}
                    onClick={() => setConfirm({ action: 'reject', reason: rejectReason.trim() })}>Recusar</Button>
                </AdminActions>
              </div>
            </>
          )}
        </div>
      )}
      {error && <p role="alert" className="text-sm text-danger">{error}</p>}
      {confirm && detail && (
        <HighlightConfirm action={confirm.action} h={confirm.action === 'remove' && live ? live : detail} reason={confirm.reason}
          onCancel={() => setConfirm(null)}
          onConfirm={() => {
            const c = confirm
            setConfirm(null)
            if (c.action === 'approve') void act(() => adminApi.approveHighlight(detail.id, detail.updated_at), 'Não foi possível aprovar o destaque.')
            else if (c.action === 'reject') void act(() => adminApi.rejectHighlight(detail.id, detail.updated_at, c.reason ?? ''), 'Não foi possível recusar o destaque.')
            else if (live) void act(() => adminApi.removeHighlight(live.id, c.reason ?? ''), 'Não foi possível tirar o destaque do ar.')
          }} />
      )}
    </article>
  )
}
