import { useState } from 'react'
import { adminApi, type AdminActionFilters } from '../../api/admin'
import type { AdminAction, AdminActionKind } from '../../api/types'
import { fieldMessage, toFormError } from '../../lib/apiError'
import { ADMIN_ACTION_LABEL, formatDateTime } from '../../lib/format'
import { errorProps, focusRing, inputClass } from '../../lib/ui'
import FilterTag from './FilterTag'
import { usePagedList } from './usePagedList'
import AdminList from './AdminList'
import AdminTable, { type AdminColumn } from './AdminTable'
import { AdminFilterBar, AdminField } from './AdminFilterBar'

// Campos de filtro da tela; um 400 da API num deles aparece junto dele, nos outros, no aviso geral.
const FILTER_FIELDS = ['action', 'from', 'to'] as const

// Histórico das ações do admin: só leitura. Os registros não se apagam nem se editam.
export default function AdminHistory() {
  const [action, setAction] = useState<AdminActionKind | ''>('')
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')
  const [admin, setAdmin] = useState<{ id: string; label: string } | null>(null)

  const filters: AdminActionFilters = {
    action: action || undefined,
    from: from || undefined,
    to: to || undefined,
    admin_id: admin?.id,
  }
  const list = usePagedList(p => adminApi.actions(filters, p), JSON.stringify(filters))
  const loadError = list.error ? toFormError(list.error, 'Não foi possível carregar o histórico.') : null
  const actionMessage = fieldMessage(loadError, 'action')
  const fromMessage = fieldMessage(loadError, 'from')
  const toMessage = fieldMessage(loadError, 'to')
  const fieldError = FILTER_FIELDS.some(f => fieldMessage(loadError, f))

  const adminButton = (r: AdminAction) => r.admin_id
    ? (
      <>
        <button type="button" onClick={() => setAdmin({ id: r.admin_id!, label: adminLabel(r) })} title="Ver só as ações deste admin"
          className={`text-primary hover:underline ${focusRing}`}>{adminLabel(r)}</button>
        {r.admin_email && r.admin_name && <> ({r.admin_email})</>}
      </>
    )
    : <span>Admin apagado</span>
  const actionBadge = (r: AdminAction) => (
    <span className="flex-shrink-0 text-xs font-medium text-ink-muted bg-neutral-100 ring-1 ring-inset ring-line px-2.5 py-0.5 rounded-full">
      {ADMIN_ACTION_LABEL[r.action] ?? r.action}
    </span>
  )
  const when = (r: AdminAction) => <time dateTime={r.created_at}>{formatDateTime(r.created_at)}</time>

  const columns: AdminColumn<AdminAction>[] = [
    { key: 'date', header: 'Quando', className: 'whitespace-nowrap', cell: when },
    { key: 'action', header: 'Ação', cell: actionBadge },
    { key: 'target', header: 'Alvo', cell: r => <span className="font-semibold text-ink">{r.target_label}</span> },
    { key: 'reason', header: 'Motivo', cell: r => r.reason ? <span>{r.reason}</span> : null },
    { key: 'admin', header: 'Admin', cell: adminButton },
  ]

  const renderCard = (r: AdminAction) => (
    <>
      <div className="flex items-start justify-between gap-2">
        <span className="min-w-0 font-semibold text-ink [overflow-wrap:anywhere]">{r.target_label}</span>
        {actionBadge(r)}
      </div>
      {r.reason && (
        <p className="text-sm text-ink"><span className="text-ink-muted">Motivo: </span><span>{r.reason}</span></p>
      )}
      <p className="text-sm text-ink-muted">Por {adminButton(r)}</p>
      <p className="text-xs text-ink-muted">{when(r)}</p>
    </>
  )

  return (
    <div className="space-y-3">
      <AdminFilterBar label="Filtrar o histórico">
        <AdminField label="Ação" id="hist-action" message={actionMessage}>
          <select value={action} onChange={e => setAction(e.target.value as AdminActionKind | '')}
            className={inputClass} {...errorProps('hist-action', actionMessage)}>
            <option value="">Todas</option>
            {(Object.keys(ADMIN_ACTION_LABEL) as AdminActionKind[]).map(a => <option key={a} value={a}>{ADMIN_ACTION_LABEL[a]}</option>)}
          </select>
        </AdminField>
        <AdminField label="De" id="hist-from" message={fromMessage}>
          <input type="date" value={from} onChange={e => setFrom(e.target.value)}
            className={inputClass} {...errorProps('hist-from', fromMessage)} />
        </AdminField>
        <AdminField label="Até" id="hist-to" message={toMessage}>
          <input type="date" value={to} onChange={e => setTo(e.target.value)}
            className={inputClass} {...errorProps('hist-to', toMessage)} />
        </AdminField>
      </AdminFilterBar>
      {admin
        ? <div><FilterTag label={`Admin: ${admin.label}`} onRemove={() => setAdmin(null)} /></div>
        : <p className="text-xs text-ink-muted">Toque no nome de um admin para ver só as ações dele.</p>}

      {/* Um 400 num campo já aparece junto dele: a moldura não repete o aviso. */}
      {fieldError ? null : (
        <AdminList list={list} empty="Nenhum registro encontrado."
          loadingLabel="Carregando histórico" errorFallback="Não foi possível carregar o histórico.">
          <AdminTable caption="Histórico de ações" columns={columns} rows={list.items} renderCard={renderCard} />
        </AdminList>
      )}
    </div>
  )
}

// Nome do admin como aparece no registro e no chip: o nome, senão o e-mail, senão um aviso.
function adminLabel(r: AdminAction): string {
  return r.admin_name ?? r.admin_email ?? 'Admin sem nome'
}
