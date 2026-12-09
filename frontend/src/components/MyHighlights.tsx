import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { highlightsApi } from '../api/highlights'
import type { Highlight } from '../api/types'
import { apiErrorMessage } from '../lib/apiError'
import { formatDateTimeMinutes, neighborhoodLabel } from '../lib/format'
import { STATUS_LABEL } from '../lib/highlightForm'
import { canPublish, publishRefusal } from '../lib/publish'
import { buttonClass } from '../lib/ui'
import { useAuthStore } from '../store/authStore'
import Badge, { type BadgeTone } from './Badge'
import Button from './Button'
import ConfirmDialog from './ConfirmDialog'
import Skeleton from './Skeleton'

const TONE: Record<Highlight['status'], BadgeTone> = {
  draft: 'neutral', pending: 'warning', approved: 'success', rejected: 'danger', ended: 'neutral', removed: 'danger',
}

type Pending = { kind: 'end' | 'delete' | 'discard'; target: Highlight; label: string }

// Período que a pessoa pediu, na linguagem do tipo.
function period(h: Highlight): string {
  const from = formatDateTimeMinutes(h.starts_at)
  if (h.kind === 'promo') return `De ${from} até ${h.ends_at ? formatDateTimeMinutes(h.ends_at) : '—'}`
  return h.ends_at ? `De ${from} até ${formatDateTimeMinutes(h.ends_at)}` : from
}

const editLabel = (h: Highlight) => (h.status === 'draft' || h.status === 'rejected' ? 'Editar e enviar' : 'Editar')

// Um destaque que nunca foi ao ar pode ser apagado; depois, só encerrado.
// Está no ar quando a data de início já passou e o fim ainda não (o servidor confere de novo).
const isLive = (h: Highlight) => !!h.live_from && Date.parse(h.live_from) <= Date.now() && (!h.live_until || Date.parse(h.live_until) > Date.now())

const neverLive = (h: Highlight) => !h.approved_at

export default function MyHighlights() {
  const user = useAuthStore(s => s.user)
  const mayPublish = canPublish(user)
  const [items, setItems] = useState<Highlight[] | null>(null)
  const [loadError, setLoadError] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState<string | null>(null)
  const [pending, setPending] = useState<Pending | null>(null)

  useEffect(() => {
    let cancelled = false
    highlightsApi.mine().then(l => { if (!cancelled) setItems(l) }).catch(() => { if (!cancelled) setLoadError(true) })
    return () => { cancelled = true }
  }, [])

  const reload = () => highlightsApi.mine().then(setItems).catch(() => setLoadError(true))

  const confirm = async () => {
    if (!pending) return
    const { kind, target } = pending
    setPending(null)
    setError('')
    setBusy(target.id)
    try {
      if (kind === 'end') await highlightsApi.end(target.id)
      else await highlightsApi.remove(target.id)
      await reload()
    } catch (err) {
      setError(apiErrorMessage(err, kind === 'end' ? 'Não foi possível encerrar o destaque.' : 'Não foi possível apagar o destaque.'))
      await reload()
    } finally {
      setBusy(null)
    }
  }

  return (
    <>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-ink-muted">Seu evento ou divulgação em destaque para o bairro e os vizinhos.</p>
        {mayPublish && <Link to="/destaques/novo" className={buttonClass('primary')}>Divulgar no bairro</Link>}
      </div>
      {!mayPublish && <p role="alert" className="mb-4 rounded-card border border-warning-line bg-warning-light p-4 text-sm text-warning">{publishRefusal(user)}</p>}
      {error && <p role="alert" className="mb-3 text-sm text-danger">{error}</p>}
      {loadError ? (
        <p role="alert" className="text-center text-danger py-8">Não foi possível carregar seus destaques.</p>
      ) : items === null ? (
        <div aria-busy="true" className="space-y-3">{[0, 1].map(i => <Skeleton key={i} className="h-28 w-full" />)}</div>
      ) : items.length === 0 ? (
        <div className="mx-auto max-w-md py-12 text-center space-y-2">
          <p className="text-lg font-semibold text-ink">Você ainda não tem destaques.</p>
          <p className="text-sm text-ink-muted">Divulgue um evento ou o seu comércio no topo da home do bairro.</p>
        </div>
      ) : (
        <ul className="space-y-3">
          {items.map(h => {
            const rev = h.revision
            const place = neighborhoodLabel({ neighborhood_name: h.neighborhood_name, neighborhood_kind: h.neighborhood_kind })
            return (
              <li key={h.id} className="rounded-card border border-line bg-surface p-4 shadow-sm sm:p-5 space-y-2">
                <div className="flex items-start justify-between gap-2">
                  <p className="font-semibold text-ink">{h.title}</p>
                  <Badge tone={TONE[h.status]} className="shrink-0">{STATUS_LABEL[h.status]}</Badge>
                </div>
                <p className="text-sm text-ink-muted">{[h.kind === 'event' ? 'Evento' : 'Divulgação', place].filter(Boolean).join(' · ')}</p>
                <p className="text-sm text-ink-muted">{period(h)}</p>
                {h.status === 'pending' && <p className="text-sm text-ink">Seu pedido está esperando a revisão do dono do app.</p>}
                {h.status === 'rejected' && (
                  <p className="text-sm text-danger">Motivo da recusa: {h.rejection_reason || 'não informado'}. Corrija e envie de novo.</p>
                )}
                {h.status === 'removed' && <p className="text-sm text-ink-muted">Este destaque foi tirado do ar.</p>}
                {h.status === 'ended' && <p className="text-sm text-ink-muted">Encerrado{h.ended_at ? ` em ${formatDateTimeMinutes(h.ended_at)}` : ''}.</p>}
                {h.status === 'approved' && h.live_from && (
                  <p className="text-sm text-ink-muted">No ar a partir de {formatDateTimeMinutes(h.live_from)}{h.live_until ? ` até ${formatDateTimeMinutes(h.live_until)}` : ''}.</p>
                )}
                {h.status === 'approved' && isLive(h) && (
                  <Link to={`/destaques/${h.id}`} aria-label={`Ver a página pública de "${h.title}"`} className="text-sm font-medium text-primary underline">
                    Ver a página pública
                  </Link>
                )}
                {rev && (
                  <p role="note" className="rounded-control bg-primary-light p-3 text-sm text-ink">
                    {rev.status === 'rejected'
                      ? `Sua nova versão foi recusada${rev.rejection_reason ? `: ${rev.rejection_reason}` : ''}. A versão aprovada continua no ar.`
                      : 'Sua nova versão aguarda aprovação. A versão aprovada continua no ar até lá.'}
                  </p>
                )}
                <div className="flex flex-wrap gap-2 pt-1">
                  {(h.status === 'draft' || h.status === 'pending' || h.status === 'rejected' || h.status === 'approved') && mayPublish && (
                    <Link to={`/destaques/${h.id}/editar`} aria-label={`${editLabel(h)} "${h.title}"`} className={buttonClass('secondary')}>
                      {editLabel(h)}
                    </Link>
                  )}
                  {h.status === 'approved' && (
                    <Button variant="secondary" disabled={busy === h.id} aria-label={`Encerrar "${h.title}"`}
                      onClick={() => setPending({ kind: 'end', target: h, label: h.title })}>Encerrar</Button>
                  )}
                  {rev && (
                    <Button variant="ghost" disabled={busy === h.id} aria-label={`Descartar a nova versão de "${h.title}"`}
                      onClick={() => setPending({ kind: 'discard', target: rev, label: h.title })}>Descartar nova versão</Button>
                  )}
                  {neverLive(h) && (
                    <Button variant="danger" disabled={busy === h.id} aria-label={`Apagar "${h.title}"`}
                      onClick={() => setPending({ kind: 'delete', target: h, label: h.title })}>Apagar</Button>
                  )}
                </div>
              </li>
            )
          })}
        </ul>
      )}
      {pending && (
        <ConfirmDialog
          title={pending.kind === 'end' ? 'Encerrar destaque?' : pending.kind === 'discard' ? 'Descartar a nova versão?' : 'Apagar destaque?'}
          message={pending.kind === 'end'
            ? `"${pending.label}" sai do ar agora e não pode ser reativado. Esta ação é definitiva.`
            : pending.kind === 'discard'
              ? `A nova versão de "${pending.label}" é descartada e a versão aprovada continua no ar.`
              : `Apagar "${pending.label}"? Só dá para apagar o que nunca foi ao ar.`}
          confirmLabel={pending.kind === 'end' ? 'Encerrar' : pending.kind === 'discard' ? 'Descartar' : 'Apagar'}
          danger
          onConfirm={() => void confirm()}
          onCancel={() => setPending(null)} />
      )}
    </>
  )
}
