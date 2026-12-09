import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { listingsApi } from '../api/listings'
import type { Listing, ListingStatus } from '../api/types'
import Layout from '../components/Layout'
import Button from '../components/Button'
import ConfirmDialog from '../components/ConfirmDialog'
import MoreMenu, { type MoreMenuItem } from '../components/MoreMenu'
import MyHighlights from '../components/MyHighlights'
import MyReports from '../components/MyReports'
import ShareButton from '../components/ShareButton'
import { apiErrorMessage } from '../lib/apiError'
import { categoryText, closeLabel, formatDate, formatPrice, neighborhoodLabel, statusLabel } from '../lib/format'
import { canPublish, publishRefusal } from '../lib/publish'
import { canRenew } from '../lib/renew'
import { buttonClass, buttonDisabled, focusRing } from '../lib/ui'
import Badge, { type BadgeTone } from '../components/Badge'
import Skeleton from '../components/Skeleton'
import { useAuthStore } from '../store/authStore'

type Filter = 'all' | ListingStatus

const FILTERS: { value: Filter; label: string; empty: string }[] = [
  { value: 'all', label: 'Todos', empty: 'Você ainda não tem anúncios.' },
  { value: 'active', label: 'Ativos', empty: 'Você não tem anúncios ativos.' },
  { value: 'paused', label: 'Pausados', empty: 'Você não tem anúncios pausados.' },
  { value: 'expired', label: 'Expirados', empty: 'Você não tem anúncios expirados.' },
  { value: 'sold', label: 'Encerrados', empty: 'Você não tem anúncios encerrados.' },
]

// "Todos" não manda status ao servidor.
const statusOf = (f: Filter) => (f === 'all' ? undefined : f)

// O texto de encerrar segue a categoria (Vendido, Doado, Alugado, Encerrado); o status na API é `sold`.
const closeConfirm = (l: Listing) =>
  `Um anúncio ${closeLabel(l.category, l.purpose).toLowerCase()} é encerrado e não pode ser reativado. Se for anunciar de novo (ex.: um bolo que acabou), use Pausar.`

// Ação principal e secundária do card: mesma altura de toque (44 px) do menu.
const secondaryBtn = buttonClass('secondary')
const shareBtn = buttonClass('ghost')

// Tom do selo de cada status; o texto do selo é que diz o status.
const STATUS_TONE: Record<Listing['status'], BadgeTone> = { active: 'success', paused: 'neutral', expired: 'warning', sold: 'neutral' }

type Pending = { kind: 'close' | 'remove'; listing: Listing }

// Miniatura da primeira foto; sem foto (ou se ela falhar), um ícone neutro.
function Thumb({ listing }: { listing: Listing }) {
  const photo = listing.photos[0]
  const [failed, setFailed] = useState<string>()
  const box = 'w-20 h-20 sm:w-24 sm:h-24 shrink-0 rounded-control overflow-hidden bg-neutral-100 flex items-center justify-center text-ink-muted'
  if (photo && failed !== photo) {
    return (
      <div className={box}>
        <img src={photo} alt={`Foto do anúncio ${listing.title}`} loading="lazy" onError={() => setFailed(photo)}
          className="w-full h-full object-cover" />
      </div>
    )
  }
  return (
    <div data-testid="thumb-placeholder" className={box}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.5} strokeLinecap="round" strokeLinejoin="round"
        aria-hidden="true" className="w-7 h-7">
        <rect x="3" y="4" width="18" height="16" rx="2" /><circle cx="9" cy="10" r="1.5" /><path d="m21 16-5-5-9 9" />
      </svg>
    </div>
  )
}

interface ActionsProps {
  listing: Listing
  busy: boolean
  mayPublish: boolean
  onRenew: (l: Listing) => void
  onStatus: (l: Listing, status: 'active' | 'paused') => void
  onAsk: (p: Pending) => void
}

// Uma ação principal por estado (Ativo: Editar; Pausado: Reativar; Expirado: Renovar; Encerrado: Editar);
// o resto vai para "Mais ações". Reativar e Renovar exigem perfil completo: sem ele a principal é Editar.
function Actions({ listing: l, busy, mayPublish, onRenew, onStatus, onAsk }: ActionsProps) {
  const navigate = useNavigate()
  let primary: { label: string; onClick: () => void } | null = null
  if (mayPublish && l.status === 'expired') primary = { label: 'Renovar', onClick: () => onRenew(l) }
  if (mayPublish && l.status === 'paused') primary = { label: 'Reativar', onClick: () => onStatus(l, 'active') }

  const more: MoreMenuItem[] = []
  if (primary) more.push({ label: 'Editar', onSelect: () => navigate(`/my-listings/${l.id}/edit`) })
  if (mayPublish && l.status === 'active' && canRenew(l)) more.push({ label: 'Renovar', onSelect: () => onRenew(l) })
  if (l.status === 'active') more.push({ label: 'Pausar', onSelect: () => onStatus(l, 'paused') })
  if (l.status !== 'sold') more.push({ label: closeLabel(l.category, l.purpose), onSelect: () => onAsk({ kind: 'close', listing: l }) })
  more.push({ label: 'Remover', danger: true, onSelect: () => onAsk({ kind: 'remove', listing: l }) })

  return (
    <div className="flex flex-wrap items-start gap-2">
      {primary
        ? <Button className="min-h-11" disabled={busy} onClick={primary.onClick}>{primary.label}</Button>
        : <Link to={`/my-listings/${l.id}/edit`} className={secondaryBtn}>Editar</Link>}
      {l.status === 'active' && <ShareButton listing={l} className={shareBtn} />}
      <MoreMenu label={`Mais ações de "${l.title}"`} items={more.map(i => ({ ...i, disabled: busy }))} />
    </div>
  )
}

function ListingsSection() {
  // Quem não pode anunciar ainda pausa, marca como vendido e remove, mas não mantém anúncio no ar.
  const user = useAuthStore(s => s.user)
  const mayPublish = canPublish(user)
  const [items, setItems] = useState<Listing[] | null>(null)
  const [loadError, setLoadError] = useState(false)
  const [busyIds, setBusyIds] = useState<ReadonlySet<string>>(new Set()) // um por card: ações em cards diferentes correm juntas
  const [actionError, setActionError] = useState('')
  // Aviso da última renovação. Fica na página, não no card: num filtro como "Expirados"
  // o renovado sai da lista. Some na ação seguinte ou ao trocar de filtro.
  const [notice, setNotice] = useState('')
  const [hasMore, setHasMore] = useState(false)
  const [loadingMore, setLoadingMore] = useState(false)
  const [moreError, setMoreError] = useState(false)
  const [pageSize, setPageSize] = useState(0) // vem do servidor em cada resposta
  const [filter, setFilter] = useState<Filter>('all')
  // Cresce a cada troca de filtro: o Carregar mais descarta a resposta pedida antes dela,
  // mesmo que o filtro tenha voltado ao mesmo (A → B → A).
  const loadGen = useRef(0)
  const filterNow = useRef<Filter>('all') // a ação que termina depois de uma troca segue o filtro novo

  const changeFilter = (f: Filter) => {
    if (f === filter) return
    loadGen.current += 1
    filterNow.current = f
    setFilter(f)
    setItems(null)
    setHasMore(false)
    setLoadError(false)
    setLoadingMore(false)
    setMoreError(false)
    setActionError('')
    setNotice('')
  }

  useEffect(() => {
    let cancelled = false
    listingsApi.mine(1, statusOf(filter))
      .then(data => {
        if (cancelled) return
        setItems(data.items)
        setHasMore(data.has_more)
        setPageSize(data.page_size)
      })
      .catch(() => { if (!cancelled) setLoadError(true) })
    return () => { cancelled = true }
  }, [filter])

  // Remoções deslocam o OFFSET do servidor. Pedir a página que contém o próximo item
  // (e descartar os repetidos) evita pular anúncios; após erro, repete a mesma página.
  const loadMore = async () => {
    if (!items || pageSize < 1) return
    const gen = loadGen.current
    setLoadingMore(true)
    setMoreError(false)
    try {
      const data = await listingsApi.mine(Math.floor(items.length / pageSize) + 1, statusOf(filter))
      if (loadGen.current !== gen) return
      setItems(prev => {
        const seen = new Set(prev?.map(l => l.id))
        return [...(prev ?? []), ...data.items.filter(l => !seen.has(l.id))]
      })
      setHasMore(data.has_more)
      setPageSize(data.page_size)
    } catch {
      if (loadGen.current === gen) setMoreError(true)
    } finally {
      if (loadGen.current === gen) setLoadingMore(false)
    }
  }

  const run = async (id: string, action: () => Promise<Listing | void>, onDone?: (updated: Listing) => void) => {
    // Outra ação no meio limpa o aviso, mas a renovação que termina depois mostra o seu;
    // depois de uma troca de filtro, nem aviso nem erro (o anúncio pode nem estar no filtro novo).
    const gen = loadGen.current
    setActionError('')
    setNotice('')
    setBusyIds(prev => new Set(prev).add(id))
    try {
      const updated = await action()
      // Quem deixou de casar com o filtro sai da lista, como numa remoção.
      const f = filterNow.current
      const stays = updated && (f === 'all' || updated.status === f)
      setItems(prev => prev && (stays ? prev.map(l => (l.id === id ? updated : l)) : prev.filter(l => l.id !== id)))
      if (updated && onDone && loadGen.current === gen) onDone(updated)
    } catch (err) {
      if (loadGen.current === gen) setActionError(apiErrorMessage(err, 'Não foi possível concluir a ação.'))
    } finally {
      setBusyIds(prev => {
        const next = new Set(prev)
        next.delete(id)
        return next
      })
    }
  }

  const [pending, setPending] = useState<Pending | null>(null)

  const confirmPending = () => {
    if (!pending) return
    const { kind, listing: l } = pending
    setPending(null)
    void run(l.id, () => (kind === 'close' ? listingsApi.setStatus(l.id, 'sold') : listingsApi.remove(l.id)))
  }

  const handleRenew = (l: Listing) => run(l.id, () => listingsApi.renew(l.id), renewed =>
    setNotice(`"${renewed.title}": Renovado até ${formatDate(renewed.expires_at)}`))

  return (
    <>
      <div className="flex flex-wrap gap-2 mb-4">
        {FILTERS.map(f => (
          <button key={f.value} aria-pressed={filter === f.value} onClick={() => changeFilter(f.value)}
            className={`min-h-10 rounded-full border px-4 text-sm font-medium transition duration-fast ${focusRing} ${filter === f.value ? 'bg-primary text-white border-primary shadow-sm' : 'bg-surface border-line text-ink hover:border-line-strong hover:bg-neutral-50'}`}>
            {f.label}
          </button>
        ))}
      </div>
      {notice && <p role="status" className="mb-4 rounded-card border border-success/25 bg-success-light px-4 py-3 text-sm text-success">{notice}</p>}
      {actionError && <p role="alert" className="mb-4 rounded-card border border-danger/25 bg-danger-light px-4 py-3 text-sm text-danger">{actionError}</p>}
      {!mayPublish && <p className="text-sm text-ink-muted mb-3">{publishRefusal(user)}. Você ainda pode pausar, encerrar ou remover seus anúncios.</p>}
      {loadError ? (
        <p className="mx-auto max-w-md rounded-card border border-line bg-surface px-6 py-8 text-center text-ink">Não foi possível carregar seus anúncios.</p>
      ) : !items ? (
        <div role="status" aria-label="Carregando seus anúncios" className="space-y-3">
          {[0, 1, 2].map(i => (
            <div key={i} className="bg-surface rounded-card border border-line p-4 flex gap-3">
              <Skeleton className="w-20 h-20 sm:w-24 sm:h-24 shrink-0 !rounded-control" />
              <div className="flex-1 space-y-2">
                <Skeleton className="h-4 w-2/3" />
                <Skeleton className="h-3 w-1/3" />
                <Skeleton className="h-3 w-1/2" />
              </div>
            </div>
          ))}
        </div>
      ) : items.length === 0 && !hasMore ? (
        <div className="mx-auto max-w-md py-12 text-center space-y-4">
          <p className="text-lg font-semibold text-ink">{FILTERS.find(f => f.value === filter)!.empty}</p>
          {filter === 'all' && mayPublish && <Link to="/listings/new" className={buttonClass('primary')}>Criar o primeiro anúncio</Link>}
        </div>
      ) : (
        <ul className="space-y-3">
          {items.map(l => {
            const busy = busyIds.has(l.id)
            const place = [categoryText(l), neighborhoodLabel(l)].filter(Boolean).join(' · ')
            const price = formatPrice(l)
            return (
              <li key={l.id} className="bg-surface rounded-card border border-line shadow-sm p-4 sm:p-5 flex gap-4">
                <Thumb listing={l} />
                <div className="flex-1 min-w-0 space-y-2">
                  <div className="flex items-start justify-between gap-2">
                    <Link to={`/listings/${l.id}`} className={`rounded font-semibold text-ink transition-colors duration-fast hover:text-primary ${focusRing}`}>{l.title}</Link>
                    <Badge tone={STATUS_TONE[l.status]} className="shrink-0">{statusLabel(l.status, l.category, l.purpose)}</Badge>
                  </div>
                  {price && <p className="text-base font-bold text-ink tabular-nums">{price}</p>}
                  <p className="text-sm text-ink-muted">{place}</p>
                  <p className="text-sm text-ink-muted">
                    {l.status === 'expired' ? 'Expirou em' : 'expira em'} {formatDate(l.expires_at)}
                  </p>
                  <Actions listing={l} busy={busy} mayPublish={mayPublish} onRenew={handleRenew} onAsk={setPending}
                    onStatus={(x, status) => void run(x.id, () => listingsApi.setStatus(x.id, status))} />
                </div>
              </li>
            )
          })}
        </ul>
      )}
      {moreError && <p className="text-center text-sm text-danger mt-3">Não foi possível carregar mais anúncios.</p>}
      {hasMore && (
        <button onClick={loadMore} disabled={loadingMore}
          className={`${buttonClass('secondary')} ${buttonDisabled} mt-4 w-full sm:mx-auto sm:flex sm:w-auto sm:px-8`}>
          {loadingMore ? 'Carregando mais...' : 'Carregar mais'}
        </button>
      )}
      {pending && (
        <ConfirmDialog
          title={pending.kind === 'close' ? `Marcar como ${closeLabel(pending.listing.category, pending.listing.purpose).toLowerCase()}?` : 'Remover anúncio?'}
          message={pending.kind === 'close' ? closeConfirm(pending.listing) : `Remover o anúncio "${pending.listing.title}"?`}
          confirmLabel={pending.kind === 'close' ? closeLabel(pending.listing.category, pending.listing.purpose) : 'Remover'}
          danger={pending.kind === 'remove'}
          onConfirm={confirmPending}
          onCancel={() => setPending(null)} />
      )}
    </>
  )
}

const SECTIONS = [
  { id: 'anuncios', label: 'Meus anúncios' },
  { id: 'destaques', label: 'Meus destaques' },
  { id: 'denuncias', label: 'Denúncias' },
] as const
type SectionId = (typeof SECTIONS)[number]['id']

// Meu painel: Meus anúncios (padrão, também em /my-listings), Meus destaques (?secao=destaques) e Denúncias (?secao=denuncias).
// A seção já aberta continua montada (escondida) ao trocar de aba, para não perder filtro, páginas
// carregadas e avisos; Destaques e Denúncias só são montados (e só pede dados) na primeira vez que é aberta.
export default function MyListingsPage() {
  const [params, setParams] = useSearchParams()
  const secao = params.get('secao')
  const active: SectionId = secao === 'denuncias' || secao === 'destaques' ? secao : 'anuncios'
  const [visited, setVisited] = useState<Record<SectionId, boolean>>({ anuncios: active === 'anuncios', destaques: active === 'destaques', denuncias: active === 'denuncias' })
  if (!visited[active]) setVisited({ ...visited, [active]: true })
  const refs = useRef<Record<string, HTMLButtonElement | null>>({})

  const go = (id: SectionId) => setParams(id === 'anuncios' ? {} : { secao: id })
  // Setas, Home e End andam entre as abas (WAI-ARIA, ativação automática), como em Minha conta.
  const onKeyDown = (e: KeyboardEvent) => {
    const i = SECTIONS.findIndex(t => t.id === active)
    const target = {
      ArrowRight: SECTIONS[(i + 1) % SECTIONS.length],
      ArrowLeft: SECTIONS[(i - 1 + SECTIONS.length) % SECTIONS.length],
      Home: SECTIONS[0],
      End: SECTIONS[SECTIONS.length - 1],
    }[e.key]
    if (!target) return
    e.preventDefault()
    go(target.id)
    refs.current[target.id]?.focus()
  }

  return (
    <Layout width="lista">
      <h1 className="text-2xl sm:text-3xl font-bold text-ink mb-4">Meu painel</h1>
      <div role="tablist" aria-label="Seções do painel" onKeyDown={onKeyDown} className="flex gap-1 mb-6 border-b border-line">
        {SECTIONS.map(t => (
          <button key={t.id} type="button" role="tab" id={`aba-${t.id}`} aria-selected={active === t.id}
            aria-controls={`painel-${t.id}`} tabIndex={active === t.id ? 0 : -1} onClick={() => go(t.id)}
            ref={el => { refs.current[t.id] = el }}
            className={`min-h-11 px-4 text-sm font-medium border-b-2 -mb-px transition-colors duration-fast ${focusRing} ${active === t.id ? 'border-primary text-primary' : 'border-transparent text-ink-muted hover:text-ink'}`}>
            {t.label}
          </button>
        ))}
      </div>
      {SECTIONS.map(t => (
        <section key={t.id} role="tabpanel" id={`painel-${t.id}`} aria-labelledby={`aba-${t.id}`} hidden={active !== t.id}>
          {visited[t.id] && (t.id === 'anuncios' ? <ListingsSection /> : t.id === 'destaques' ? <MyHighlights /> : <MyReports />)}
        </section>
      ))}
    </Layout>
  )
}
