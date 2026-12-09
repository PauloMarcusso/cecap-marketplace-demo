import { useCallback, useEffect, useRef, useState } from 'react'
import { listingsApi } from '../api/listings'
import type { MadeReport, ReceivedReport } from '../api/types'
import { REPORT_REASON_LABEL, REPORT_STATUS_LABEL, formatDate } from '../lib/format'
import { buttonClass, buttonDisabled, focusRing } from '../lib/ui'
import Badge, { type BadgeTone } from './Badge'
import Skeleton from './Skeleton'

type Kind = 'feitas' | 'recebidas'

const KINDS: { id: Kind; label: string; empty: string }[] = [
  { id: 'feitas', label: 'Que fiz', empty: 'Você ainda não fez denúncias.' },
  { id: 'recebidas', label: 'Que recebi', empty: 'Nenhuma denúncia procedente sobre seus anúncios.' },
]

const STATUS_TONE: Record<MadeReport['status'], BadgeTone> = {
  open: 'warning', procedente: 'success', improcedente: 'neutral', apagado_pelo_dono: 'neutral',
}

const statusLabel = (s: MadeReport['status']) => (s === 'open' ? 'Aberta' : REPORT_STATUS_LABEL[s])

type Item = MadeReport | ReceivedReport

// Denúncias do painel: as que a pessoa fez (com status) e as procedentes sobre os anúncios dela.
// A lista de recebidas não identifica quem denunciou: a API não manda e a tela não mostra.
export default function MyReports() {
  const [kind, setKind] = useState<Kind>('feitas')
  const [items, setItems] = useState<Item[] | null>(null)
  const [page, setPage] = useState(1)
  const [hasMore, setHasMore] = useState(false)
  const [error, setError] = useState(false)
  const [loadingMore, setLoadingMore] = useState(false)
  const [moreError, setMoreError] = useState(false)
  const kindNow = useRef<Kind>('feitas') // a resposta de "Carregar mais" só vale se a lista ainda é a que a pediu

  const load = useCallback(async (k: Kind, p: number) => {
    const res = await (k === 'feitas' ? listingsApi.reportsMade(p) : listingsApi.reportsReceived(p))
    return res
  }, [])

  useEffect(() => {
    let cancelled = false
    load(kind, 1).then(r => {
      if (cancelled) return
      setItems(r.items); setHasMore(r.has_more)
    }).catch(() => { if (!cancelled) setError(true) })
    return () => { cancelled = true }
  }, [kind, load])

  // Trocar de lista zera a tela antes de a nova chegar.
  const choose = (k: Kind) => {
    if (k === kind) return
    kindNow.current = k
    setItems(null); setError(false); setMoreError(false); setLoadingMore(false); setPage(1); setHasMore(false); setKind(k)
  }

  const more = async () => {
    const asked = kind
    setLoadingMore(true); setMoreError(false)
    try {
      const r = await load(asked, page + 1)
      if (kindNow.current !== asked) return
      setItems(prev => [...(prev ?? []), ...r.items]); setHasMore(r.has_more); setPage(page + 1)
    } catch {
      if (kindNow.current === asked) setMoreError(true)
    } finally {
      if (kindNow.current === asked) setLoadingMore(false)
    }
  }

  const current = KINDS.find(k => k.id === kind)!
  return (
    <div>
      <div className="flex flex-wrap gap-2 mb-4">
        {KINDS.map(k => (
          <button key={k.id} type="button" aria-pressed={kind === k.id} onClick={() => choose(k.id)}
            className={`min-h-10 rounded-full border px-4 text-sm font-medium transition duration-fast ${focusRing} ${kind === k.id ? 'bg-primary text-white border-primary shadow-sm' : 'bg-surface border-line text-ink hover:border-line-strong hover:bg-neutral-50'}`}>
            {k.label}
          </button>
        ))}
      </div>
      {kind === 'recebidas' && (
        <p className="text-sm text-ink-muted mb-3">Aqui aparecem só as denúncias que a administração julgou procedentes. Quem denunciou não é mostrado.</p>
      )}
      {error ? (
        <p role="alert" className="mx-auto max-w-md rounded-card border border-line bg-surface px-6 py-8 text-center text-ink">Não foi possível carregar as denúncias.</p>
      ) : !items ? (
        <div role="status" aria-label="Carregando denúncias" className="space-y-3">
          {[0, 1].map(i => <Skeleton key={i} className="h-20 w-full" />)}
        </div>
      ) : items.length === 0 ? (
        <p className="mx-auto max-w-md rounded-card border border-line bg-surface px-6 py-8 text-center text-ink">{current.empty}</p>
      ) : (
        <ul className="space-y-3">
          {items.map(r => (
            <li key={r.id} className="bg-surface rounded-card border border-line shadow-sm p-4 space-y-1">
              <div className="flex items-start justify-between gap-2">
                <p className="font-semibold text-ink break-words min-w-0">{r.listing_title}</p>
                {'status' in r
                  ? <Badge tone={STATUS_TONE[r.status]} className="shrink-0">{statusLabel(r.status)}</Badge>
                  : <Badge tone="success" className="shrink-0">{REPORT_STATUS_LABEL[r.result]}</Badge>}
              </div>
              <p className="text-sm text-ink">Motivo: {REPORT_REASON_LABEL[r.reason]}</p>
              {'details' in r && r.details && <p className="text-sm text-ink-muted break-words">Detalhes: {r.details}</p>}
              <p className="text-sm text-ink-muted">
                {'status' in r ? 'Denunciado em' : 'Denúncia de'} {formatDate(r.created_at)}
                {r.resolved_at && ` · resultado em ${formatDate(r.resolved_at)}`}
              </p>
            </li>
          ))}
        </ul>
      )}
      {moreError && <p role="alert" className="text-center text-sm text-danger mt-3">Não foi possível carregar mais denúncias.</p>}
      {hasMore && !error && (
        <button type="button" onClick={more} disabled={loadingMore}
          className={`${buttonClass('secondary')} ${buttonDisabled} mt-4 w-full sm:mx-auto sm:flex sm:w-auto sm:px-8`}>
          {loadingMore ? 'Carregando mais...' : 'Carregar mais'}
        </button>
      )}
    </div>
  )
}
