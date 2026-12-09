import { useState } from 'react'
import { Link } from 'react-router-dom'
import { adminApi } from '../../api/admin'
import type { ReportFilter, ReportGroup, ReportPerson, ReportReason, ResolvedReport } from '../../api/types'
import { formatDateTime, REPORT_REASON_LABEL, REPORT_STATUS_LABEL, STATUS_LABEL } from '../../lib/format'
import { inputClass } from '../../lib/ui'
import { useOpenReportsStore } from '../../store/openReportsStore'
import { useUrlFilter } from './useUrlFilter'
import ReasonAction from './ReasonAction'
import { usePagedList } from './usePagedList'
import { useRowAction } from './useRowAction'
import AdminList from './AdminList'
import { AdminFilterBar, AdminField } from './AdminFilterBar'
import { AdminActions } from './AdminActions'
import AdminThumb from './AdminThumb'

const badge = 'flex-shrink-0 text-xs font-medium text-ink-muted bg-neutral-100 ring-1 ring-inset ring-line px-2.5 py-0.5 rounded-full'

const FILTER_LABEL: Record<ReportFilter, string> = {
  open: 'Abertas', resolved: 'Resolvidas', procedente: 'Procedentes', improcedente: 'Improcedentes',
  apagado_pelo_dono: 'Apagadas pelo dono',
}

// Aba Denúncias do painel: a fila das abertas, agrupadas por anúncio, ou a consulta das resolvidas.
export default function ReportQueue() {
  const [filter, setFilter] = useUrlFilter<ReportFilter>('situacao', Object.keys(FILTER_LABEL) as ReportFilter[], 'open')
  return (
    <div className="space-y-3">
      <AdminFilterBar label="Filtrar denúncias">
        <AdminField label="Situação">
          <select value={filter} onChange={e => setFilter(e.target.value as ReportFilter)} className={inputClass}>
            {(Object.keys(FILTER_LABEL) as ReportFilter[]).map(f => <option key={f} value={f}>{FILTER_LABEL[f]}</option>)}
          </select>
        </AdminField>
      </AdminFilterBar>
      {filter === 'open' ? <OpenReports /> : <ResolvedReports status={filter} />}
    </div>
  )
}

// Nome de quem aparece na fila, com o e-mail entre parênteses quando há os dois.
function person(p: ReportPerson): string {
  if (p.name && p.email) return `${p.name} (${p.email})`
  return p.name || p.email || 'Conta não encontrada'
}

const plural = (n: number) => (n === 1 ? '1 denúncia' : `${n} denúncias`)

// Grupo da fila com o id do anúncio, que é a chave da lista e o alvo das ações.
type QueueItem = ReportGroup & { id: string }

function OpenReports() {
  // A ordem é a da API (mais denúncias primeiro, depois a mais antiga): a tela não reordena.
  const list = usePagedList<QueueItem>(
    p => adminApi.openReports(p).then(d => ({ ...d, items: d.items.map(g => ({ ...g, id: g.listing.id })) })),
    'open',
  )
  const refreshOpenReports = useOpenReportsStore(s => s.refresh)
  const { busyIds, error: actionError, run } = useRowAction(list, refreshOpenReports)
  const [reasons, setReasons] = useState<Record<string, string>>({})
  const [notes, setNotes] = useState<Record<string, string>>({})

  // Remover é a mesma ação da aba Anúncios; a API resolve as denúncias como procedentes.
  const remove = (id: string, reason: string) => run(id, () => adminApi.removeListing(id, reason), {
    failure: 'Não foi possível remover o anúncio.',
    gone: 'Este anúncio não existe mais.',
    stale: 'Anúncio removido, mas não foi possível atualizar a fila.',
  })
  const archive = (id: string, note: string) => run(id, () => adminApi.archiveReports(id, note), {
    failure: 'Não foi possível arquivar as denúncias.',
    gone: 'Este anúncio não tem mais denúncias abertas.',
    stale: 'Denúncias arquivadas, mas não foi possível atualizar a fila.',
  })

  return (
    <>
      {actionError && <p role="alert" className="text-sm text-danger">{actionError}</p>}
      <AdminList list={list} empty="Nenhuma denúncia aberta." loadingLabel="Carregando denúncias"
        errorFallback="Não foi possível carregar as denúncias.">
        <ul aria-label="Denúncias abertas" className="space-y-3">
          {list.items.map(g => (
            <li key={g.id} data-group className="bg-surface rounded-card border border-line shadow-sm p-4 space-y-3 min-w-0 break-words">
              <GroupSummary group={g} />
              <AdminActions label={`Ações para ${g.listing.title}`}>
                <ReasonAction label="Motivo da remoção" action="Remover anúncio" required danger
                  value={reasons[g.id] ?? ''} onChange={t => setReasons(r => ({ ...r, [g.id]: t }))}
                  onSubmit={reason => remove(g.id, reason)} busy={busyIds.has(g.id)} />
                <ReasonAction label="Nota do arquivamento (opcional)" action="Arquivar denúncias"
                  value={notes[g.id] ?? ''} onChange={t => setNotes(n => ({ ...n, [g.id]: t }))}
                  onSubmit={note => archive(g.id, note)} busy={busyIds.has(g.id)} />
              </AdminActions>
            </li>
          ))}
        </ul>
      </AdminList>
    </>
  )
}

function GroupSummary({ group: g }: { group: ReportGroup }) {
  const reasons = (Object.keys(REPORT_REASON_LABEL) as ReportReason[])
    .filter(r => g.by_reason[r])
    .map(r => `${REPORT_REASON_LABEL[r]}: ${g.by_reason[r]}`)
    .join(' · ')
  return (
    <div className="space-y-2">
      <div className="flex items-start gap-3">
        <AdminThumb src={g.listing.photo} />
        <div className="min-w-0 flex-1 flex items-start justify-between gap-2">
          <h3 className="font-semibold text-ink">
            {/* Só o anúncio ativo abre o detalhe: os outros dão 404 para quem não é o dono. */}
            {g.listing.status === 'active'
              ? <Link to={`/listings/${g.listing.id}`} className="hover:underline">{g.listing.title}</Link>
              : g.listing.title}
          </h3>
          <span className={badge}>{STATUS_LABEL[g.listing.status]}</span>
        </div>
      </div>
      <p className="text-sm font-medium text-danger">{plural(g.count)}</p>
      <p className="text-sm text-ink">{reasons}</p>
      <p className="text-sm text-ink-muted">Dono: {person(g.listing.owner)}</p>
      <ul className="space-y-2 border-l-2 border-line pl-3">
        {g.reports.map(r => (
          <li key={r.id} className="text-sm space-y-0.5">
            <p className="font-medium text-ink">{REPORT_REASON_LABEL[r.reason] ?? r.reason}</p>
            {r.details && <p className="text-ink whitespace-pre-line break-words">{r.details}</p>}
            <p className="text-xs text-ink-muted">
              Por {person(r.reporter)} em <time dateTime={r.created_at}>{formatDateTime(r.created_at)}</time>
            </p>
          </li>
        ))}
      </ul>
    </div>
  )
}

function ResolvedReports({ status }: { status: Exclude<ReportFilter, 'open'> }) {
  const list = usePagedList(p => adminApi.resolvedReports(status, p), status)
  return (
    <AdminList list={list} empty="Nenhuma denúncia resolvida encontrada." loadingLabel="Carregando denúncias"
      errorFallback="Não foi possível carregar as denúncias.">
      <ul aria-label="Denúncias resolvidas" className="space-y-3">
        {list.items.map(r => <ResolvedItem key={r.id} report={r} />)}
      </ul>
    </AdminList>
  )
}

function ResolvedItem({ report: r }: { report: ResolvedReport }) {
  return (
    <li className="bg-surface rounded-card border border-line shadow-sm p-4 space-y-1 text-sm min-w-0 break-words">
      <div className="flex items-start justify-between gap-2">
        <span className="font-semibold text-ink text-base">
          {r.listing_title}
          {!r.listing_id && <span className="font-normal text-ink-muted"> (anúncio apagado)</span>}
        </span>
        <span className={badge}>{REPORT_STATUS_LABEL[r.status] ?? r.status}</span>
      </div>
      <p className="font-medium text-ink">{REPORT_REASON_LABEL[r.reason] ?? r.reason}</p>
      {r.details && <p className="text-ink whitespace-pre-line break-words">{r.details}</p>}
      <p className="text-xs text-ink-muted">
        Anunciante: {r.listing_owner ? person(r.listing_owner) : 'Conta apagada'}
      </p>
      <p className="text-xs text-ink-muted">
        Denunciado por {person(r.reporter)} em <time dateTime={r.created_at}>{formatDateTime(r.created_at)}</time>
      </p>
      <p className="text-xs text-ink-muted">
        {r.status === 'apagado_pelo_dono'
          ? 'O dono apagou o anúncio'
          : `Resolvida por ${r.resolved_by ? person(r.resolved_by) : 'Admin apagado'}`} em{' '}
        <time dateTime={r.resolved_at}>{formatDateTime(r.resolved_at)}</time>
      </p>
      {r.resolution_note && <p className="text-ink">Nota: {r.resolution_note}</p>}
    </li>
  )
}
