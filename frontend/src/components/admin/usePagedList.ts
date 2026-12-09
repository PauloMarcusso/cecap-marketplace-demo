import { useEffect, useRef, useState } from 'react'

export interface PageResult<T> { items: T[]; has_more: boolean }

// Resultado da última carga, marcado com os filtros (`key`) e a página até onde vai.
interface Loaded<T> { key: string; page: number; items: T[]; hasMore: boolean; error: unknown }

// Lista paginada do painel admin ("Carregar mais"). `key` resume os filtros: quando muda, a lista
// volta para a página 1 e os itens dos filtros anteriores deixam de aparecer até a página nova
// chegar. `fetchPage` pode mudar a cada render; vale sempre a versão mais recente.
export function usePagedList<T extends { id: string }>(fetchPage: (page: number) => Promise<PageResult<T>>, key: string) {
  const fetchRef = useRef(fetchPage)
  useEffect(() => { fetchRef.current = fetchPage })

  // Página pedida para os filtros atuais; filtros diferentes voltam sempre para a 1 (inclusive
  // ao voltar a filtros em que já se tinha carregado mais). O ajuste durante o render faz o React
  // renderizar de novo na hora, já com a página 1.
  const [requested, setRequested] = useState({ key, page: 1 })
  if (requested.key !== key) setRequested({ key, page: 1 })
  const page = requested.page

  const [loaded, setLoaded] = useState<Loaded<T> | null>(null)
  // Recargas pós-remoção em andamento: enquanto houver uma, a lista conta como carregando.
  const [reloads, setReloads] = useState(0)

  // Geração da última carga (efeito ou recarga): resposta de uma geração antiga é descartada.
  const generation = useRef(0)
  // Filtros e página atuais, lidos pela recarga, que pode ser chamada de um render antigo.
  const current = useRef({ key, page })
  useEffect(() => { current.current = { key, page } })

  useEffect(() => {
    const gen = ++generation.current
    // A página 2 em diante só é pedida com a lista anterior já carregada para estes filtros
    // ("Carregar mais" só aparece assim), então ela é anexada a `prev`.
    fetchRef.current(page)
      .then(data => {
        if (gen !== generation.current) return
        setLoaded(prev => ({
          key, page, hasMore: data.has_more, error: null,
          items: page === 1 ? data.items : appendNew(prev?.items ?? [], data.items),
        }))
      })
      .catch(error => {
        if (gen !== generation.current) return
        setLoaded(prev => ({ key, page, hasMore: false, error, items: page === 1 ? [] : (prev?.items ?? []) }))
      })
  }, [key, page])

  const mine = loaded?.key === key ? loaded : null

  const loadMore = () => setRequested({ key, page: page + 1 })

  // A paginação é por offset: depois de tirar um item, recarrega as páginas já exibidas em vez de
  // só filtrar, senão "Carregar mais" pularia os itens que subiram de posição. Rejeita se falhar.
  // A recarga também troca a geração: se outra carga (filtro novo ou outra recarga, de uma remoção
  // seguinte) começar depois, o resultado desta, mais velho, é descartado sem erro.
  const reload = async () => {
    const { key: k, page: pages } = current.current
    const fetch = fetchRef.current
    const gen = ++generation.current
    setReloads(n => n + 1)
    try {
      const all: T[] = []
      let more = false
      for (let p = 1; p <= pages; p++) {
        const data = await fetch(p)
        all.push(...data.items)
        more = data.has_more
      }
      if (gen === generation.current) setLoaded({ key: k, page: pages, items: all, hasMore: more, error: null })
    } catch (err) {
      if (gen === generation.current) throw err
    } finally {
      setReloads(n => n - 1)
    }
  }

  const removeWhere = (pred: (item: T) => boolean) =>
    setLoaded(prev => (prev ? { ...prev, items: prev.items.filter(i => !pred(i)) } : prev))

  return {
    items: mine?.items ?? [],
    hasMore: mine?.hasMore ?? false,
    error: mine?.error ?? null,
    // Carregando enquanto a página pedida destes filtros não chegou ou há uma recarga em andamento.
    loading: mine?.page !== page || reloads > 0,
    loadMore,
    reload,
    removeWhere,
  }
}

// Anexa a página seguinte sem repetir itens: a paginação é por offset e a ordem é dos mais novos
// primeiro, então um item criado entre as cargas empurra os outros e o primeiro da página
// seguinte pode ser um que já está na tela.
function appendNew<T extends { id: string }>(prev: T[], next: T[]): T[] {
  const seen = new Set(prev.map(i => i.id))
  return [...prev, ...next.filter(i => !seen.has(i.id))]
}
