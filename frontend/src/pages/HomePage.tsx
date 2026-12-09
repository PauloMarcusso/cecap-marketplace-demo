import { type FormEvent, useCallback, useEffect, useId, useRef, useState } from 'react'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import { isAxiosError } from 'axios'
import { listingsApi } from '../api/listings'
import type { Category, Listing, PropertyType, Purpose } from '../api/types'
import HighlightCarousel from '../components/HighlightCarousel'
import Layout from '../components/Layout'
import ListingCard from '../components/ListingCard'
import { apiErrorField, apiErrorMessage } from '../lib/apiError'
import { neighborhoodLabel, PROPERTY_TYPE_LABEL, PURPOSE_LABEL } from '../lib/format'
import { canPublish } from '../lib/publish'
import { FEED_SCOPES, type FeedScope, readFeedScope, saveFeedScope } from '../lib/feedScope'
import { LONG_QUERY_MESSAGE, MAX_QUERY, MIN_QUERY, SEARCH_DELAY_MS } from '../lib/search'
import { buttonClass, cardBody, cardMedia, cardShell, focusRing, skeletonCounts } from '../lib/ui'
import Skeleton from '../components/Skeleton'
import { useAuthStore, useIsAuthenticated } from '../store/authStore'

const CATEGORIES: { value: Category | ''; label: string }[] = [
  { value: '', label: 'Todas' },
  { value: 'sale', label: 'Venda' },
  { value: 'giveaway', label: 'Desapego' },
  { value: 'service', label: 'Serviço' },
  { value: 'wanted', label: 'Procuro' },
  { value: 'rent', label: 'Aluguel' },
  { value: 'property', label: 'Imóveis' },
]

// Filtros secundários, só com o chip Imóveis.
const PURPOSES = Object.keys(PURPOSE_LABEL) as Purpose[]
const PROPERTY_TYPES = Object.keys(PROPERTY_TYPE_LABEL) as PropertyType[]

// Chip de filtro (visual da #20): o selecionado fica preenchido, com ícone de check e aria-pressed.
function FilterChip({ selected, onClick, children }: { selected: boolean; onClick: () => void; children: string }) {
  return (
    <button type="button" aria-pressed={selected} onClick={onClick}
      className={`flex-shrink-0 inline-flex min-h-10 items-center gap-1.5 rounded-full border px-4 text-sm font-medium transition duration-fast ${focusRing} ${
        selected
          ? 'bg-primary text-white border-primary shadow-sm'
          : 'bg-surface text-ink border-line hover:border-line-strong hover:bg-neutral-50'
      }`}>
      {selected && (
        <svg aria-hidden="true" viewBox="0 0 24 24" className="w-4 h-4" fill="none" stroke="currentColor"
          strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
          <path d="m5 12 5 5L19 7" />
        </svg>
      )}
      {children}
    </button>
  )
}

// Controle segmentado do alcance ("onde"): um só grupo de três opções, diferente dos chips de
// categoria ("o quê"). aria-pressed marca a escolhida; alvo de 44 px de altura.
function ScopeSegment({ selected, onClick, children }: { selected: boolean; onClick: () => void; children: string }) {
  return (
    <button type="button" aria-pressed={selected} onClick={onClick}
      className={`flex-1 min-h-11 rounded-[0.5rem] px-3 py-2 text-sm sm:px-4 sm:whitespace-nowrap transition duration-fast ${focusRing} ${
        selected ? 'bg-surface text-ink font-semibold shadow-sm ring-1 ring-line' : 'text-ink-muted font-medium hover:text-ink'
      }`}>
      {selected && (
        <svg aria-hidden="true" viewBox="0 0 24 24" className="mr-1 inline-block w-4 h-4 align-text-bottom" fill="none"
          stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
          <path d="m5 12 5 5L19 7" />
        </svg>
      )}
      {children}
    </button>
  )
}

// Marca, no estado do histórico, a entrada criada pela digitação (não pelo Enter nem por um link).
// `fromFeed`: ela foi criada a partir do feed sem busca, que é então a entrada anterior.
type TypedEntry = { typedSearch: true; fromFeed: boolean }
function isTypedEntry(state: unknown): state is TypedEntry {
  return typeof state === 'object' && state !== null && (state as { typedSearch?: unknown }).typedSearch === true
}

// Frase do estado vazio conforme a busca, o alcance e a categoria.
function emptyMessage(scope: FeedScope | undefined, hasCategory: boolean, query: string): string {
  const start = query ? `Nada encontrado para "${query}"` : 'Ainda não há anúncios'
  const base = hasCategory ? `${start} nesta categoria` : start
  if (scope === 'bairro') return `${base} no seu bairro.`
  if (scope === 'vizinhos') return `${base} no seu bairro nem nos vizinhos.`
  return `${base}.`
}

// A API recusou o alcance (400 no campo `scope`): sem login ou sem bairro no cadastro.
function isScopeRefusal(err: unknown): boolean {
  return isAxiosError(err) && err.response?.status === 400 && apiErrorField(err) === 'scope'
}

// A API recusou a busca (400 no campo `q`, ex.: link com `?q=a`): devolve a mensagem dela.
function queryRefusal(err: unknown): string | null {
  if (!isAxiosError(err) || err.response?.status !== 400 || apiErrorField(err) !== 'q') return null
  return apiErrorMessage(err, 'Busca inválida')
}

const secondaryButton = buttonClass('secondary')

// Esqueleto no formato do ListingCard: mídia 4:3 + título, preço e "categoria · bairro".
// `className` controla em que larguras ele aparece (ver skeletonVisibility).
function CardSkeleton({ className }: { className: string }) {
  return (
    <div data-testid="card-skeleton" aria-hidden="true"
      className={`${cardShell} ${className}`}>
      <div data-testid="card-skeleton-media" className={`${cardMedia} animate-pulse motion-reduce:animate-none`} />
      {/* Cada barra fica numa caixa com a altura de linha do texto do ListingCard (título, preço,
          categoria e data), para o esqueleto ter a mesma altura do card e a grade não pular ao carregar. */}
      <div className={cardBody}>
        <div className="h-[1.375rem] flex items-center"><Skeleton className="h-4 w-4/5" /></div>
        <div className="h-7 flex items-center"><Skeleton className="h-5 w-1/2" /></div>
        <div className="h-5 flex items-center"><Skeleton className="h-3 w-2/3" /></div>
        <div className="h-5 pt-1 flex items-center"><Skeleton className="h-2.5 w-1/3" /></div>
      </div>
    </div>
  )
}

export default function HomePage() {
  const isAuthenticated = useIsAuthenticated()
  const userId = useAuthStore(s => s.user?.id)
  const neighborhoodId = useAuthStore(s => s.user?.neighborhood_id)
  const neighborhoodName = useAuthStore(s => s.user?.neighborhood_name)
  const neighborhoodKind = useAuthStore(s => s.user?.neighborhood_kind)
  const mayPublish = useAuthStore(s => canPublish(s.user))
  // Mesmo rótulo dos cards ("Cunha (cidade toda)"), com o nome do bairro ligado à conta.
  const myNeighborhood = neighborhoodLabel({ neighborhood_name: neighborhoodName, neighborhood_kind: neighborhoodKind })
  // Alcance escolhido, lembrado no aparelho. Só vale com sessão e bairro ligado (`neighborhood_id`):
  // sem login, numa conta sem bairro ligado (a API recusaria o `scope`) ou numa sessão guardada
  // antes dos campos novos (até o /me ser recarregado), o feed é "Todos" (sem `scope`) e o seletor
  // não aparece. A escolha guardada continua lá e volta a valer quando houver bairro.
  const [chosenScope, setChosenScope] = useState<FeedScope>(readFeedScope)
  // Usuário cujo alcance a API recusou (400 em `scope`): para ele a Home fica em "Todos",
  // em vez de repetir uma requisição que sempre falha.
  const [scopeRefusedFor, setScopeRefusedFor] = useState<string | null>(null)
  const scope = isAuthenticated && neighborhoodId && scopeRefusedFor !== userId ? chosenScope : undefined
  const [category, setCategory] = useState<Category | ''>('')
  // Finalidade e tipo só existem em Imóveis: sair dele limpa os dois (ver chooseCategory).
  const [purpose, setPurpose] = useState<Purpose | ''>('')
  const [propertyType, setPropertyType] = useState<PropertyType | ''>('')
  const chooseCategory = (c: Category | '') => {
    // Tocar de novo na categoria já escolhida não muda nada (e não apaga os filtros).
    if (c === category) return
    setCategory(c)
    setPurpose('')
    setPropertyType('')
  }
  // A busca vive só no endereço (`?q=`), para poder ser compartilhada; não é guardada no
  // aparelho, diferente do alcance. Vazio ou só espaços é o mesmo que não buscar.
  const [searchParams, setSearchParams] = useSearchParams()
  const navigate = useNavigate()
  const location = useLocation()
  // Marca da entrada atual, quando ela foi criada pela digitação (ver applySearch).
  const typedEntry = isTypedEntry(location.state) ? location.state : null
  const query = (searchParams.get('q') ?? '').trim()
  // Texto do campo. Vale depois de uma pausa na digitação (SEARCH_DELAY_MS) ou na hora, com Enter.
  const [draft, setDraft] = useState(query)
  // Aviso junto ao campo: busca longa demais, ou a recusa da API para a busca do endereço.
  const [queryError, setQueryError] = useState<string | null>(null)
  // Apagar o campo pediu para voltar ao feed sem busca (navigate(-1), que chega um instante depois):
  // o que a pessoa digitar nesse meio-tempo fica no campo.
  const [returningToFeed, setReturningToFeed] = useState(false)
  // O campo acompanha o endereço (voltar no navegador, link compartilhado, "Limpar busca"). Quando o
  // endereço só reflete o que já está no campo (a busca da pausa grava o texto aparado), o campo
  // fica como está: senão o espaço recém-digitado em "bicicleta " sumiria no meio da digitação.
  const [syncedQuery, setSyncedQuery] = useState(query)
  if (syncedQuery !== query) {
    setSyncedQuery(query)
    if (returningToFeed) setReturningToFeed(false)
    else if (draft.trim() !== query) setDraft(query)
    setQueryError(null)
  }
  const searchHintId = useId()
  const [page, setPage] = useState(1) // última página carregada com sucesso
  const [items, setItems] = useState<Listing[]>([])
  const [hasMore, setHasMore] = useState(false)
  // A API completou "Meu bairro" com anúncios dos vizinhos: a Home avisa.
  const [completed, setCompleted] = useState(false)
  // Página sendo carregada (null = nenhuma). Começa em 1: a primeira carga da Home.
  const [loadingPage, setLoadingPage] = useState<number | null>(1)
  const loading = loadingPage !== null
  // Página cuja requisição falhou (null = sem erro): "Tentar de novo" repete exatamente ela.
  const [failedPage, setFailedPage] = useState<number | null>(null)
  // Só a requisição mais recente atualiza a tela: cada load descarta as anteriores (ex.: troca de categoria).
  const requestId = useRef(0)
  const barRef = useRef<HTMLDivElement>(null)

  const load = useCallback((sc: FeedScope | undefined, cat: Category | '', pu: Purpose | '', pt: PropertyType | '', q: string, p: number) => {
    const id = ++requestId.current
    setLoadingPage(p)
    setFailedPage(null)
    // Nova busca, categoria ou alcance: um aviso de busca anterior não vale mais.
    if (p === 1) setQueryError(null)
    // Na recarga da primeira página, a lista anterior (com o aviso de vizinhos) fica na tela,
    // esmaecida, até a nova chegar e tomar o lugar dela.
    listingsApi.feed({ scope: sc, category: cat || undefined, purpose: pu || undefined, property_type: pt || undefined, q: q || undefined, page: p })
      .then(data => {
        if (id !== requestId.current) return
        setItems(prev => (p === 1 ? data.items : [...prev, ...data.items]))
        setHasMore(data.has_more)
        if (p === 1) setCompleted(data.completed_with_neighbors === true)
        setPage(p) // só avança depois de carregar: após erro, "Tentar de novo" repete a mesma página
      })
      .catch(err => {
        if (id !== requestId.current) return
        if (p === 1) {
          // A nova lista falhou: a anterior sai, para não deixar na tela itens, paginação
          // e aviso de outra categoria ou busca.
          setItems([])
          setHasMore(false)
          setCompleted(false)
          setPage(1)
        }
        const refusal = q ? queryRefusal(err) : null
        if (sc && isScopeRefusal(err)) setScopeRefusedFor(useAuthStore.getState().user?.id ?? null)
        else if (refusal) setQueryError(refusal)
        else setFailedPage(p)
      })
      .finally(() => id === requestId.current && setLoadingPage(null))
  }, [])

  useEffect(() => { load(scope, category, purpose, propertyType, query, 1) }, [scope, category, purpose, propertyType, query, load])

  // Grava (ou tira) o `q` do endereço, preservando os outros parâmetros; o efeito acima recarrega.
  // `replace` troca a entrada atual do histórico em vez de criar outra; `state` vai junto com ela.
  const setQuery = (q: string, options: { replace?: boolean; state?: unknown } = {}) => {
    setSearchParams(prev => {
      const next = new URLSearchParams(prev)
      if (q) next.set('q', q)
      else next.delete('q')
      return next
    }, options)
  }

  // Aplica o texto do campo: busca (vazio = sem busca), avisa se for longo demais e, com uma letra só,
  // não faz nada, sem aviso (a pessoa ainda está digitando; a lista atual fica). O mesmo texto do
  // endereço não faz nada: nem outra entrada no histórico, nem trocar a recusa da API pelo aviso.
  //
  // Histórico: Enter (`typing` falso) cria sempre uma entrada nova, como antes. A digitação cria no
  // máximo uma entrada por busca: a primeira pausa cria uma entrada nova, marcada (TypedEntry), e as
  // pausas seguintes trocam essa entrada; assim o voltar leva ao que havia antes de digitar (o feed
  // sem busca ou uma busca feita com Enter). Apagar o campo:
  // - numa entrada marcada que saiu do feed sem busca, volta a ele (sem empilhar outro feed igual);
  // - numa entrada marcada que saiu de outra busca, a troca pelo feed sem busca;
  // - numa busca do Enter ou de um link, cria uma entrada nova, como "Limpar busca" sempre fez.
  const applySearch = (text: string, typing: boolean) => {
    const q = text.trim()
    if (q === query) return
    const length = [...q].length
    if (q && length < MIN_QUERY) return
    if (length > MAX_QUERY) {
      setQueryError(LONG_QUERY_MESSAGE)
      return
    }
    setQueryError(null)
    if (!typing) setQuery(q)
    else if (q && typedEntry) setQuery(q, { replace: true, state: typedEntry })
    else if (q) setQuery(q, { state: { typedSearch: true, fromFeed: !query } satisfies TypedEntry })
    else if (typedEntry?.fromFeed) {
      setReturningToFeed(true)
      navigate(-1)
    } else setQuery('', { replace: typedEntry !== null })
  }

  // Busca da pausa: roda SEARCH_DELAY_MS depois da última mudança no campo, como o useCEP. Toda
  // mudança no campo ou no endereço (voltar, logo, a própria busca) cancela a espera e começa outra
  // com os valores atuais; com o campo igual ao endereço, ela não faz nada.
  useEffect(() => {
    const timer = setTimeout(() => applySearch(draft, true), SEARCH_DELAY_MS)
    return () => clearTimeout(timer)
    // applySearch muda a cada render; o que ela lê muda junto com o campo ou o endereço.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [draft, location.key])

  const changeDraft = (text: string) => {
    setDraft(text)
    setQueryError(null)
  }

  // Enter busca na hora, numa entrada nova do histórico, como antes.
  const submitSearch = (e: FormEvent) => {
    e.preventDefault()
    applySearch(draft, false)
  }

  // Mesmo caminho de apagar o campo e esperar a pausa, só que na hora.
  const clearSearch = () => {
    setDraft('')
    applySearch('', true)
  }

  const chooseScope = (sc: FeedScope) => {
    setChosenScope(sc)
    saveFeedScope(sc)
  }

  // No celular a barra de filtros rola: mantém o chip selecionado à vista. Mexe só no
  // scrollLeft da barra (scrollIntoView também rolaria a página na vertical, deixando a
  // barra embaixo do cabeçalho fixo) e respeita o scroll-padding, que deixa o degradê livre.
  useEffect(() => {
    const bar = barRef.current
    const chip = bar?.querySelector<HTMLElement>('[aria-pressed="true"]')
    if (!bar || !chip) return
    const style = getComputedStyle(bar)
    const padLeft = parseFloat(style.scrollPaddingLeft) || 0
    const padRight = parseFloat(style.scrollPaddingRight) || 0
    const b = bar.getBoundingClientRect()
    const c = chip.getBoundingClientRect()
    if (c.left < b.left + padLeft) bar.scrollLeft += c.left - b.left - padLeft
    else if (c.right > b.right - padRight) bar.scrollLeft += c.right - b.right + padRight
  }, [category])

  const error = failedPage !== null
  // Recarga da primeira página com uma lista na tela: ela fica esmaecida e inerte (sem clique,
  // toque nem foco), sem esqueletos. Esqueletos só sem lista (primeira carga) e no "Carregar mais".
  const reloading = loadingPage === 1 && items.length > 0
  const showSkeletons = loading && !reloading
  // Com a busca recusada, o aviso fica junto ao campo, sem o estado vazio.
  const wholeFeed = category === '' && !query
  const propertyFiltered = purpose !== '' || propertyType !== ''
  const empty = !loading && !error && !queryError && items.length === 0
  // Primeira carga: 2 linhas de esqueletos; "Carregar mais": fecha a linha atual e mais uma.
  // Com a API completando "Meu bairro", os anúncios do bairro e os dos vizinhos ficam em blocos. A
  // separação compara `neighborhood_id` com o da conta (nunca o nome); a ordem da API fica dentro de
  // cada bloco. Sem anúncio de vizinho, não há blocos.
  const ownItems = items.filter(l => !!neighborhoodId && l.neighborhood_id === neighborhoodId)
  const neighborItems = items.filter(l => !neighborhoodId || l.neighborhood_id !== neighborhoodId)
  const split = completed && scope === 'bairro' && neighborItems.length > 0
  const blocks: { key: string; title?: string; items: Listing[] }[] = split
    ? [
        ...(ownItems.length > 0 ? [{ key: 'bairro', title: myNeighborhood ? `Em ${myNeighborhood}` : 'No seu bairro', items: ownItems }] : []),
        { key: 'vizinhos', title: 'Nos bairros vizinhos', items: neighborItems },
      ]
    : [{ key: 'feed', items }]
  const gridClass = 'grid grid-cols-2 md:grid-cols-3 lg:grid-cols-4 gap-3 sm:gap-4 [&>*]:min-w-0'
  const skeletons = skeletonCounts(blocks[blocks.length - 1].items.length, items.length === 0 ? 2 : 1)
  const skeletonTotal = Math.max(skeletons[2], skeletons[3], skeletons[4])
  // Cada esqueleto aparece só nas larguras em que cabe na conta (2, 3 ou 4 colunas).
  const skeletonVisibility = (i: number) => [
    i < skeletons[2] ? '' : 'hidden',
    i < skeletons[3] ? 'md:block' : 'md:hidden',
    i < skeletons[4] ? 'lg:block' : 'lg:hidden',
  ].join(' ')

  return (
    <Layout width="lista">
      <div className="space-y-5">
        {/* Abertura: proposta de valor, busca e, para o visitante, uma só ação principal. Compacta para
            não atrasar a chegada aos anúncios (brief §5); logado, só o título e a busca. */}
        <section className={`relative overflow-hidden rounded-sheet border border-line bg-surface ${isAuthenticated ? 'px-4 py-5 sm:px-6' : 'px-5 py-6 sm:px-10 sm:py-10'}`}>
          <div aria-hidden="true" className="pointer-events-none absolute inset-0 bg-gradient-to-br from-primary-light via-surface to-surface" />
          <div aria-hidden="true" className="pointer-events-none absolute -right-10 top-0 hidden h-full w-72 bg-cecap-lines opacity-60 [mask-image:linear-gradient(to_left,black,transparent)] sm:block" />
          <div className="relative max-w-2xl space-y-4">
            <div className="space-y-2">
              <h1 className={`font-bold text-ink ${isAuthenticated ? 'text-2xl sm:text-3xl' : 'text-3xl sm:text-5xl'}`}>Entre vizinhos, tudo fica mais perto.</h1>
              <p className={`text-ink-muted ${isAuthenticated ? 'text-base' : 'text-base sm:text-lg'}`}>Produtos, serviços e desapegos perto de você.</p>
            </div>

        <form role="search" onSubmit={submitSearch} className="space-y-1">
          <div className="flex gap-2">
            <div className="relative min-w-0 flex-1">
              <svg aria-hidden="true" viewBox="0 0 24 24" className="pointer-events-none absolute left-3 top-1/2 h-5 w-5 -translate-y-1/2 text-ink-muted"
                fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                <circle cx="11" cy="11" r="6.5" /><path d="m20 20-4-4" />
              </svg>
              <input type="search" value={draft} aria-label="Buscar anúncios"
                placeholder="Buscar anúncios"
                aria-describedby={queryError ? searchHintId : undefined}
                aria-invalid={queryError ? true : undefined}
                onChange={e => changeDraft(e.target.value)}
                className="block w-full min-h-12 rounded-control border border-line-strong bg-surface pl-10 pr-3 text-base text-ink placeholder:text-ink-muted shadow-sm outline-none transition-colors duration-fast hover:border-ink-muted focus:border-primary focus:ring-[3px] focus:ring-primary/25 aria-[invalid=true]:border-danger" />
            </div>
            <button type="submit" className={`${buttonClass('secondary', 'lg')} px-4 sm:px-6`}>
              Buscar
            </button>
          </div>
          {/* O aviso fica sempre montado (vazio sem erro): leitores de tela só anunciam um
              role="alert" que já existia quando o texto muda. */}
          <div className="flex items-start justify-between gap-2">
            <p id={searchHintId} role="alert" className="text-sm text-danger">{queryError}</p>
            {query && (
              <button type="button" onClick={clearSearch}
                className={`flex-shrink-0 text-sm font-medium text-primary hover:underline rounded ${focusRing}`}>
                Limpar busca
              </button>
            )}
          </div>
        </form>

            {!isAuthenticated && (
              <aside aria-label="Como funciona" className="flex flex-col gap-3 pt-1 sm:flex-row sm:items-center sm:gap-4">
                <Link to="/register" className={`${buttonClass('primary', 'lg')} sm:flex-shrink-0`}>Criar conta</Link>
                <p className="text-sm text-ink-muted">
                  O CEP define o seu bairro. Crie sua conta para ver contatos e anunciar perto de você.
                </p>
              </aside>
            )}
          </div>
        </section>

        {/* Destaques ("Patrocinado"): abaixo da busca, acima dos filtros. O espaço logo abaixo fica livre
            para a futura faixa "Lojas do bairro". */}
        <HighlightCarousel userId={userId} />

        {scope && (
          <div role="group" aria-label="Alcance"
            className="flex gap-1 rounded-control bg-neutral-100 p-1 ring-1 ring-inset ring-line sm:inline-flex">
            {FEED_SCOPES.map(s => (
              <ScopeSegment key={s.value} selected={scope === s.value} onClick={() => chooseScope(s.value)}>
                {s.label}
              </ScopeSegment>
            ))}
          </div>
        )}

        {/* -mx-4/px-4: no celular a barra rola até a borda da tela; o degradê à direita indica que há mais chips. */}
        <div className="relative -mx-4 sm:mx-0">
          {/* scroll-p*: o efeito acima para antes do degradê, sem deixar o chip selecionado coberto. */}
          <div ref={barRef} role="group" aria-label="Categoria" className="flex gap-2 overflow-x-auto px-4 pr-10 scroll-pl-4 scroll-pr-10 sm:px-0 sm:scroll-px-0 pb-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
            {CATEGORIES.map(c => (
              <FilterChip key={c.value} selected={category === c.value} onClick={() => chooseCategory(c.value)}>
                {c.label}
              </FilterChip>
            ))}
          </div>
          <div aria-hidden="true"
            className="pointer-events-none absolute inset-y-0 right-0 w-10 bg-gradient-to-l from-canvas sm:hidden" />
        </div>

        {category === 'property' && (
          <div className="space-y-2">
            <div role="group" aria-label="Finalidade" className="flex flex-wrap gap-2">
              <FilterChip selected={purpose === ''} onClick={() => setPurpose('')}>Qualquer finalidade</FilterChip>
              {PURPOSES.map(p => (
                <FilterChip key={p} selected={purpose === p} onClick={() => setPurpose(p)}>{PURPOSE_LABEL[p]}</FilterChip>
              ))}
            </div>
            <div role="group" aria-label="Tipo de imóvel" className="flex flex-wrap gap-2">
              <FilterChip selected={propertyType === ''} onClick={() => setPropertyType('')}>Qualquer tipo</FilterChip>
              {PROPERTY_TYPES.map(t => (
                <FilterChip key={t} selected={propertyType === t} onClick={() => setPropertyType(t)}>{PROPERTY_TYPE_LABEL[t]}</FilterChip>
              ))}
            </div>
          </div>
        )}

        <h2 className="sr-only">Anúncios</h2>
        {/* A lista na tela e o aviso dela: na recarga, ficam juntos esmaecidos e inertes (sem clique,
            toque nem foco) até a nova lista chegar. */}
        <div inert={reloading} data-testid="feed-results" className={`space-y-4 ${reloading ? 'opacity-50' : ''}`}>
          {/* O aviso é da lista na tela (a API só completa em "Meu bairro"), não do alcance recém-escolhido;
              sem alcance (saiu da conta) ele não vale mais. */}
          {completed && scope && (
            <p className="rounded-card border border-primary-soft bg-primary-light px-4 py-3 text-sm text-ink">
              Poucos anúncios {myNeighborhood ? `em ${myNeighborhood}` : 'no seu bairro'}. Mostrando também bairros vizinhos.
            </p>
          )}
          <div aria-busy={loading} className="space-y-6">
            {blocks.map(b => {
              const last = b === blocks[blocks.length - 1]
              const grid = (
                <div className={gridClass}>
                  {b.items.map(l => <ListingCard key={l.id} listing={l} />)}
                  {last && showSkeletons && Array.from({ length: skeletonTotal }, (_, i) => <CardSkeleton key={i} className={skeletonVisibility(i)} />)}
                </div>
              )
              return b.title ? (
                <section key={b.key} aria-labelledby={`bloco-${b.key}`} className="space-y-3">
                  <h3 id={`bloco-${b.key}`} className="text-xl font-semibold text-ink">{b.title}</h3>
                  {grid}
                </section>
              ) : <div key={b.key}>{grid}</div>
            })}
          </div>
        </div>
        {/* Sempre montada: leitores de tela só anunciam mudanças numa região viva que já existia. */}
        <p role="status" className="sr-only">{loading ? 'Carregando anúncios' : ''}</p>

        {empty && (
          <div data-testid="feed-empty" className="mx-auto max-w-md py-12 text-center space-y-4">
            <span aria-hidden="true" className="mx-auto grid h-14 w-14 place-items-center rounded-full bg-surface text-primary shadow-sm ring-1 ring-line">
              <svg viewBox="0 0 24 24" className="h-7 w-7" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
                <circle cx="11" cy="11" r="6" /><path d="m20 20-4.5-4.5" />
              </svg>
            </span>
            <p className="text-lg font-semibold text-ink">{emptyMessage(scope, category !== '', query)}</p>
            {wholeFeed && (
              <div className="space-y-2">
                <p className="text-ink-muted">{scope === 'bairro' || scope === 'vizinhos'
                  ? 'Seja o primeiro a anunciar no seu bairro.' : 'Seja o primeiro a anunciar.'}</p>
                {/* Visitante vai ao login pela rota protegida; logado sem cadastro completo não vê o botão
                    (a API recusaria), como o "+ Anunciar" do cabeçalho. */}
                {(!isAuthenticated || mayPublish) && (
                  <Link to="/listings/new" className={buttonClass('primary')}>Anunciar</Link>
                )}
              </div>
            )}
            {(scope === 'bairro' || scope === 'vizinhos' || category !== '' || query) && (
              <div className="flex flex-wrap justify-center gap-2">
                {scope === 'bairro' && (
                  <button type="button" onClick={() => chooseScope('vizinhos')}
                    className={`${secondaryButton} px-4`}>
                    Ver bairros vizinhos
                  </button>
                )}
                {scope === 'vizinhos' && (
                  <button type="button" onClick={() => chooseScope('todos')}
                    className={`${secondaryButton} px-4`}>
                    Ver todos
                  </button>
                )}
                {propertyFiltered && (
                  <button type="button" onClick={() => { setPurpose(''); setPropertyType('') }}
                    className={`${secondaryButton} px-4`}>
                    Ver todos os imóveis
                  </button>
                )}
                {category !== '' && (
                  <button type="button" onClick={() => chooseCategory('')}
                    className={`${secondaryButton} px-4`}>
                    Ver todas as categorias
                  </button>
                )}
                {query && (
                  <button type="button" onClick={clearSearch}
                    className={`${secondaryButton} px-4`}>
                    Limpar busca
                  </button>
                )}
              </div>
            )}
          </div>
        )}

        {error && (
          <div className="mx-auto max-w-md rounded-card border border-line bg-surface px-6 py-8 text-center space-y-3">
            <p className="text-lg font-semibold text-ink">Não foi possível carregar os anúncios.</p>
            <p className="text-sm text-ink-muted">Confira sua conexão e tente de novo.</p>
            <button type="button" onClick={() => load(scope, category, purpose, propertyType, query, failedPage ?? 1)}
              className={buttonClass('primary')}>
              Tentar de novo
            </button>
          </div>
        )}

        {!loading && !error && hasMore && (
          <button type="button" onClick={() => load(scope, category, purpose, propertyType, query, page + 1)}
            className={`${secondaryButton} flex w-full sm:w-auto sm:mx-auto sm:px-8`}>
            Carregar mais
          </button>
        )}
      </div>
    </Layout>
  )
}
