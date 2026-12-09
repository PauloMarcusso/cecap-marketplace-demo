import { type FormEvent, useEffect, useRef, useState } from 'react'
import { refreshMe } from '../../api/auth'
import { adminApi, type AdminUserAction, type AdminUserFilters } from '../../api/admin'
import type { AdminUser, AdminUserDetail, AdminUserStatus } from '../../api/types'
import { apiErrorMessage, fieldMessage, generalError, toFormError, type FormError } from '../../lib/apiError'
import { formatDate, formatDateTime, neighborhoodLabel } from '../../lib/format'
import { LONG_QUERY_MESSAGE, MAX_QUERY, MIN_QUERY, SEARCH_DELAY_MS } from '../../lib/search'
import { errorProps, focusRing, inputClass } from '../../lib/ui'
import { useAuthStore } from '../../store/authStore'
import FilterTag from './FilterTag'
import ReasonAction from './ReasonAction'
import { usePagedList } from './usePagedList'
import AdminSkeleton from './AdminSkeleton'
import AdminList from './AdminList'
import AdminTable, { type AdminColumn } from './AdminTable'
import { AdminFilterBar, AdminField } from './AdminFilterBar'
import { AdminActions, adminActionClass } from './AdminActions'
import { useUrlFilter } from './useUrlFilter'

const btn = adminActionClass
const linkButton = `text-primary hover:underline ${focusRing}`

// Campos de filtro da tela; um 400 da API num deles aparece junto dele, nos outros, no aviso geral.
const FILTER_FIELDS = ['q', 'status'] as const

const STATUS_FILTER_LABEL: Record<AdminUserStatus, string> = {
  ativo: 'Ativas',
  nao_confirmado: 'E-mail não confirmado',
  suspenso: 'Suspensas',
  admin: 'Admins',
}

// Cada ação sobre a conta: o botão, a pergunta de confirmação e o aviso de que deu certo. Só a
// suspensão exige motivo; nas outras ele é uma nota opcional para o histórico.
const ACTIONS: Record<AdminUserAction, { button: string; question: (name: string) => string; done: string; danger?: boolean }> = {
  suspend: { button: 'Suspender', question: n => `Suspender a conta de ${n}?`, done: 'Conta suspensa.', danger: true },
  reactivate: { button: 'Reativar', question: n => `Reativar a conta de ${n}?`, done: 'Conta reativada.' },
  promote: { button: 'Promover a admin', question: n => `Promover ${n} a admin?`, done: 'Conta promovida a admin.' },
  demote: { button: 'Rebaixar', question: n => `Tirar a permissão de admin de ${n}?`, done: 'Conta rebaixada.', danger: true },
  'resend-confirmation': {
    button: 'Reenviar confirmação', question: n => `Reenviar o link de confirmação de e-mail para ${n}?`,
    done: 'Link de confirmação reenviado.',
  },
}

// Ações que o servidor aceitaria para a conta, na ordem dos botões. Esconde as recusas óbvias
// (a própria conta, suspender um admin, promover conta suspensa, reenviar a quem já confirmou);
// a recusa do servidor continua sendo mostrada se a situação mudar no meio.
function availableActions(u: AdminUser, selfId: string | undefined): AdminUserAction[] {
  if (u.id === selfId) return []
  const suspended = u.suspended_at !== null
  const out: AdminUserAction[] = []
  if (suspended) out.push('reactivate')
  else if (!u.is_admin) out.push('suspend')
  if (u.is_admin) out.push('demote')
  else if (!suspended) out.push('promote')
  if (!u.email_confirmed) out.push('resend-confirmation')
  return out
}

// Aba Usuários do painel: lista com busca e filtros, detalhe e ações sobre a conta. Nunca
// mostra telefone nem WhatsApp: a API do admin não os manda.
export default function UserAdmin() {
  const [status, setStatus] = useUrlFilter<AdminUserStatus | ''>('status', ['', ...(Object.keys(STATUS_FILTER_LABEL) as AdminUserStatus[])], '')
  const [draft, setDraft] = useState('')
  const [query, setQuery] = useState('')
  const [queryError, setQueryError] = useState('')
  const [neighborhood, setNeighborhood] = useState<{ id: string; label: string } | null>(null)

  const filters: AdminUserFilters = {
    status: status || undefined,
    q: query || undefined,
    neighborhood_id: neighborhood?.id,
  }
  const list = usePagedList(p => adminApi.users(filters, p), JSON.stringify(filters))
  const loadError = list.error ? toFormError(list.error, 'Não foi possível carregar as contas.') : null

  const applySearch = (text: string) => {
    const q = text.trim()
    const length = [...q].length
    if (length > MAX_QUERY) {
      setQueryError(LONG_QUERY_MESSAGE)
      return
    }
    if (q && length < MIN_QUERY) return
    setQueryError('')
    setQuery(q)
  }

  useEffect(() => {
    const timer = setTimeout(() => applySearch(draft), SEARCH_DELAY_MS)
    return () => clearTimeout(timer)
    // applySearch só lê o campo, que é a dependência.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [draft])

  const qMessage = queryError || fieldMessage(loadError, 'q')
  const statusMessage = fieldMessage(loadError, 'status')
  const fieldError = FILTER_FIELDS.some(f => fieldMessage(loadError, f))

  // Detalhes abertos (por conta): ficam aqui porque a linha da tabela não tem estado próprio.
  const [openIds, setOpenIds] = useState<Set<string>>(new Set())
  const toggle = (id: string) => setOpenIds(cur => {
    const next = new Set(cur)
    if (!next.delete(id)) next.add(id)
    return next
  })
  const reload = () => list.reload().catch(() => undefined)
  // Aviso da última ação: se a conta saiu da lista (ex.: reativada com o filtro "Suspensas"), o
  // aviso do detalhe sumiu com a linha, então ele aparece aqui, acima da lista.
  const [lastDone, setLastDone] = useState<{ id: string; text: string } | null>(null)
  const changed = (id: string, name: string, text: string) => { setLastDone({ id, text: `${name}: ${text}` }); return reload() }

  const nameCell = (u: AdminUser) => (
    <span className="flex flex-wrap items-center gap-1">
      <span className="font-semibold text-ink break-all">{u.name}</span>
      {u.is_admin && <span className={`${badge} text-primary bg-primary-light`}>Admin</span>}
    </span>
  )
  const situationBadge = (u: AdminUser) => {
    const situation = statusBadge(u)
    return (
      <span className={`${badge} ${situation === 'Suspensa' ? 'text-danger bg-danger-light' : 'text-ink-muted bg-canvas'}`}>
        {situation}
      </span>
    )
  }
  const placeCell = (u: AdminUser) => {
    const place = neighborhoodLabel(u)
    if (!place) return 'Sem bairro'
    return u.neighborhood_id
      ? <button type="button" onClick={() => setNeighborhood({ id: u.neighborhood_id!, label: place })}
          title={`Ver só as contas de ${place}`} className={linkButton}>{place}</button>
      : place
  }
  const detailsButton = (u: AdminUser) => {
    const open = openIds.has(u.id)
    return (
      <AdminActions label={`Ações para ${u.name}`}>
        <button type="button" aria-expanded={open} aria-controls={open ? `conta-${u.id}` : undefined}
          onClick={() => toggle(u.id)} className={`${btn} text-ink border-line-strong`}>
          {open ? 'Ocultar detalhes' : 'Ver detalhes'}
        </button>
      </AdminActions>
    )
  }

  const columns: AdminColumn<AdminUser>[] = [
    { key: 'name', header: 'Nome', cell: nameCell },
    { key: 'email', header: 'E-mail', className: 'break-all', cell: u => u.email },
    { key: 'status', header: 'Situação', cell: situationBadge },
    { key: 'place', header: 'Bairro', cell: placeCell },
    { key: 'date', header: 'Cadastro em', cell: u => formatDate(u.created_at) },
    { key: 'actions', header: 'Ações', srOnlyHeader: true, cell: detailsButton },
  ]

  const renderCard = (u: AdminUser) => (
    <>
      <div className="flex items-start justify-between gap-2">
        {nameCell(u)}
        {situationBadge(u)}
      </div>
      <p className="text-sm text-ink-muted break-all">{u.email}</p>
      <p className="text-sm text-ink-muted">{placeCell(u)}{' · '}Cadastro em {formatDate(u.created_at)}</p>
      {detailsButton(u)}
    </>
  )

  const expanded = (u: AdminUser) => openIds.has(u.id)
    ? <div id={`conta-${u.id}`}><UserDetail id={u.id} onChanged={text => changed(u.id, u.name, text)} /></div>
    : null

  return (
    <div className="space-y-3">
      <AdminFilterBar label="Buscar e filtrar contas" onSubmit={() => applySearch(draft)}>
        <AdminField label="Buscar" id="users-q" message={qMessage}>
          <input type="search" value={draft} placeholder="Nome ou e-mail"
            onChange={e => { setDraft(e.target.value); setQueryError('') }}
            className={inputClass} {...errorProps('users-q', qMessage)} />
        </AdminField>
        <AdminField label="Situação" id="users-status" message={statusMessage}>
          <select value={status} onChange={e => setStatus(e.target.value as AdminUserStatus | '')}
            className={inputClass} {...errorProps('users-status', statusMessage)}>
            <option value="">Todas</option>
            {(Object.keys(STATUS_FILTER_LABEL) as AdminUserStatus[]).map(s =>
              <option key={s} value={s}>{STATUS_FILTER_LABEL[s]}</option>)}
          </select>
        </AdminField>
      </AdminFilterBar>
      {neighborhood
        ? <div><FilterTag label={`Bairro: ${neighborhood.label}`} onRemove={() => setNeighborhood(null)} /></div>
        : <p className="text-xs text-ink-muted">Toque no bairro de uma conta para ver só as do bairro.</p>}

      {lastDone && !list.loading && !list.items.some(u => u.id === lastDone.id) && (
        <p role="status" className="text-sm text-success font-medium">{lastDone.text}</p>
      )}

      {/* Um 400 num campo já aparece junto dele: a moldura não repete o aviso. */}
      {fieldError ? null : (
        <AdminList list={list} empty="Nenhuma conta encontrada."
          loadingLabel="Carregando usuários" errorFallback="Não foi possível carregar as contas.">
          <AdminTable caption="Contas" columns={columns} rows={list.items} renderCard={renderCard} expanded={expanded} />
        </AdminList>
      )}
    </div>
  )
}

// Situação da conta como aparece na lista: suspensa, e-mail não confirmado ou ativa.
function statusBadge(u: AdminUser): string {
  if (u.suspended_at) return 'Suspensa'
  if (!u.email_confirmed) return 'E-mail não confirmado'
  return 'Ativa'
}

const badge = 'flex-shrink-0 text-xs font-medium px-2.5 py-0.5 rounded-full ring-1 ring-inset'

const LISTING_LABELS = [
  ['active', 'Ativos'], ['paused', 'Pausados'], ['sold', 'Encerrados'], ['expired', 'Expirados'],
] as const

// Detalhe da conta e as ações sobre ela. Depois de uma ação, recarrega o detalhe e a lista.
function UserDetail({ id, onChanged }: { id: string; onChanged: (notice: string) => void }) {
  const selfId = useAuthStore(s => s.user?.id)
  const [detail, setDetail] = useState<AdminUserDetail | null>(null)
  const [loadFailed, setLoadFailed] = useState(false)
  // Recarga do detalhe pedida depois de uma ação.
  const [version, setVersion] = useState(0)
  const [pending, setPending] = useState<AdminUserAction | null>(null)
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  // Depois de uma ação, as ações só voltam quando o detalhe novo chega: o antigo está velho.
  const [refreshing, setRefreshing] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [fixing, setFixing] = useState(false)
  const buttons = useRef<Partial<Record<AdminUserAction, HTMLButtonElement | null>>>({})

  useEffect(() => {
    let cancelled = false
    adminApi.user(id)
      .then(d => { if (!cancelled) { setDetail(d); setLoadFailed(false); setRefreshing(false) } })
      .catch(() => { if (!cancelled) { setLoadFailed(true); setRefreshing(false) } })
    return () => { cancelled = true }
  }, [id, version])

  if (!detail) {
    return loadFailed
      ? <p className="text-sm text-danger">Não foi possível carregar os detalhes da conta.</p>
      : <AdminSkeleton rows={2} label="Carregando a conta" />
  }

  const ask = (action: AdminUserAction) => {
    setPending(action)
    setReason('')
    setError('')
    setNotice('')
  }

  const cancel = () => {
    const action = pending
    setPending(null)
    setError('')
    if (action) buttons.current[action]?.focus()
  }

  const confirm = async (text: string) => {
    if (!pending) return
    setBusy(true)
    setError('')
    try {
      await adminApi.userAction(id, pending, text)
    } catch (err) {
      setError(apiErrorMessage(err, 'Não foi possível concluir a ação.'))
      setBusy(false)
      return
    }
    setNotice(ACTIONS[pending].done)
    setPending(null)
    setBusy(false)
    setRefreshing(true)
    setVersion(v => v + 1)
    onChanged(ACTIONS[pending].done)
  }

  const actions = refreshing ? [] : availableActions(detail, selfId)
  const d = detail
  return (
    <div className="border-t border-black/10 pt-3 space-y-3 text-sm">
      <dl className="grid grid-cols-2 gap-x-3 gap-y-1">
        <Field label="E-mail confirmado" value={d.email_confirmed ? 'Sim' : 'Não'} />
        <Field label="CEP" value={d.cep || '—'} />
        <Field label="Cadastro" value={formatDate(d.created_at)} />
        <Field label="Bairro" value={neighborhoodLabel(d) ?? 'Sem bairro'} />
      </dl>
      <section className="space-y-1">
        <h4 className="font-medium text-ink">Anúncios</h4>
        <dl className="grid grid-cols-2 gap-x-3 gap-y-1">
          {LISTING_LABELS.map(([s, label]) => <Field key={s} label={label} value={String(d.listings[s] ?? 0)} />)}
        </dl>
      </section>
      <section className="space-y-1">
        <h4 className="font-medium text-ink">Denúncias</h4>
        <dl className="grid grid-cols-2 gap-x-3 gap-y-1">
          <Field label="Denúncias feitas" value={String(d.reports_made)} />
          <Field label="Denúncias recebidas" value={String(d.reports_received)} />
        </dl>
      </section>
      {d.suspended_at && (
        <p className="text-danger">
          Suspensa desde {formatDateTime(d.suspended_at)}{d.suspension_reason && <>. Motivo: {d.suspension_reason}</>}
        </p>
      )}
      {d.suspensions.length > 0 && (
        <section className="space-y-1">
          <h4 id={`suspensoes-${id}`} className="font-medium text-ink">Suspensões</h4>
          <ul aria-labelledby={`suspensoes-${id}`} className="space-y-1">
            {d.suspensions.map(s => (
              <li key={s.at} className="text-ink-muted">
                <time dateTime={s.at}>{formatDateTime(s.at)}</time>, por {s.admin_name ?? 'Admin apagado'}: {s.reason}
              </li>
            ))}
          </ul>
        </section>
      )}

      {notice && <p role="status" className="text-success font-medium">{notice}</p>}
      {d.id === selfId
        ? <p className="text-ink-muted">Esta é a sua conta: as ações sobre ela ficam com outro admin.</p>
        : actions.length > 0 && (
          <div role="group" aria-label="Ações" className="flex flex-wrap gap-2">
            {actions.map(a => (
              <button key={a} type="button" ref={el => { buttons.current[a] = el }} onClick={() => ask(a)}
                disabled={busy} aria-pressed={pending === a}
                className={`${btn} ${ACTIONS[a].danger ? 'text-danger border-danger' : 'text-ink border-line-strong'}`}>
                {ACTIONS[a].button}
              </button>
            ))}
          </div>
        )}
      {!refreshing && (fixing
        ? <CorrectNeighborhood id={id} name={d.name} onCancel={() => setFixing(false)} onDone={() => {
          setFixing(false)
          setNotice('Bairro corrigido.')
          // Corrigiu a própria conta: o usuário da sessão ficou com o bairro velho.
          if (id === selfId) void refreshMe()
          setRefreshing(true)
          setVersion(v => v + 1)
          onChanged('Bairro corrigido.')
        }} />
        : (
          <button type="button" onClick={() => { setFixing(true); setPending(null); setNotice('') }}
            className={`${btn} text-ink border-line-strong`}>Corrigir bairro</button>
        ))}
      {pending && (
        <ConfirmBox question={ACTIONS[pending].question(d.name)} required={pending === 'suspend'}
          danger={ACTIONS[pending].danger} reason={reason} onReason={setReason} busy={busy}
          onConfirm={confirm} onCancel={cancel} />
      )}
      {error && <p role="alert" className="text-danger">{error}</p>}
    </div>
  )
}

// Corrige o bairro da conta pelo CEP certo. Sem senha nem prazo, e os anúncios ficam onde estão.
function CorrectNeighborhood({ id, name, onCancel, onDone }: {
  id: string; name: string; onCancel: () => void; onDone: () => void
}) {
  const [cep, setCep] = useState('')
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<FormError | null>(null)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await adminApi.setUserNeighborhood(id, cep.trim(), reason.trim())
    } catch (err) {
      setError(toFormError(err, 'Não foi possível corrigir o bairro.'))
      setBusy(false)
      return
    }
    setBusy(false)
    onDone()
  }

  const general = generalError(error, ['cep'])
  const cepError = fieldMessage(error, 'cep')
  return (
    <form onSubmit={submit} noValidate aria-label={`Corrigir bairro de ${name}`} className="space-y-2">
      <label className="block">
        <span className="text-sm font-medium text-ink">CEP correto</span>
        <input value={cep} onChange={e => setCep(e.target.value)} placeholder="00000-000" className={inputClass}
          {...errorProps('correct-cep', cepError)} />
      </label>
      {cepError && <p id="correct-cep-erro" role="alert" className="text-sm text-danger">{cepError}</p>}
      <label className="block">
        <span className="text-sm font-medium text-ink">Motivo (opcional)</span>
        <input value={reason} onChange={e => setReason(e.target.value)} className={inputClass} />
      </label>
      <p className="text-xs text-ink-muted">Os anúncios de {name} não mudam de bairro.</p>
      {general && <p role="alert" className="text-sm text-danger">{general}</p>}
      <div className="flex gap-2">
        <button type="submit" disabled={busy || cep.trim() === ''} className={`${btn} text-ink border-line-strong`}>
          Corrigir
        </button>
        <button type="button" onClick={onCancel} disabled={busy} className={`${btn} text-ink border-line-strong`}>
          Cancelar
        </button>
      </div>
    </form>
  )
}

function Field({ label, value }: { label: string; value: string }) {
  return (
    <div className="contents">
      <dt className="text-ink-muted">{label}</dt>
      <dd className="text-ink">{value}</dd>
    </div>
  )
}

// Confirmação de uma ação, logo abaixo dos botões: o motivo (obrigatório só na suspensão),
// confirmar e cancelar. Ao abrir, o foco vai para o campo do motivo.
function ConfirmBox({ question, required, danger, reason, onReason, busy, onConfirm, onCancel }: {
  question: string
  required: boolean
  danger?: boolean
  reason: string
  onReason: (text: string) => void
  busy: boolean
  onConfirm: (text: string) => void
  onCancel: () => void
}) {
  const box = useRef<HTMLDivElement>(null)
  useEffect(() => { box.current?.querySelector('input')?.focus() }, [question])
  return (
    <div ref={box} role="group" aria-label={question} className="rounded-lg border border-black/10 bg-canvas p-3 space-y-2">
      <p className="font-medium text-ink">{question}</p>
      <ReasonAction label={required ? 'Motivo da suspensão' : 'Motivo (opcional)'}
        action={required ? 'Confirmar suspensão' : 'Confirmar'} value={reason} onChange={onReason}
        onSubmit={onConfirm} busy={busy} required={required} danger={danger} />
      <button type="button" onClick={onCancel} className={`${btn} text-ink border-line-strong`}>Cancelar</button>
    </div>
  )
}
