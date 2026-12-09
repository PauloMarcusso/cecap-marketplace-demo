import { type KeyboardEvent, type ReactNode, useEffect, useRef } from 'react'
import { useSearchParams } from 'react-router-dom'
import Layout from '../components/Layout'
import AdminHistory from '../components/admin/AdminHistory'
import AdminOverview from '../components/admin/AdminOverview'
import HighlightAdmin from '../components/admin/HighlightAdmin'
import ListingModeration from '../components/admin/ListingModeration'
import NeighborhoodAdmin from '../components/admin/NeighborhoodAdmin'
import ReportQueue from '../components/admin/ReportQueue'
import UserAdmin from '../components/admin/UserAdmin'
import { focusRing } from '../lib/ui'
import { useOpenReportsStore } from '../store/openReportsStore'
import { usePendingHighlightsStore } from '../store/pendingHighlightsStore'

interface AdminTab { id: string; label: string; render: () => ReactNode }

// Abas do painel, na ordem da spec (Visão geral, Denúncias, Anúncios, Usuários, Bairros,
// Histórico). Uma aba nova é uma entrada nesta lista: o resto do painel não muda.
const TABS: AdminTab[] = [
  { id: 'visao-geral', label: 'Visão geral', render: () => <AdminOverview /> },
  { id: 'denuncias', label: 'Denúncias', render: () => <ReportQueue /> },
  { id: 'anuncios', label: 'Anúncios', render: () => <ListingModeration /> },
  { id: 'destaques', label: 'Destaques', render: () => <HighlightAdmin /> },
  { id: 'usuarios', label: 'Usuários', render: () => <UserAdmin /> },
  { id: 'bairros', label: 'Bairros', render: () => <NeighborhoodAdmin /> },
  { id: 'historico', label: 'Histórico', render: () => <AdminHistory /> },
]

export default function AdminPage() {
  // A aba fica no endereço (`?aba=`), para recarregar e voltar do navegador manterem a aba.
  const [searchParams, setSearchParams] = useSearchParams()
  const active = TABS.find(t => t.id === searchParams.get('aba')) ?? TABS[0]
  const tabRefs = useRef<Record<string, HTMLButtonElement | null>>({})
  // O número de denúncias abertas (o mesmo do menu do cabeçalho) aparece na aba Denúncias.
  const openReports = useOpenReportsStore(s => s.open) ?? 0
  // Pedidos de destaque aguardando aprovação, na aba Destaques (mesma bolinha das denúncias).
  const pendingHighlights = usePendingHighlightsStore(s => s.pending) ?? 0
  const refreshPending = usePendingHighlightsStore(s => s.refresh)
  useEffect(() => { void refreshPending() }, [refreshPending])

  const select = (tab: AdminTab) => {
    if (tab.id === active.id) return
    // Os filtros são de cada aba: trocar de aba começa sem os da anterior.
    setSearchParams({ aba: tab.id })
  }

  // Setas, Home e End andam entre as abas (padrão WAI-ARIA de abas com ativação automática).
  const onKeyDown = (e: KeyboardEvent) => {
    const i = TABS.indexOf(active)
    const target = {
      ArrowRight: TABS[(i + 1) % TABS.length],
      ArrowLeft: TABS[(i - 1 + TABS.length) % TABS.length],
      Home: TABS[0],
      End: TABS[TABS.length - 1],
    }[e.key]
    if (!target) return
    e.preventDefault()
    select(target)
    tabRefs.current[target.id]?.focus()
  }

  return (
    <Layout width="lista">
      <div className="mb-6 space-y-1">
        <h1 className="text-2xl sm:text-3xl font-bold text-ink">Painel admin</h1>
        <p className="text-base text-ink-muted">Moderação, contas, bairros e o histórico do que foi feito.</p>
      </div>
      {/* No celular as abas rolam na horizontal dentro desta faixa (a página não rola); o degradê
          à direita avisa que há mais abas. Em telas largas todas cabem e o degradê some. */}
      <div className="relative -mx-4 mb-6 px-4 sm:mx-0 sm:px-0">
      <div role="tablist" aria-label="Seções do painel" onKeyDown={onKeyDown}
        className="flex gap-1 overflow-x-auto overscroll-x-contain rounded-control bg-neutral-100 p-1 pr-8 ring-1 ring-inset ring-line [scrollbar-width:none] [&::-webkit-scrollbar]:hidden md:inline-flex md:pr-1">
        {TABS.map(tab => {
          const selected = tab.id === active.id
          return (
            <button key={tab.id} type="button" role="tab" id={`aba-${tab.id}`}
              aria-controls={selected ? `painel-${tab.id}` : undefined}
              aria-selected={selected} tabIndex={selected ? 0 : -1} onClick={() => select(tab)}
              ref={el => { tabRefs.current[tab.id] = el }}
              className={`flex flex-shrink-0 items-center gap-2 whitespace-nowrap rounded-[0.5rem] px-3.5 py-2 text-sm font-medium transition-colors duration-fast ${focusRing} ${
                selected ? 'bg-surface text-ink shadow-sm ring-1 ring-line' : 'text-ink-muted hover:text-ink'
              }`}>
              {tab.label}
              {tab.id === 'denuncias' && openReports > 0 && (
                <span className="min-w-[1.25rem] rounded-full bg-danger px-1.5 text-center text-xs font-semibold text-white tabular-nums">
                  {openReports} <span className="sr-only">{openReports === 1 ? 'aberta' : 'abertas'}</span>
                </span>
              )}
              {tab.id === 'destaques' && pendingHighlights > 0 && (
                <span className="min-w-[1.25rem] rounded-full bg-danger px-1.5 text-center text-xs font-semibold text-white tabular-nums">
                  {pendingHighlights} <span className="sr-only">{pendingHighlights === 1 ? 'pedido aguardando' : 'pedidos aguardando'}</span>
                </span>
              )}
            </button>
          )
        })}
      </div>
        <div aria-hidden="true" className="pointer-events-none absolute right-4 top-0 bottom-0 w-8 rounded-r-control bg-gradient-to-l from-neutral-100 to-transparent sm:right-0 md:hidden" />
      </div>
      {/* Só o painel ativo é montado; por isso só a aba ativa tem aria-controls. */}
      <section role="tabpanel" tabIndex={0} id={`painel-${active.id}`} aria-labelledby={`aba-${active.id}`}>
        {active.render()}
      </section>
    </Layout>
  )
}
