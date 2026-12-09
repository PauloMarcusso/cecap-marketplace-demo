import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { adminApi, type AdminListingFilters } from '../../api/admin'
import type { AdminListing, Category, ListingStatus } from '../../api/types'
import { fieldMessage, toFormError } from '../../lib/apiError'
import { CATEGORY_LABEL, categoryText, formatDate, neighborhoodLabel, STATUS_LABEL, statusLabel } from '../../lib/format'
import { errorProps, focusRing, inputClass } from '../../lib/ui'
import FilterTag from './FilterTag'
import ReasonAction from './ReasonAction'
import { useRowAction } from './useRowAction'
import { useOpenReportsStore } from '../../store/openReportsStore'
import { usePagedList } from './usePagedList'
import { LONG_QUERY_MESSAGE, MAX_QUERY, MIN_QUERY, SEARCH_DELAY_MS } from '../../lib/search'
import AdminList from './AdminList'
import AdminTable, { type AdminColumn } from './AdminTable'
import { AdminFilterBar, AdminField } from './AdminFilterBar'
import { AdminActions } from './AdminActions'
import AdminThumb from './AdminThumb'
import { useUrlFilter } from './useUrlFilter'

const linkButton = `text-primary hover:underline ${focusRing}`



// Filtro aplicado a partir de um item: o id vai para a API, o nome para o chip.
interface PickedFilter { id: string; label: string }

export default function ListingModeration() {
  const [status, setStatus] = useUrlFilter<ListingStatus | ''>('status', ['', ...(Object.keys(STATUS_LABEL) as ListingStatus[])], '')
  const [category, setCategory] = useUrlFilter<Category | ''>('categoria', ['', ...(Object.keys(CATEGORY_LABEL) as Category[])], '')
  const [draft, setDraft] = useState('')
  const [query, setQuery] = useState('')
  const [queryError, setQueryError] = useState('')
  const [owner, setOwner] = useState<PickedFilter | null>(null)
  const [neighborhood, setNeighborhood] = useState<PickedFilter | null>(null)

  const filters: AdminListingFilters = {
    status: status || undefined,
    category: category || undefined,
    q: query || undefined,
    user_id: owner?.id,
    neighborhood_id: neighborhood?.id,
  }
  const list = usePagedList(p => adminApi.listings(filters, p), JSON.stringify(filters))
  const loadError = list.error ? toFormError(list.error, 'Não foi possível carregar os anúncios.') : null

  const [reasons, setReasons] = useState<Record<string, string>>({})
  // Remover o anúncio também resolve as denúncias abertas dele: o contador do menu muda.
  const refreshOpenReports = useOpenReportsStore(st => st.refresh)
  const { busyIds, error: actionError, run } = useRowAction(list, refreshOpenReports)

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

  const remove = (id: string, reason: string) => run(id, () => adminApi.removeListing(id, reason), {
    failure: 'Não foi possível remover o anúncio.',
    gone: 'Este anúncio não existe mais.',
    stale: 'Anúncio removido, mas não foi possível atualizar a lista.',
  })

  const qMessage = queryError || fieldMessage(loadError, 'q')
  const apiFieldError = fieldMessage(loadError, 'q') || fieldMessage(loadError, 'status') || fieldMessage(loadError, 'category')
  const statusMessage = fieldMessage(loadError, 'status')
  const categoryMessage = fieldMessage(loadError, 'category')

  const placeOf = (l: AdminListing) => neighborhoodLabel(l)
  const ownerButton = (l: AdminListing) => (
    <>
      <button type="button" onClick={() => setOwner({ id: l.user_id, label: ownerLabel(l) })}
        title={`Ver só os anúncios de ${ownerLabel(l)}`} className={linkButton}>
        {ownerLabel(l)}
      </button>
      {l.owner.name && l.owner.email && <> ({l.owner.email})</>}
    </>
  )
  const placeButton = (l: AdminListing) => {
    const place = placeOf(l)
    if (!place) return null
    return l.neighborhood_id
      ? <button type="button" onClick={() => setNeighborhood({ id: l.neighborhood_id!, label: place })}
          title={`Ver só os anúncios de ${place}`} className={linkButton}>{place}</button>
      : <>{place}</>
  }
  const title = (l: AdminListing) => (
    // Só o anúncio ativo abre o detalhe: os outros dão 404 para quem não é o dono.
    l.status === 'active'
      ? <Link to={`/listings/${l.id}`} className={`font-semibold text-ink hover:underline ${focusRing}`}>{l.title}</Link>
      : <span className="font-semibold text-ink">{l.title}</span>
  )
  const removeAction = (l: AdminListing) => (
    <AdminActions label={`Ações para ${l.title}`}>
      <ReasonAction label="Motivo da remoção" action="Remover" value={reasons[l.id] ?? ''}
        onChange={text => setReasons(r => ({ ...r, [l.id]: text }))}
        onSubmit={reason => remove(l.id, reason)} busy={busyIds.has(l.id)} required danger />
    </AdminActions>
  )

  const columns: AdminColumn<AdminListing>[] = [
    { key: 'photo', header: 'Foto', className: 'w-24', cell: l => <AdminThumb src={l.photos[0]} /> },
    { key: 'title', header: 'Anúncio', cell: l => (
      <div className="space-y-0.5">{title(l)}<p className="text-xs text-ink-muted">{categoryText(l)}</p></div>
    ) },
    { key: 'status', header: 'Status', cell: l => (
      <span className="text-xs font-medium text-ink-muted bg-neutral-100 ring-1 ring-inset ring-line px-2.5 py-0.5 rounded-full">{statusLabel(l.status, l.category, l.purpose)}</span>
    ) },
    { key: 'place', header: 'Bairro', cell: l => placeButton(l) },
    { key: 'owner', header: 'Dono', cell: l => ownerButton(l) },
    { key: 'date', header: 'Publicado em', cell: l => formatDate(l.created_at) },
    { key: 'actions', header: 'Ações', srOnlyHeader: true, className: 'min-w-[16rem]', cell: l => removeAction(l) },
  ]

  const renderCard = (l: AdminListing) => {
    const place = placeButton(l)
    return (
      <>
        <div className="flex items-start gap-3">
          <AdminThumb src={l.photos[0]} />
          <div className="min-w-0 flex-1 flex items-start justify-between gap-2">
            {title(l)}
            <span className="flex-shrink-0 text-xs font-medium text-ink-muted bg-neutral-100 ring-1 ring-inset ring-line px-2.5 py-0.5 rounded-full">{statusLabel(l.status, l.category, l.purpose)}</span>
          </div>
        </div>
        <p className="text-sm text-ink-muted">
          {categoryText(l)}
          {place && <>{' · '}{place}</>}
          {' · '}{formatDate(l.created_at)}
        </p>
        <p className="text-sm text-ink-muted">Dono: {ownerButton(l)}</p>
        {removeAction(l)}
      </>
    )
  }

  return (
    <div className="space-y-3">
      <AdminFilterBar label="Buscar e filtrar anúncios" onSubmit={() => applySearch(draft)}>
        <AdminField label="Buscar" id="admin-q" message={qMessage}>
          <input type="search" value={draft} placeholder="Título ou descrição"
            onChange={e => { setDraft(e.target.value); setQueryError('') }}
            className={inputClass} {...errorProps('admin-q', qMessage)} />
        </AdminField>
        <AdminField label="Status" id="admin-status" message={statusMessage}>
          <select value={status} onChange={e => setStatus(e.target.value as ListingStatus | '')}
            className={inputClass} {...errorProps('admin-status', statusMessage)}>
            <option value="">Todos</option>
            {(Object.keys(STATUS_LABEL) as ListingStatus[]).map(s => <option key={s} value={s}>{STATUS_LABEL[s]}</option>)}
          </select>
        </AdminField>
        <AdminField label="Categoria" id="admin-category" message={categoryMessage}>
          <select value={category} onChange={e => setCategory(e.target.value as Category | '')}
            className={inputClass} {...errorProps('admin-category', categoryMessage)}>
            <option value="">Todas</option>
            {(Object.keys(CATEGORY_LABEL) as Category[]).map(c => <option key={c} value={c}>{CATEGORY_LABEL[c]}</option>)}
          </select>
        </AdminField>
      </AdminFilterBar>
      {(owner || neighborhood) && (
        <div className="flex flex-wrap gap-2">
          {owner && <FilterTag label={`Dono: ${owner.label}`} onRemove={() => setOwner(null)} />}
          {neighborhood && <FilterTag label={`Bairro: ${neighborhood.label}`} onRemove={() => setNeighborhood(null)} />}
        </div>
      )}
      {!owner && !neighborhood && (
        <p className="text-xs text-ink-muted">Toque no dono ou no bairro de um anúncio para ver só os dele.</p>
      )}

      {actionError && <p role="alert" className="text-sm text-danger">{actionError}</p>}
      {/* Um 400 num campo já aparece junto dele: a moldura não repete o aviso. */}
      {apiFieldError ? null : (
        <AdminList list={list} empty="Nenhum anúncio encontrado."
          loadingLabel="Carregando anúncios" errorFallback="Não foi possível carregar os anúncios.">
          <AdminTable caption="Anúncios" columns={columns} rows={list.items} renderCard={renderCard} />
        </AdminList>
      )}
    </div>
  )
}

// Nome do dono como aparece no item e no chip: o nome, senão o e-mail, senão um aviso (o
// backend manda os dois vazios se não achou a conta).
function ownerLabel(l: AdminListing): string {
  return l.owner.name || l.owner.email || 'Dono não encontrado'
}
