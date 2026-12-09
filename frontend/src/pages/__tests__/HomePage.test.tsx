import { act, screen, within } from '@testing-library/react'
import { useLocation, useNavigate } from 'react-router-dom'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import HomePage from '../HomePage'
import { server } from '../../test/server'
import { makeListing, makeMe } from '../../test/fixtures'
import { renderAt } from '../../test/render'
import { useAuthStore } from '../../store/authStore'
import { FEED_SCOPE_KEY } from '../../lib/feedScope'

// Conta com bairro ligado (o que o /me devolve): o seletor de alcance depende de `neighborhood_id`.
const login = (name = 'Vila Barros', kind: 'bairro' | 'cidade' = 'bairro') =>
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({
    neighborhood: name, neighborhood_id: 'n1', neighborhood_name: name, neighborhood_kind: kind,
  }))

// A home pede o carrossel de destaques: por padrão, sem nenhum.
beforeEach(() => {
  server.use(http.get('*/api/highlights/carousel', () => HttpResponse.json({ items: [] })))
})

const scopeGroup = () => screen.getByRole('group', { name: 'Alcance' })
const scopeButton = (name: string) => within(scopeGroup()).getByRole('button', { name })

test('mostra a introdução com as duas frases', async () => {
  server.use(http.get('*/api/listings', () => HttpResponse.json({ items: [], has_more: false })))
  renderAt(<HomePage />)
  expect(screen.getByRole('heading', { level: 1, name: 'Entre vizinhos, tudo fica mais perto.' })).toBeInTheDocument()
  expect(screen.getByText('Produtos, serviços e desapegos perto de você.')).toBeInTheDocument()
  // Entre o h1 e os títulos h3 dos cards há um h2 (oculto) para a hierarquia não pular nível.
  expect(screen.getByRole('heading', { level: 2, name: 'Anúncios' })).toBeInTheDocument()
  await screen.findByText('Ainda não há anúncios.')
})

test('usa a largura larga do Layout só na home', async () => {
  server.use(http.get('*/api/listings', () => HttpResponse.json({ items: [], has_more: false })))
  renderAt(<HomePage />)
  expect(screen.getByRole('main')).toHaveClass('max-w-[1120px]')
  await screen.findByText('Ainda não há anúncios.')
})

test('o filtro selecionado tem aria-pressed e o ícone de check; os outros não', async () => {
  server.use(http.get('*/api/listings', () => HttpResponse.json({ items: [], has_more: false })))
  renderAt(<HomePage />)
  await screen.findByText('Ainda não há anúncios.')

  const check = (name: string) => screen.getByRole('button', { name }).querySelector('svg')
  expect(screen.getByRole('button', { name: 'Todas' })).toHaveAttribute('aria-pressed', 'true')
  expect(check('Todas')).toHaveAttribute('aria-hidden', 'true')
  for (const name of ['Venda', 'Desapego', 'Serviço', 'Procuro']) {
    expect(screen.getByRole('button', { name })).toHaveAttribute('aria-pressed', 'false')
    expect(check(name)).toBeNull()
  }

  await userEvent.click(screen.getByRole('button', { name: 'Serviço' }))

  expect(screen.getByRole('button', { name: 'Serviço' })).toHaveAttribute('aria-pressed', 'true')
  expect(check('Serviço')).not.toBeNull()
  expect(screen.getByRole('button', { name: 'Todas' })).toHaveAttribute('aria-pressed', 'false')
  expect(check('Todas')).toBeNull()
})

test('trocar de filtro não usa scrollIntoView, que rolaria a página na vertical', async () => {
  const scrollIntoView = vi.fn()
  Element.prototype.scrollIntoView = scrollIntoView
  try {
    server.use(http.get('*/api/listings', () => HttpResponse.json({ items: [], has_more: false })))
    renderAt(<HomePage />)
    await screen.findByText('Ainda não há anúncios.')

    await userEvent.click(screen.getByRole('button', { name: 'Procuro' }))
    await screen.findByText('Ainda não há anúncios nesta categoria.')

    expect(scrollIntoView).not.toHaveBeenCalled()
  } finally {
    delete (Element.prototype as Partial<Element>).scrollIntoView
  }
})

test('mostra esqueletos no formato do card enquanto carrega', async () => {
  let release!: () => void
  const gate = new Promise<void>(r => { release = r })
  server.use(http.get('*/api/listings', async () => {
    await gate
    return HttpResponse.json({ items: [makeListing()], has_more: false })
  }))
  renderAt(<HomePage />)

  // Na primeira carga, 2 linhas cheias em cada largura: 4 (2 colunas), 6 (3) e 8 (4).
  // Os esqueletos usam a mesma moldura e a mesma área de mídia 4:3 do card.
  const skeletons = screen.getAllByTestId('card-skeleton')
  expect(skeletons).toHaveLength(8)
  expect(skeletons.filter(s => !s.classList.contains('hidden'))).toHaveLength(4)
  expect(skeletons.filter(s => s.classList.contains('md:block'))).toHaveLength(6)
  expect(skeletons.filter(s => s.classList.contains('lg:block'))).toHaveLength(8)
  for (const s of skeletons) expect(s).toHaveClass('rounded-card', 'border', 'overflow-hidden')
  for (const media of screen.getAllByTestId('card-skeleton-media')) expect(media).toHaveClass('aspect-[4/3]')
  expect(screen.getByText('Carregando anúncios')).toBeInTheDocument()
  expect(screen.queryByText('Carregando...')).not.toBeInTheDocument()

  release()

  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
  expect(screen.queryByTestId('card-skeleton')).not.toBeInTheDocument()
  expect(screen.queryByText('Carregando anúncios')).not.toBeInTheDocument()
  // A região viva continua montada (vazia), para o próximo carregamento ser anunciado.
  expect(screen.getByRole('status')).toBeEmptyDOMElement()
})

test('vazio sem filtro mostra a frase sem "nesta categoria" e não oferece "Ver todas as categorias"', async () => {
  server.use(http.get('*/api/listings', () => HttpResponse.json({ items: [], has_more: false })))
  renderAt(<HomePage />)
  expect(await screen.findByText('Ainda não há anúncios.')).toBeInTheDocument()
  expect(screen.queryByText(/nesta categoria/)).not.toBeInTheDocument()
  expect(screen.queryByText('Nenhum anúncio encontrado.')).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Ver todas as categorias' })).not.toBeInTheDocument()
})

test('vazio com filtro: "Ver todas as categorias" volta para Todas e recarrega sem categoria', async () => {
  const seen: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const category = new URL(request.url).searchParams.get('category')
    seen.push(category)
    return HttpResponse.json(category === 'wanted'
      ? { items: [], has_more: false }
      : { items: [makeListing()], has_more: false })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  await userEvent.click(screen.getByRole('button', { name: 'Procuro' }))
  expect(await screen.findByText('Ainda não há anúncios nesta categoria.')).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Ver todas as categorias' }))

  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Todas' })).toHaveAttribute('aria-pressed', 'true')
  expect(seen).toEqual([null, 'wanted', null])
})

test('filtra por categoria', async () => {
  const seen: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    seen.push(new URL(request.url).searchParams.get('category'))
    return HttpResponse.json({ items: [makeListing()], has_more: false })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  await userEvent.click(screen.getByRole('button', { name: 'Desapego' }))

  await vi.waitFor(() => expect(seen).toEqual([null, 'giveaway']))
})

test('carrega a próxima página mantendo os anteriores', async () => {
  server.use(http.get('*/api/listings', ({ request }) => {
    const page = new URL(request.url).searchParams.get('page')
    return HttpResponse.json(page === '2'
      ? { items: [makeListing({ id: '2', title: 'Bicicleta' })], has_more: false }
      : { items: [makeListing({ id: '1' })], has_more: true })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  await userEvent.click(screen.getByRole('button', { name: /carregar mais/i }))

  expect(await screen.findByText('Bicicleta')).toBeInTheDocument()
  expect(screen.getByText('TV 50"')).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: /carregar mais/i })).not.toBeInTheDocument()
})

test('mostra erro quando a API falha e "Tentar de novo" repete a requisição', async () => {
  let calls = 0
  server.use(http.get('*/api/listings', () => {
    calls++
    return calls === 1
      ? new HttpResponse(null, { status: 500 })
      : HttpResponse.json({ items: [makeListing()], has_more: false })
  }))
  renderAt(<HomePage />)
  expect(await screen.findByText('Não foi possível carregar os anúncios.')).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Tentar de novo' }))

  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
  expect(screen.queryByText('Não foi possível carregar os anúncios.')).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Tentar de novo' })).not.toBeInTheDocument()
  expect(calls).toBe(2)
})

test('após erro no Carregar mais, "Tentar de novo" pede a mesma página', async () => {
  const pages: (string | null)[] = []
  let failPage2 = true
  server.use(http.get('*/api/listings', ({ request }) => {
    const page = new URL(request.url).searchParams.get('page')
    pages.push(page)
    if (page === '2' && failPage2) {
      failPage2 = false
      return new HttpResponse(null, { status: 500 })
    }
    return HttpResponse.json(page === '2'
      ? { items: [makeListing({ id: '2', title: 'Bicicleta' })], has_more: false }
      : { items: [makeListing({ id: '1' })], has_more: true })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  await userEvent.click(screen.getByRole('button', { name: /carregar mais/i }))
  expect(await screen.findByText(/não foi possível carregar/i)).toBeInTheDocument()
  expect(screen.getByText('TV 50"')).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: /carregar mais/i })).not.toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Tentar de novo' }))

  expect(await screen.findByText('Bicicleta')).toBeInTheDocument()
  expect(screen.queryByText(/não foi possível carregar/i)).not.toBeInTheDocument()
  expect(pages).toEqual(['1', '2', '2'])
})

test('se a primeira página da nova categoria falha, não mostra nem pagina a categoria anterior', async () => {
  const requests: string[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const q = new URL(request.url).searchParams
    requests.push(`${q.get('category') ?? 'todos'}:${q.get('page')}`)
    if (q.get('category') === 'sale') return new HttpResponse(null, { status: 500 })
    return HttpResponse.json({ items: [makeListing({ id: '1' })], has_more: true })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  await userEvent.click(screen.getByRole('button', { name: 'Venda' }))

  expect(await screen.findByText(/não foi possível carregar/i)).toBeInTheDocument()
  expect(screen.queryByText('TV 50"')).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: /carregar mais/i })).not.toBeInTheDocument()
  expect(requests).toEqual(['todos:1', 'sale:1'])
})

// --- Recarga da primeira página: a lista anterior fica, esmaecida, até a nova chegar ---

describe('recarga mantém a lista anterior', () => {
  // A primeira página da Home responde na hora; a da recarga espera `release`.
  const gatedReload = (reloaded: (params: URLSearchParams) => boolean, body: () => Response, firstExtra = {}) => {
    let release!: () => void
    const gate = new Promise<void>(r => { release = r })
    server.use(http.get('*/api/listings', async ({ request }) => {
      const params = new URL(request.url).searchParams
      if (!reloaded(params))
        return HttpResponse.json({ items: [makeListing({ id: 'velho', title: 'Anúncio anterior' })], has_more: true, ...firstExtra })
      await gate
      return body()
    }))
    return () => release()
  }
  const novo = () => HttpResponse.json({ items: [makeListing({ id: 'novo', title: 'Anúncio novo' })], has_more: false })
  // A lista e o aviso de vizinhos ficam juntos nesta área, que esmaece e fica inerte na recarga.
  const results = () => screen.getByTestId('feed-results')

  // A lista anterior na tela, esmaecida e inerte, sem esqueletos e com o aviso para leitores de tela.
  const expectDimmedPrevious = () => {
    expect(screen.getByText('Anúncio anterior')).toBeInTheDocument()
    expect(results()).toHaveAttribute('inert')
    expect(results()).toHaveClass('opacity-50')
    expect(results().querySelector('[aria-busy]')).toHaveAttribute('aria-busy', 'true')
    expect(screen.queryByTestId('card-skeleton')).not.toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Carregando anúncios')
    // Nem a paginação da lista anterior durante a recarga.
    expect(screen.queryByRole('button', { name: /carregar mais/i })).not.toBeInTheDocument()
  }
  const expectNewList = async () => {
    expect(await screen.findByText('Anúncio novo')).toBeInTheDocument()
    expect(screen.queryByText('Anúncio anterior')).not.toBeInTheDocument()
    expect(results()).not.toHaveAttribute('inert')
    expect(results()).not.toHaveClass('opacity-50')
    expect(screen.getByRole('status')).toBeEmptyDOMElement()
  }

  test('trocar de categoria mantém os cards anteriores esmaecidos até a nova lista chegar', async () => {
    const release = gatedReload(p => p.get('category') === 'sale', novo)
    renderAt(<HomePage />)
    await screen.findByText('Anúncio anterior')
    expect(results()).not.toHaveAttribute('inert')

    await userEvent.click(screen.getByRole('button', { name: 'Venda' }))
    expectDimmedPrevious()

    release()
    await expectNewList()
  })

  test('trocar de alcance mantém os cards anteriores esmaecidos até a nova lista chegar', async () => {
    login()
    const release = gatedReload(p => p.get('scope') === 'todos', novo)
    renderAt(<HomePage />)
    await screen.findByText('Anúncio anterior')

    await userEvent.click(scopeButton('Todos'))
    expectDimmedPrevious()

    release()
    await expectNewList()
  })

  test('buscar mantém os cards anteriores esmaecidos até a nova lista chegar', async () => {
    const release = gatedReload(p => p.get('q') === 'bike', novo)
    renderAt(<HomePage />)
    await screen.findByText('Anúncio anterior')

    await userEvent.type(screen.getByRole('searchbox', { name: 'Buscar anúncios' }), 'bike{Enter}')
    expectDimmedPrevious()

    release()
    await expectNewList()
  })

  test('durante a recarga, os cards anteriores ficam numa área inerte: sem clique, toque nem foco', async () => {
    const release = gatedReload(p => p.get('category') === 'sale', novo)
    renderAt(<HomePage />)
    await screen.findByText('Anúncio anterior')

    await userEvent.click(screen.getByRole('button', { name: 'Venda' }))

    // O jsdom não aplica o `inert` (o navegador sim): confere que o link do card está dentro dele.
    const link = screen.getByRole('link', { name: /Anúncio anterior/ })
    expect(link.closest('[inert]')).toBe(results())

    release()
    await screen.findByText('Anúncio novo')
    expect(screen.getByRole('link', { name: /Anúncio novo/ }).closest('[inert]')).toBeNull()
  })

  test('resposta vazia troca a lista anterior pelo estado vazio só quando chega', async () => {
    const release = gatedReload(p => p.get('category') === 'wanted',
      () => HttpResponse.json({ items: [], has_more: false }))
    renderAt(<HomePage />)
    await screen.findByText('Anúncio anterior')

    await userEvent.click(screen.getByRole('button', { name: 'Procuro' }))
    expectDimmedPrevious()
    expect(screen.queryByTestId('feed-empty')).not.toBeInTheDocument()

    release()
    expect(await screen.findByText('Ainda não há anúncios nesta categoria.')).toBeInTheDocument()
    expect(screen.queryByText('Anúncio anterior')).not.toBeInTheDocument()
  })

  test('se a nova lista falha, os cards anteriores e o aviso de vizinhos somem e aparece "Tentar de novo"', async () => {
    login('Vila Barros')
    const release = gatedReload(p => p.get('category') === 'sale',
      () => new HttpResponse(null, { status: 500 }), { completed_with_neighbors: true })
    renderAt(<HomePage />)
    await screen.findByText(/Poucos anúncios em Vila Barros/)

    await userEvent.click(screen.getByRole('button', { name: 'Venda' }))
    expectDimmedPrevious()

    release()
    expect(await screen.findByRole('button', { name: 'Tentar de novo' })).toBeInTheDocument()
    expect(screen.getByText('Não foi possível carregar os anúncios.')).toBeInTheDocument()
    expect(screen.queryByText('Anúncio anterior')).not.toBeInTheDocument()
    expect(screen.queryByText(/Poucos anúncios/)).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /carregar mais/i })).not.toBeInTheDocument()
    expect(results()).not.toHaveAttribute('inert')
  })

  test('o aviso de vizinhos troca junto com a lista: fica durante a recarga e sai com a nova lista sem ele', async () => {
    login('Vila Barros')
    // A lista anterior veio completada com vizinhos; a nova não.
    const release = gatedReload(p => p.get('category') === 'sale', novo, { completed_with_neighbors: true })
    renderAt(<HomePage />)
    await screen.findByText(/Poucos anúncios em Vila Barros/)

    await userEvent.click(screen.getByRole('button', { name: 'Venda' }))
    expect(screen.getByText(/Poucos anúncios em Vila Barros/).closest('[inert]')).toBe(results())

    release()
    await screen.findByText('Anúncio novo')
    expect(screen.queryByText(/Poucos anúncios/)).not.toBeInTheDocument()
  })

  test('ao trocar de "Meu bairro" para "Todos", o aviso de vizinhos fica esmaecido com a lista dele até a nova chegar', async () => {
    login('Vila Barros')
    const release = gatedReload(p => p.get('scope') === 'todos', novo, { completed_with_neighbors: true })
    renderAt(<HomePage />)
    await screen.findByText(/Poucos anúncios em Vila Barros/)

    await userEvent.click(scopeButton('Todos'))
    expectDimmedPrevious()
    expect(screen.getByText(/Poucos anúncios em Vila Barros/).closest('[inert]')).toBe(results())

    release()
    await expectNewList()
    expect(screen.queryByText(/Poucos anúncios/)).not.toBeInTheDocument()
  })

  test('ao sair da conta, o aviso de vizinhos some na hora, sem esperar a nova lista', async () => {
    login('Vila Barros')
    const release = gatedReload(p => !p.get('scope'), novo, { completed_with_neighbors: true })
    renderAt(<HomePage />)
    await screen.findByText(/Poucos anúncios em Vila Barros/)

    act(() => useAuthStore.getState().logout())
    expect(screen.queryByText(/Poucos anúncios/)).not.toBeInTheDocument()
    expectDimmedPrevious()

    release()
    await expectNewList()
  })

  test('uma resposta antiga que chega durante a recarga não troca a lista', async () => {
    let releaseOld!: () => void
    const oldGate = new Promise<void>(r => { releaseOld = r })
    let releaseNew!: () => void
    const newGate = new Promise<void>(r => { releaseNew = r })
    server.use(http.get('*/api/listings', async ({ request }) => {
      const category = new URL(request.url).searchParams.get('category')
      if (category === 'sale') {
        await oldGate
        return HttpResponse.json({ items: [makeListing({ id: 'antigo', title: 'Resposta antiga' })], has_more: false })
      }
      if (category === 'service') {
        await newGate
        return novo()
      }
      return HttpResponse.json({ items: [makeListing({ id: 'velho', title: 'Anúncio anterior' })], has_more: false })
    }))
    renderAt(<HomePage />)
    await screen.findByText('Anúncio anterior')

    await userEvent.click(screen.getByRole('button', { name: 'Venda' }))
    await userEvent.click(screen.getByRole('button', { name: 'Serviço' }))
    // Espera a MSW entregar a resposta de "Venda" (e mais um instante para a tela tratá-la), para o
    // teste não passar só porque ela ainda não tinha chegado.
    let oldDelivered = false
    const onMocked = ({ request }: { request: Request }) => {
      if (new URL(request.url).searchParams.get('category') === 'sale') oldDelivered = true
    }
    server.events.on('response:mocked', onMocked)
    try {
      releaseOld()
      await vi.waitFor(() => expect(oldDelivered).toBe(true))
    } finally {
      server.events.removeListener('response:mocked', onMocked)
    }
    await new Promise(r => setTimeout(r, 20))

    // A resposta de "Venda" chegou, mas a mais recente é "Serviço": a lista anterior continua esmaecida.
    expect(screen.queryByText('Resposta antiga')).not.toBeInTheDocument()
    expectDimmedPrevious()

    releaseNew()
    await expectNewList()
  })
})

// --- Alcance do feed (Meu bairro, Bairros vizinhos, Todos) ---

test('sem login, o seletor de alcance não aparece e o feed é "Todos" (sem scope)', async () => {
  const scopes: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    scopes.push(new URL(request.url).searchParams.get('scope'))
    return HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  expect(screen.queryByRole('group', { name: 'Alcance' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Meu bairro' })).not.toBeInTheDocument()
  expect(scopes).toEqual([null])
})

test("sessão guardada sem os campos novos do /me: o seletor não aparece e o feed é 'Todos'", async () => {
  // Sessão guardada antes de o /me trazer `neighborhood_id`: fica em "Todos" até ele ser recarregado.
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe())
  localStorage.setItem(FEED_SCOPE_KEY, 'vizinhos')
  const scopes: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    scopes.push(new URL(request.url).searchParams.get('scope'))
    return HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  expect(screen.queryByRole('group', { name: 'Alcance' })).not.toBeInTheDocument()
  expect(screen.queryByText('Não foi possível carregar os anúncios.')).not.toBeInTheDocument()
  expect(scopes).toEqual([null])
  // A escolha guardada no aparelho não é apagada.
  expect(localStorage.getItem(FEED_SCOPE_KEY)).toBe('vizinhos')
})

test('com o texto do bairro mas sem bairro ligado, a Home fica em "Todos", sem seletor e sem scope', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' },
    makeMe({ neighborhood: 'Vila Barros', neighborhood_id: null, neighborhood_name: null, neighborhood_kind: null }))
  localStorage.setItem(FEED_SCOPE_KEY, 'bairro')
  const scopes: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    scopes.push(new URL(request.url).searchParams.get('scope'))
    return HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  expect(screen.queryByRole('group', { name: 'Alcance' })).not.toBeInTheDocument()
  expect(scopes).toEqual([null])
  expect(localStorage.getItem(FEED_SCOPE_KEY)).toBe('bairro')
})

test('com bairro ligado, o seletor aparece', async () => {
  login()
  server.use(http.get('*/api/listings', () =>
    HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  expect(scopeGroup()).toBeInTheDocument()
})

test('na cidade toda, o aviso de complemento usa o rótulo "Cunha (cidade toda)"', async () => {
  login('Cunha', 'cidade')
  server.use(http.get('*/api/listings', () =>
    HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: true })))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  expect(screen.getByText('Poucos anúncios em Cunha (cidade toda). Mostrando também bairros vizinhos.')).toBeInTheDocument()
})

test('logado, o chip de categoria se chama "Todas" e não se confunde com o "Todos" do alcance', async () => {
  login()
  server.use(http.get('*/api/listings', () =>
    HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  expect(screen.getAllByRole('button', { name: 'Todos' })).toHaveLength(1)
  expect(within(screen.getByRole('group', { name: 'Categoria' })).getByRole('button', { name: 'Todas' }))
    .toHaveAttribute('aria-pressed', 'true')
})

test('se a API recusar o alcance (400 em scope), a Home volta para "Todos" sem o seletor', async () => {
  login()
  localStorage.setItem(FEED_SCOPE_KEY, 'vizinhos')
  const scopes: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const scope = new URL(request.url).searchParams.get('scope')
    scopes.push(scope)
    if (scope) return HttpResponse.json({ error: 'Seu cadastro não tem bairro; veja todos os anúncios', field: 'scope' }, { status: 400 })
    return HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)

  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
  expect(screen.queryByText('Não foi possível carregar os anúncios.')).not.toBeInTheDocument()
  expect(screen.queryByRole('group', { name: 'Alcance' })).not.toBeInTheDocument()
  expect(scopes).toEqual(['vizinhos', null])
  // A escolha guardada no aparelho não é apagada.
  expect(localStorage.getItem(FEED_SCOPE_KEY)).toBe('vizinhos')
})

test('outro erro com alcance continua mostrando "Tentar de novo"', async () => {
  login()
  server.use(http.get('*/api/listings', () => HttpResponse.json({ error: 'erro interno' }, { status: 500 })))
  renderAt(<HomePage />)

  expect(await screen.findByText('Não foi possível carregar os anúncios.')).toBeInTheDocument()
  expect(scopeButton('Meu bairro')).toHaveAttribute('aria-pressed', 'true')
})

test('logado, o seletor abre em "Meu bairro", com aria-pressed e check, e pede scope=bairro', async () => {
  login()
  const scopes: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    scopes.push(new URL(request.url).searchParams.get('scope'))
    return HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  expect(scopeButton('Meu bairro')).toHaveAttribute('aria-pressed', 'true')
  expect(scopeButton('Meu bairro').querySelector('svg')).toHaveAttribute('aria-hidden', 'true')
  for (const name of ['Bairros vizinhos', 'Todos']) {
    expect(scopeButton(name)).toHaveAttribute('aria-pressed', 'false')
    expect(scopeButton(name).querySelector('svg')).toBeNull()
  }
  expect(scopes).toEqual(['bairro'])
})

test('logado, abre na última escolha guardada no aparelho', async () => {
  login()
  localStorage.setItem(FEED_SCOPE_KEY, 'vizinhos')
  const scopes: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    scopes.push(new URL(request.url).searchParams.get('scope'))
    return HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  expect(scopeButton('Bairros vizinhos')).toHaveAttribute('aria-pressed', 'true')
  expect(scopes).toEqual(['vizinhos'])
})

test('valor inválido guardado no aparelho volta para "Meu bairro"', async () => {
  login()
  localStorage.setItem(FEED_SCOPE_KEY, 'qualquer')
  server.use(http.get('*/api/listings', () =>
    HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')
  expect(scopeButton('Meu bairro')).toHaveAttribute('aria-pressed', 'true')
})

test('armazenamento do aparelho indisponível não quebra a Home: abre em "Meu bairro" e troca de alcance', async () => {
  login()
  const get = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('bloqueado') })
  const set = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('bloqueado') })
  try {
    const scopes: (string | null)[] = []
    server.use(http.get('*/api/listings', ({ request }) => {
      scopes.push(new URL(request.url).searchParams.get('scope'))
      return HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })
    }))
    renderAt(<HomePage />)
    await screen.findByText('TV 50"')
    expect(scopeButton('Meu bairro')).toHaveAttribute('aria-pressed', 'true')

    await userEvent.click(scopeButton('Todos'))

    expect(scopeButton('Todos')).toHaveAttribute('aria-pressed', 'true')
    await vi.waitFor(() => expect(scopes).toEqual(['bairro', 'todos']))
  } finally {
    get.mockRestore()
    set.mockRestore()
  }
})

test('trocar de alcance recarrega o feed com a categoria escolhida e guarda a escolha', async () => {
  login()
  const requests: string[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const q = new URL(request.url).searchParams
    requests.push(`${q.get('scope')}:${q.get('category') ?? '-'}:${q.get('page')}`)
    return HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  await userEvent.click(screen.getByRole('button', { name: 'Serviço' }))
  await vi.waitFor(() => expect(requests).toHaveLength(2))
  await userEvent.click(scopeButton('Bairros vizinhos'))

  await vi.waitFor(() => expect(requests).toEqual(['bairro:-:1', 'bairro:service:1', 'vizinhos:service:1']))
  expect(scopeButton('Bairros vizinhos')).toHaveAttribute('aria-pressed', 'true')
  expect(scopeButton('Meu bairro')).toHaveAttribute('aria-pressed', 'false')
  expect(localStorage.getItem(FEED_SCOPE_KEY)).toBe('vizinhos')
})

test('"Carregar mais" pede a próxima página no mesmo alcance', async () => {
  login()
  const requests: string[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const q = new URL(request.url).searchParams
    requests.push(`${q.get('scope')}:${q.get('page')}`)
    return HttpResponse.json(q.get('page') === '2'
      ? { items: [makeListing({ id: '2', title: 'Bicicleta' })], has_more: false, completed_with_neighbors: false }
      : { items: [makeListing({ id: '1' })], has_more: true, completed_with_neighbors: false })
  }))
  localStorage.setItem(FEED_SCOPE_KEY, 'vizinhos')
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  await userEvent.click(screen.getByRole('button', { name: /carregar mais/i }))

  expect(await screen.findByText('Bicicleta')).toBeInTheDocument()
  expect(requests).toEqual(['vizinhos:1', 'vizinhos:2'])
})

test('a resposta atrasada do alcance anterior é descartada', async () => {
  login()
  let releaseOld!: () => void
  const oldGate = new Promise<void>(r => { releaseOld = r })
  server.use(http.get('*/api/listings', async ({ request }) => {
    if (new URL(request.url).searchParams.get('scope') === 'bairro') {
      await oldGate
      return HttpResponse.json({ items: [makeListing({ id: 'velho', title: 'Do bairro' })], has_more: false, completed_with_neighbors: false })
    }
    return HttpResponse.json({ items: [makeListing({ id: 'novo', title: 'De todos' })], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)

  await userEvent.click(scopeButton('Todos'))
  expect(await screen.findByText('De todos')).toBeInTheDocument()
  releaseOld()
  await new Promise(r => setTimeout(r, 20))

  expect(screen.queryByText('Do bairro')).not.toBeInTheDocument()
  expect(screen.getByText('De todos')).toBeInTheDocument()
})

test('quando a API completou com vizinhos, avisa com o nome do bairro ligado, não com o texto do endereço', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({
    neighborhood: 'Vl. Barros', neighborhood_id: 'n1', neighborhood_name: 'Vila Barros', neighborhood_kind: 'bairro',
  }))
  server.use(http.get('*/api/listings', () =>
    HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: true })))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  expect(screen.getByText('Poucos anúncios em Vila Barros. Mostrando também bairros vizinhos.')).toBeInTheDocument()
})

test('sem complemento, não há aviso', async () => {
  login('Vila Barros')
  server.use(http.get('*/api/listings', () =>
    HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  expect(screen.queryByText(/Mostrando também bairros vizinhos/)).not.toBeInTheDocument()
})

test('o aviso de complemento some ao trocar para outro alcance', async () => {
  login('Vila Barros')
  server.use(http.get('*/api/listings', ({ request }) => {
    const completed = new URL(request.url).searchParams.get('scope') === 'bairro'
    return HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: completed })
  }))
  renderAt(<HomePage />)
  expect(await screen.findByText(/Poucos anúncios em Vila Barros/)).toBeInTheDocument()

  await userEvent.click(scopeButton('Todos'))

  await vi.waitFor(() => expect(screen.queryByText(/Poucos anúncios/)).not.toBeInTheDocument())
  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
})

test('vazio em "Meu bairro" oferece "Ver bairros vizinhos", que amplia o alcance', async () => {
  login()
  const scopes: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const scope = new URL(request.url).searchParams.get('scope')
    scopes.push(scope)
    return HttpResponse.json(scope === 'vizinhos'
      ? { items: [makeListing()], has_more: false, completed_with_neighbors: false }
      : { items: [], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)
  expect(await screen.findByText('Ainda não há anúncios no seu bairro.')).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Ver todos' })).not.toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Ver bairros vizinhos' }))

  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
  expect(scopeButton('Bairros vizinhos')).toHaveAttribute('aria-pressed', 'true')
  expect(scopes).toEqual(['bairro', 'vizinhos'])
})

test('vazio em "Bairros vizinhos" oferece "Ver todos"', async () => {
  login()
  localStorage.setItem(FEED_SCOPE_KEY, 'vizinhos')
  const scopes: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const scope = new URL(request.url).searchParams.get('scope')
    scopes.push(scope)
    return HttpResponse.json(scope === 'todos'
      ? { items: [makeListing()], has_more: false, completed_with_neighbors: false }
      : { items: [], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)
  expect(await screen.findByText('Ainda não há anúncios no seu bairro nem nos vizinhos.')).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Ver bairros vizinhos' })).not.toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Ver todos' }))

  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
  expect(scopeButton('Todos')).toHaveAttribute('aria-pressed', 'true')
  expect(scopes).toEqual(['vizinhos', 'todos'])
})

test('vazio em "Todos" logado não oferece ampliar o alcance', async () => {
  login()
  localStorage.setItem(FEED_SCOPE_KEY, 'todos')
  server.use(http.get('*/api/listings', () =>
    HttpResponse.json({ items: [], has_more: false, completed_with_neighbors: false })))
  renderAt(<HomePage />)
  expect(await screen.findByText('Ainda não há anúncios.')).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Ver bairros vizinhos' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Ver todos' })).not.toBeInTheDocument()
})

test('vazio com categoria em "Meu bairro" oferece ampliar o alcance e ver todas as categorias', async () => {
  login()
  server.use(http.get('*/api/listings', ({ request }) => {
    const category = new URL(request.url).searchParams.get('category')
    return HttpResponse.json(category
      ? { items: [], has_more: false, completed_with_neighbors: false }
      : { items: [makeListing()], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  await userEvent.click(screen.getByRole('button', { name: 'Procuro' }))

  expect(await screen.findByText('Ainda não há anúncios nesta categoria no seu bairro.')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Ver bairros vizinhos' })).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Ver todas as categorias' })).toBeInTheDocument()
})

test('ao sair da conta, o seletor some e o feed volta a "Todos"', async () => {
  login()
  const scopes: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    scopes.push(new URL(request.url).searchParams.get('scope'))
    return HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')
  expect(scopeGroup()).toBeInTheDocument()

  act(() => useAuthStore.getState().logout())

  await vi.waitFor(() => expect(scopes).toEqual(['bairro', null]))
  expect(screen.queryByRole('group', { name: 'Alcance' })).not.toBeInTheDocument()
  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
})

// --- Busca por texto (?q=) ---

// Mostra o `search` do endereço atual, para conferir o que a Home gravou no roteador de memória.
// O botão "voltar" faz o mesmo que o voltar do navegador no histórico do roteador.
function SearchProbe() {
  const navigate = useNavigate()
  return (
    <>
      <output data-testid="search">{useLocation().search}</output>
      <button type="button" onClick={() => navigate(-1)}>voltar no histórico</button>
    </>
  )
}
const renderHome = (route = '/') => renderAt(<><HomePage /><SearchProbe /></>, { route })
const currentSearch = () => screen.getByTestId('search').textContent
const searchBox = () => screen.getByRole('searchbox', { name: 'Buscar anúncios' })
const emptyState = () => screen.getByTestId('feed-empty')

test('digitar e confirmar busca na API com q e atualiza a lista e o endereço', async () => {
  const seen: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const q = new URL(request.url).searchParams.get('q')
    seen.push(q)
    return HttpResponse.json(q === 'bike'
      ? { items: [makeListing({ id: '2', title: 'Bicicleta' })], has_more: false }
      : { items: [makeListing()], has_more: false })
  }))
  renderHome()
  await screen.findByText('TV 50"')
  expect(screen.getByRole('search')).toContainElement(searchBox())
  expect(screen.queryByRole('button', { name: 'Limpar busca' })).not.toBeInTheDocument()

  await userEvent.type(searchBox(), '  bike  {Enter}')

  expect(await screen.findByText('Bicicleta')).toBeInTheDocument()
  expect(screen.queryByText('TV 50"')).not.toBeInTheDocument()
  expect(currentSearch()).toBe('?q=bike')
  expect(seen).toEqual([null, 'bike'])
})

test('o botão "Buscar" também confirma a busca', async () => {
  const seen: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    seen.push(new URL(request.url).searchParams.get('q'))
    return HttpResponse.json({ items: [makeListing()], has_more: false })
  }))
  renderHome()
  await screen.findByText('TV 50"')

  await userEvent.type(searchBox(), 'sofá')
  expect(seen).toEqual([null]) // antes da pausa, nada de buscar
  await userEvent.click(screen.getByRole('button', { name: 'Buscar' }))

  await vi.waitFor(() => expect(seen).toEqual([null, 'sofá']))
  expect(new URLSearchParams(currentSearch() ?? '').get('q')).toBe('sofá')
})

test('abrir a Home com ?q= já busca e preenche o campo, mantendo outros parâmetros', async () => {
  const seen: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    seen.push(new URL(request.url).searchParams.get('q'))
    return HttpResponse.json({ items: [makeListing({ title: 'Bicicleta' })], has_more: false })
  }))
  renderHome('/?q=bike&ref=zap')
  expect(await screen.findByText('Bicicleta')).toBeInTheDocument()
  expect(searchBox()).toHaveValue('bike')
  expect(seen).toEqual(['bike'])

  await userEvent.clear(searchBox())
  await userEvent.type(searchBox(), 'mesa{Enter}')

  await vi.waitFor(() => expect(seen).toEqual(['bike', 'mesa']))
  expect(currentSearch()).toBe('?q=mesa&ref=zap')
})

test('"Limpar busca" tira o q do endereço e volta ao feed sem busca', async () => {
  const seen: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const q = new URL(request.url).searchParams.get('q')
    seen.push(q)
    return HttpResponse.json({ items: [makeListing({ title: q ? 'Bicicleta' : 'TV 50"' })], has_more: false })
  }))
  renderHome('/?q=bike')
  await screen.findByText('Bicicleta')

  await userEvent.click(screen.getByRole('button', { name: 'Limpar busca' }))

  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
  expect(currentSearch()).toBe('')
  expect(searchBox()).toHaveValue('')
  expect(seen).toEqual(['bike', null])
  expect(screen.queryByRole('button', { name: 'Limpar busca' })).not.toBeInTheDocument()
})

test('confirmar o campo vazio (ou só espaços) também volta ao feed sem busca', async () => {
  const seen: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    seen.push(new URL(request.url).searchParams.get('q'))
    return HttpResponse.json({ items: [makeListing()], has_more: false })
  }))
  renderHome('/?q=bike')
  await screen.findByText('TV 50"')

  await userEvent.clear(searchBox())
  await userEvent.type(searchBox(), '   {Enter}')

  await vi.waitFor(() => expect(seen).toEqual(['bike', null]))
  expect(currentSearch()).toBe('')
})

test('sem resultados, o vazio diz o termo e o alcance e oferece ampliar e limpar a busca', async () => {
  login()
  const requests: string[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const p = new URL(request.url).searchParams
    requests.push(`${p.get('scope')}:${p.get('q')}`)
    return HttpResponse.json(p.get('scope') === 'vizinhos'
      ? { items: [makeListing({ title: 'Bicicleta' })], has_more: false, completed_with_neighbors: false }
      : { items: [], has_more: false, completed_with_neighbors: false })
  }))
  renderHome('/?q=bike')

  expect(await within(await screen.findByTestId('feed-empty')).findByText('Nada encontrado para "bike" no seu bairro.'))
    .toBeInTheDocument()
  expect(screen.queryByText(/Ainda não há anúncios/)).not.toBeInTheDocument()
  expect(within(emptyState()).getByRole('button', { name: 'Limpar busca' })).toBeInTheDocument()

  await userEvent.click(within(emptyState()).getByRole('button', { name: 'Ver bairros vizinhos' }))

  expect(await screen.findByText('Bicicleta')).toBeInTheDocument()
  expect(requests).toEqual(['bairro:bike', 'vizinhos:bike'])
  expect(currentSearch()).toBe('?q=bike')
})

test('vazio com busca e categoria oferece ver todas as categorias, mantendo a busca', async () => {
  const requests: string[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const p = new URL(request.url).searchParams
    requests.push(`${p.get('category') ?? '-'}:${p.get('q')}`)
    return HttpResponse.json({ items: [], has_more: false })
  }))
  renderHome('/?q=bike')
  await screen.findByText('Nada encontrado para "bike".')

  await userEvent.click(screen.getByRole('button', { name: 'Procuro' }))
  expect(await screen.findByText('Nada encontrado para "bike" nesta categoria.')).toBeInTheDocument()
  await userEvent.click(within(emptyState()).getByRole('button', { name: 'Ver todas as categorias' }))

  await vi.waitFor(() => expect(requests).toEqual(['-:bike', 'wanted:bike', '-:bike']))
})

test('"Limpar busca" no vazio volta ao feed sem busca', async () => {
  server.use(http.get('*/api/listings', ({ request }) => {
    const q = new URL(request.url).searchParams.get('q')
    return HttpResponse.json(q ? { items: [], has_more: false } : { items: [makeListing()], has_more: false })
  }))
  renderHome('/?q=bike')
  await screen.findByText('Nada encontrado para "bike".')

  await userEvent.click(within(emptyState()).getByRole('button', { name: 'Limpar busca' }))

  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
  expect(currentSearch()).toBe('')
})

test('"Carregar mais" e "Tentar de novo" mantêm a mesma busca', async () => {
  const requests: string[] = []
  let failPage2 = true
  server.use(http.get('*/api/listings', ({ request }) => {
    const p = new URL(request.url).searchParams
    requests.push(`${p.get('q')}:${p.get('page')}`)
    if (p.get('page') === '2' && failPage2) {
      failPage2 = false
      return new HttpResponse(null, { status: 500 })
    }
    return HttpResponse.json(p.get('page') === '2'
      ? { items: [makeListing({ id: '2', title: 'Bicicleta aro 29' })], has_more: false }
      : { items: [makeListing({ id: '1', title: 'Bicicleta' })], has_more: true })
  }))
  renderHome('/?q=bike')
  await screen.findByText('Bicicleta')

  await userEvent.click(screen.getByRole('button', { name: /carregar mais/i }))
  await userEvent.click(await screen.findByRole('button', { name: 'Tentar de novo' }))

  expect(await screen.findByText('Bicicleta aro 29')).toBeInTheDocument()
  expect(requests).toEqual(['bike:1', 'bike:2', 'bike:2'])
})

test('trocar de busca no meio de um "Carregar mais" não mistura as listas', async () => {
  let releaseOld!: () => void
  const oldGate = new Promise<void>(r => { releaseOld = r })
  server.use(http.get('*/api/listings', async ({ request }) => {
    const p = new URL(request.url).searchParams
    if (p.get('q') === 'bike' && p.get('page') === '2') {
      await oldGate
      return HttpResponse.json({ items: [makeListing({ id: 'velho', title: 'Bike da página 2' })], has_more: false })
    }
    return HttpResponse.json(p.get('q') === 'bike'
      ? { items: [makeListing({ id: '1', title: 'Bicicleta' })], has_more: true }
      : { items: [makeListing({ id: '3', title: 'Mesa' })], has_more: false })
  }))
  renderHome('/?q=bike')
  await screen.findByText('Bicicleta')

  await userEvent.click(screen.getByRole('button', { name: /carregar mais/i }))
  await userEvent.clear(searchBox())
  await userEvent.type(searchBox(), 'mesa{Enter}')
  expect(await screen.findByText('Mesa')).toBeInTheDocument()
  releaseOld()
  await new Promise(r => setTimeout(r, 20))

  expect(screen.queryByText('Bike da página 2')).not.toBeInTheDocument()
  expect(screen.queryByText('Bicicleta')).not.toBeInTheDocument()
})

test('busca com 1 caractere e Enter não chama a API nem mostra aviso', async () => {
  const seen: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    seen.push(new URL(request.url).searchParams.get('q'))
    return HttpResponse.json({ items: [makeListing()], has_more: false })
  }))
  renderHome()
  await screen.findByText('TV 50"')

  await userEvent.type(searchBox(), ' a {Enter}')

  expect(screen.getByRole('alert')).toHaveTextContent('')
  expect(searchBox()).not.toHaveAccessibleDescription()
  await new Promise(r => setTimeout(r, 20))
  expect(seen).toEqual([null])
  expect(currentSearch()).toBe('')
  expect(screen.getByText('TV 50"')).toBeInTheDocument()
})

test('se a API recusar a busca (400 em q), mostra a mensagem dela junto ao campo, não o erro genérico', async () => {
  server.use(http.get('*/api/listings', ({ request }) => {
    if (new URL(request.url).searchParams.get('q')) {
      return HttpResponse.json({ error: 'A busca precisa ter de 2 a 100 caracteres', field: 'q' }, { status: 400 })
    }
    return HttpResponse.json({ items: [makeListing()], has_more: false })
  }))
  renderHome('/?q=a')

  await vi.waitFor(() =>
    expect(searchBox()).toHaveAccessibleDescription('A busca precisa ter de 2 a 100 caracteres'))
  expect(screen.queryByText('Não foi possível carregar os anúncios.')).not.toBeInTheDocument()
  expect(screen.queryByTestId('feed-empty')).not.toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Limpar busca' }))

  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
  expect(searchBox()).not.toHaveAccessibleDescription()
})

test('a busca não é guardada no aparelho; o alcance continua sendo', async () => {
  login()
  server.use(http.get('*/api/listings', () =>
    HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })))
  renderHome()
  await screen.findByText('TV 50"')

  await userEvent.type(searchBox(), 'bicicleta{Enter}')
  await vi.waitFor(() => expect(currentSearch()).toBe('?q=bicicleta'))
  await userEvent.click(scopeButton('Todos'))

  expect(localStorage.getItem(FEED_SCOPE_KEY)).toBe('todos')
  const stored = Array.from({ length: localStorage.length }, (_, i) => localStorage.getItem(localStorage.key(i)!) ?? '')
  expect(stored.some(v => v.includes('bicicleta'))).toBe(false)
  expect(sessionStorage.length).toBe(0)
})

test('voltar no histórico traz a busca anterior, com o campo e a lista dela', async () => {
  const seen: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const q = new URL(request.url).searchParams.get('q')
    seen.push(q)
    return HttpResponse.json({ items: [makeListing({ id: q ?? 'tudo', title: q ? `Resultado ${q}` : 'TV 50"' })], has_more: false })
  }))
  renderHome()
  await screen.findByText('TV 50"')

  await userEvent.type(searchBox(), 'bike{Enter}')
  await screen.findByText('Resultado bike')
  await userEvent.clear(searchBox())
  await userEvent.type(searchBox(), 'sofa{Enter}')
  await screen.findByText('Resultado sofa')

  await userEvent.click(screen.getByRole('button', { name: 'voltar no histórico' }))
  expect(await screen.findByText('Resultado bike')).toBeInTheDocument()
  expect(currentSearch()).toBe('?q=bike')
  expect(searchBox()).toHaveValue('bike')

  await userEvent.click(screen.getByRole('button', { name: 'voltar no histórico' }))
  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
  expect(currentSearch()).toBe('')
  expect(searchBox()).toHaveValue('')
  expect(seen).toEqual([null, 'bike', 'sofa', 'bike', null])
})

test('o aviso de busca longa é anunciado e some ao digitar ou ao trocar de categoria', async () => {
  server.use(http.get('*/api/listings', () => HttpResponse.json({ items: [makeListing()], has_more: false })))
  renderHome()
  await screen.findByText('TV 50"')
  const pasteLong = async () => {
    await userEvent.click(searchBox())
    await userEvent.paste('a'.repeat(101))
    await userEvent.keyboard('{Enter}')
  }

  await pasteLong()
  expect(screen.getByRole('alert')).toHaveTextContent('A busca pode ter até 100 caracteres')
  await userEvent.type(searchBox(), 'b')
  expect(screen.getByRole('alert')).toHaveTextContent('')
  expect(searchBox()).not.toHaveAccessibleDescription()

  await userEvent.clear(searchBox())
  await pasteLong()
  expect(screen.getByRole('alert')).toHaveTextContent('A busca pode ter até 100 caracteres')
  await userEvent.click(screen.getByRole('button', { name: 'Venda' }))
  await vi.waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent(''))
  expect(searchBox()).not.toHaveAccessibleDescription()
})

test('o limite de 100 conta letras depois de aparar, como a API', async () => {
  const seen: (string | null)[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    seen.push(new URL(request.url).searchParams.get('q'))
    return HttpResponse.json({ items: [makeListing()], has_more: false })
  }))
  renderHome()
  await screen.findByText('TV 50"')

  // 100 emojis (200 unidades UTF-16) com espaços nas pontas: 100 caracteres para a API.
  const emojis = '🚲'.repeat(100)
  await userEvent.click(searchBox())
  await userEvent.paste(`  ${emojis}  `)
  await userEvent.keyboard('{Enter}')
  await vi.waitFor(() => expect(seen).toEqual([null, emojis]))

  await userEvent.clear(searchBox())
  await userEvent.click(searchBox())
  await userEvent.paste('a'.repeat(101))
  await userEvent.keyboard('{Enter}')
  expect(screen.getByRole('alert')).toHaveTextContent('A busca pode ter até 100 caracteres')
  await new Promise(r => setTimeout(r, 20))
  expect(seen).toEqual([null, emojis])
})

test('confirmar a mesma busca de novo não grava outra entrada no histórico', async () => {
  server.use(http.get('*/api/listings', ({ request }) => {
    const q = new URL(request.url).searchParams.get('q')
    return HttpResponse.json({ items: [makeListing({ id: q ?? 'tudo', title: q ? `Resultado ${q}` : 'TV 50"' })], has_more: false })
  }))
  renderHome()
  await screen.findByText('TV 50"')

  await userEvent.type(searchBox(), 'bike{Enter}')
  await screen.findByText('Resultado bike')
  await userEvent.type(searchBox(), '{Enter}')
  await userEvent.type(searchBox(), '{Enter}')

  await userEvent.click(screen.getByRole('button', { name: 'voltar no histórico' }))
  expect(await screen.findByText('TV 50"')).toBeInTheDocument()
  expect(currentSearch()).toBe('')
})

test('recusa 400 em q sem mensagem da API mostra um aviso neutro', async () => {
  server.use(http.get('*/api/listings', ({ request }) => {
    if (new URL(request.url).searchParams.get('q')) return HttpResponse.json({ field: 'q' }, { status: 400 })
    return HttpResponse.json({ items: [makeListing()], has_more: false })
  }))
  renderHome('/?q=' + 'a'.repeat(101))

  await vi.waitFor(() => expect(searchBox()).toHaveAccessibleDescription('Busca inválida'))
})

// --- Busca ao digitar (pausa de 300 ms, #109) ---

describe('busca ao digitar', () => {
  // Timers falsos para controlar a pausa. O tempo também corre sozinho (shouldAdvanceTime), para as
  // esperas do Testing Library continuarem funcionando; por isso "antes da pausa" confere em 150 ms,
  // com folga para o tempo real que corre junto numa máquina lenta.
  let user: ReturnType<typeof userEvent.setup>
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ['setTimeout', 'clearTimeout'] })
    user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
  })
  afterEach(() => { vi.useRealTimers() })
  const wait = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms) })

  // Responde "Resultado <q>" (ou a TV, sem busca) e anota cada q pedido.
  const recordQueries = () => {
    const seen: (string | null)[] = []
    server.use(http.get('*/api/listings', ({ request }) => {
      const q = new URL(request.url).searchParams.get('q')
      seen.push(q)
      return HttpResponse.json({ items: [makeListing({ id: q ?? 'tudo', title: q ? `Resultado ${q}` : 'TV 50"' })], has_more: false })
    }))
    return seen
  }

  test('digitar duas letras e esperar a pausa atualiza a lista e o endereço, sem Enter', async () => {
    const seen = recordQueries()
    renderHome()
    await screen.findByText('TV 50"')

    await user.type(searchBox(), 'tv')
    await wait(300)

    expect(await screen.findByText('Resultado tv')).toBeInTheDocument()
    expect(currentSearch()).toBe('?q=tv')
    expect(seen).toEqual([null, 'tv'])
  })

  test('digitação contínua faz uma única requisição, no fim da pausa', async () => {
    const seen = recordQueries()
    renderHome()
    await screen.findByText('TV 50"')

    // Uma tecla a cada 100 ms: a digitação dura 900 ms, mais que a pausa, mas nenhum intervalo chega a
    // 300 ms. Cada tecla tem que reiniciar a espera; senão sairia uma busca por "bic" no meio.
    const slowTyper = userEvent.setup({ delay: 100, advanceTimers: vi.advanceTimersByTime })
    await slowTyper.type(searchBox(), 'bicicleta')
    await wait(150)
    expect(seen).toEqual([null])

    await wait(200)
    await screen.findByText('Resultado bicicleta')
    await wait(1000)
    expect(seen).toEqual([null, 'bicicleta'])
  })

  test('sair da Home durante a pausa cancela a busca que ela faria', async () => {
    const seen = recordQueries()
    renderHome()
    await screen.findByText('TV 50"')

    await user.type(searchBox(), 'mesa')
    await user.click(screen.getByRole('link', { name: /TV 50"/ }))
    expect(screen.getByText('outra página: /listings/tudo')).toBeInTheDocument()
    await wait(1000)

    expect(screen.getByText('outra página: /listings/tudo')).toBeInTheDocument()
    expect(seen).toEqual([null])
  })

  test('a resposta de uma busca antiga não sobrescreve a mais recente', async () => {
    let releaseOld!: () => void
    const oldGate = new Promise<void>(r => { releaseOld = r })
    server.use(http.get('*/api/listings', async ({ request }) => {
      const q = new URL(request.url).searchParams.get('q')
      if (q === 'bi') await oldGate
      return HttpResponse.json({ items: [makeListing({ id: q ?? 'tudo', title: q ? `Resultado ${q}` : 'TV 50"' })], has_more: false })
    }))
    renderHome()
    await screen.findByText('TV 50"')

    await user.type(searchBox(), 'bi')
    await wait(300) // "bi" fica pendurada
    await user.type(searchBox(), 'ke')
    await wait(300)
    expect(await screen.findByText('Resultado bike')).toBeInTheDocument()

    releaseOld()
    await wait(50)
    expect(screen.queryByText('Resultado bi')).not.toBeInTheDocument()
    expect(screen.getByText('Resultado bike')).toBeInTheDocument()
  })

  test('com uma letra, a pausa não chama a API nem mostra aviso, e a lista atual fica', async () => {
    const seen = recordQueries()
    renderHome('/?q=bike')
    await screen.findByText('Resultado bike')

    await user.clear(searchBox())
    await user.type(searchBox(), ' a ')
    await wait(1000)

    expect(screen.getByRole('alert')).toHaveTextContent('')
    expect(searchBox()).not.toHaveAccessibleDescription()
    expect(seen).toEqual(['bike'])
    expect(currentSearch()).toBe('?q=bike')
    expect(screen.getByText('Resultado bike')).toBeInTheDocument()
  })

  test('Enter busca na hora, sem esperar a pausa nem repetir depois dela', async () => {
    const seen = recordQueries()
    renderHome()
    await screen.findByText('TV 50"')

    await user.type(searchBox(), 'mesa{Enter}')
    expect(await screen.findByText('Resultado mesa')).toBeInTheDocument()
    expect(currentSearch()).toBe('?q=mesa')

    await wait(1000)
    expect(seen).toEqual([null, 'mesa'])
  })

  test('apagar o campo e esperar a pausa volta ao feed sem busca', async () => {
    const seen = recordQueries()
    renderHome('/?q=bike')
    await screen.findByText('Resultado bike')

    await user.clear(searchBox())
    await wait(300)

    expect(await screen.findByText('TV 50"')).toBeInTheDocument()
    expect(currentSearch()).toBe('')
    expect(seen).toEqual(['bike', null])
  })

  test('o espaço digitado no meio da busca não some quando a pausa grava o endereço', async () => {
    const seen = recordQueries()
    renderHome()
    await screen.findByText('TV 50"')

    await user.type(searchBox(), 'bicicleta ')
    await wait(300)
    await screen.findByText('Resultado bicicleta')
    expect(searchBox()).toHaveValue('bicicleta ')

    await user.type(searchBox(), 'azul')
    await wait(300)
    expect(await screen.findByText('Resultado bicicleta azul')).toBeInTheDocument()
    expect(seen).toEqual([null, 'bicicleta', 'bicicleta azul'])
  })

  test('digitar por cima de uma busca do Enter não a apaga do histórico; voltar a restaura', async () => {
    const seen = recordQueries()
    renderHome()
    await screen.findByText('TV 50"')

    await user.type(searchBox(), 'bike{Enter}') // Enter cria a entrada /?q=bike
    await screen.findByText('Resultado bike')
    await user.type(searchBox(), '{Backspace}{Backspace}')
    await wait(300) // pausa no meio: "bi" cria uma entrada nova, sem tocar em /?q=bike
    await screen.findByText('Resultado bi')
    await user.type(searchBox(), 'cicleta')
    await wait(300) // e a pausa seguinte troca essa mesma entrada
    await screen.findByText('Resultado bicicleta')

    await user.click(screen.getByRole('button', { name: 'voltar no histórico' }))
    expect(await screen.findByText('Resultado bike')).toBeInTheDocument()
    expect(currentSearch()).toBe('?q=bike')
    expect(searchBox()).toHaveValue('bike')

    await user.click(screen.getByRole('button', { name: 'voltar no histórico' }))
    expect(await screen.findByText('TV 50"')).toBeInTheDocument()
    expect(searchBox()).toHaveValue('')
    expect(seen).toEqual([null, 'bike', 'bi', 'bicicleta', 'bike', null])
  })

  test('apagar o campo numa busca do Enter cria uma entrada nova, sem feed repetido', async () => {
    recordQueries()
    renderHome()
    await screen.findByText('TV 50"')

    await user.type(searchBox(), 'bike{Enter}')
    await screen.findByText('Resultado bike')
    await user.clear(searchBox())
    await wait(300)
    expect(await screen.findByText('TV 50"')).toBeInTheDocument()

    // O voltar traz a busca de volta (com o feed trocado no lugar dela, ficaria no mesmo feed).
    await user.click(screen.getByRole('button', { name: 'voltar no histórico' }))
    expect(await screen.findByText('Resultado bike')).toBeInTheDocument()
    expect(currentSearch()).toBe('?q=bike')
  })

  test('"Limpar busca" numa busca criada pela digitação volta ao feed anterior, sem empilhar outro', async () => {
    recordQueries()
    renderHome()
    await screen.findByText('TV 50"')

    await user.type(searchBox(), 'mesa{Enter}')
    await screen.findByText('Resultado mesa')
    await user.clear(searchBox())
    await user.keyboard('{Enter}') // feed sem busca, entrada nova
    await screen.findByText('TV 50"')
    await user.type(searchBox(), 'tv')
    await wait(300)
    await screen.findByText('Resultado tv')

    await user.click(screen.getByRole('button', { name: 'Limpar busca' }))
    expect(await screen.findByText('TV 50"')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'voltar no histórico' }))
    expect(await screen.findByText('Resultado mesa')).toBeInTheDocument()
  })

  test('depois de apagar e voltar ao feed, digitar de novo cria uma busca a partir dele', async () => {
    const seen = recordQueries()
    renderHome()
    await screen.findByText('TV 50"')
    await user.type(searchBox(), 'tv')
    await wait(300)
    await screen.findByText('Resultado tv')

    await user.clear(searchBox())
    await wait(300) // volta ao feed
    await user.type(searchBox(), 'ca')
    expect(searchBox()).toHaveValue('ca')
    await wait(300)
    expect(await screen.findByText('Resultado ca')).toBeInTheDocument()
    expect(currentSearch()).toBe('?q=ca')

    // "ca" saiu do feed: voltar leva a ele, não substituiu a entrada do feed.
    await user.click(screen.getByRole('button', { name: 'voltar no histórico' }))
    expect(await screen.findByText('TV 50"')).toBeInTheDocument()
    expect(seen).toEqual([null, 'tv', null, 'ca', null])
  })

  test('a primeira busca pela pausa cria uma entrada; continuar digitando a troca; voltar leva ao feed sem busca', async () => {
    const seen = recordQueries()
    renderHome()
    await screen.findByText('TV 50"')

    await user.type(searchBox(), 'tv')
    await wait(300)
    await screen.findByText('Resultado tv')
    await user.type(searchBox(), 'x')
    await wait(300)
    await screen.findByText('Resultado tvx')

    await user.click(screen.getByRole('button', { name: 'voltar no histórico' }))
    expect(await screen.findByText('TV 50"')).toBeInTheDocument()
    expect(currentSearch()).toBe('')
    expect(searchBox()).toHaveValue('')
    expect(seen).toEqual([null, 'tv', 'tvx', null])
  })

  test('apagar o campo numa busca criada pela digitação volta à entrada anterior, sem empilhar outro feed', async () => {
    recordQueries()
    renderHome()
    await screen.findByText('TV 50"')

    await user.type(searchBox(), 'mesa{Enter}') // /?q=mesa
    await screen.findByText('Resultado mesa')
    await user.clear(searchBox())
    await user.keyboard('{Enter}') // / (feed sem busca, entrada nova)
    await screen.findByText('TV 50"')
    await user.type(searchBox(), 'tv')
    await wait(300) // /?q=tv, entrada criada pela digitação
    await screen.findByText('Resultado tv')

    await user.clear(searchBox())
    await wait(300) // volta à entrada do feed sem busca
    expect(await screen.findByText('TV 50"')).toBeInTheDocument()
    expect(currentSearch()).toBe('')

    // Sem um segundo feed sem busca empilhado, o voltar vai direto para "mesa".
    await user.click(screen.getByRole('button', { name: 'voltar no histórico' }))
    expect(await screen.findByText('Resultado mesa')).toBeInTheDocument()
    expect(currentSearch()).toBe('?q=mesa')
    expect(searchBox()).toHaveValue('mesa')
  })

  test('voltar no histórico durante a pausa cancela a busca que ela faria', async () => {
    const seen = recordQueries()
    renderHome()
    await screen.findByText('TV 50"')

    await user.type(searchBox(), 'bike{Enter}')
    await screen.findByText('Resultado bike')
    await user.type(searchBox(), 'x') // "bikex" agendada
    await user.click(screen.getByRole('button', { name: 'voltar no histórico' }))
    await wait(1000)

    expect(await screen.findByText('TV 50"')).toBeInTheDocument()
    expect(currentSearch()).toBe('')
    expect(searchBox()).toHaveValue('')
    expect(seen).toEqual([null, 'bike', null])
  })

  test('"Limpar busca" cancela a busca que a pausa faria', async () => {
    const seen = recordQueries()
    renderHome('/?q=bike')
    await screen.findByText('Resultado bike')

    await user.type(searchBox(), 'x')
    await user.click(screen.getByRole('button', { name: 'Limpar busca' }))
    await wait(1000)

    expect(await screen.findByText('TV 50"')).toBeInTheDocument()
    expect(searchBox()).toHaveValue('')
    expect(seen).toEqual(['bike', null])
  })
})

test('filtro Aluguel pede category=rent mantendo o alcance escolhido', async () => {
  login()
  const seen: string[] = []
  server.use(http.get('*/api/listings', ({ request }) => {
    const q = new URL(request.url).searchParams
    seen.push(`${q.get('scope')}:${q.get('category')}`)
    return HttpResponse.json({ items: [makeListing()], has_more: false, completed_with_neighbors: false })
  }))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')

  await userEvent.click(screen.getByRole('button', { name: 'Aluguel' }))
  await vi.waitFor(() => expect(seen.at(-1)).toBe('bairro:rent'))

  await userEvent.click(scopeButton('Bairros vizinhos'))
  await vi.waitFor(() => expect(seen.at(-1)).toBe('vizinhos:rent'))

  await userEvent.click(scopeButton('Todos'))
  await vi.waitFor(() => expect(seen.at(-1)).toBe('todos:rent'))
})

// --- Blocos, faixa do visitante e feed vazio (#181) ---

const neighborsPage = (page: number | null) => ({
  items: page === 2
    ? [makeListing({ id: 'v3', title: 'Vizinho C', neighborhood_id: 'n2', neighborhood_name: 'Vila Fátima' })]
    : [
        makeListing({ id: 'a1', title: 'Do bairro A', neighborhood_id: 'n1', neighborhood_name: 'Vila Barros' }),
        makeListing({ id: 'v1', title: 'Vizinho B', neighborhood_id: 'n2', neighborhood_name: 'Vila Fátima' }),
      ],
  has_more: page !== 2,
  completed_with_neighbors: true,
})

test('completado com vizinhos, o feed vira dois blocos com título, separados por neighborhood_id', async () => {
  login()
  server.use(http.get('*/api/listings', ({ request }) =>
    HttpResponse.json(neighborsPage(new URL(request.url).searchParams.get('page') === '2' ? 2 : 1))))
  renderAt(<HomePage />)
  await screen.findByText('Do bairro A')

  const own = screen.getByRole('region', { name: 'Em Vila Barros' })
  const neighbors = screen.getByRole('region', { name: 'Nos bairros vizinhos' })
  expect(within(own).getByText('Do bairro A')).toBeInTheDocument()
  expect(within(own).queryByText('Vizinho B')).not.toBeInTheDocument()
  expect(within(neighbors).getByText('Vizinho B')).toBeInTheDocument()

  // Carregar mais: o anúncio novo cai no bloco certo.
  await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))
  await within(neighbors).findByText('Vizinho C')
  expect(within(own).queryByText('Vizinho C')).not.toBeInTheDocument()
})

test('sem completar, não há blocos nem títulos de bloco', async () => {
  login()
  server.use(http.get('*/api/listings', () =>
    HttpResponse.json({ items: [makeListing({ neighborhood_id: 'n1' })], has_more: false, completed_with_neighbors: false })))
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')
  expect(screen.queryByRole('region', { name: 'Nos bairros vizinhos' })).not.toBeInTheDocument()
})

test('visitante vê a faixa do CEP; logado não', async () => {
  server.use(http.get('*/api/listings', () => HttpResponse.json({ items: [makeListing()], has_more: false })))
  const { unmount } = renderAt(<HomePage />)
  await screen.findByText('TV 50"')
  expect(screen.getByText(/O CEP define o seu bairro/)).toBeInTheDocument()
  expect(within(screen.getByRole('complementary', { name: 'Como funciona' })).getByRole('link', { name: 'Criar conta' }))
    .toHaveAttribute('href', '/register')
  unmount()

  login()
  renderAt(<HomePage />)
  await screen.findByText('TV 50"')
  expect(screen.queryByText(/O CEP define o seu bairro/)).not.toBeInTheDocument()
})

test('feed inteiro vazio convida a anunciar', async () => {
  login()
  localStorage.setItem(FEED_SCOPE_KEY, 'todos')
  server.use(http.get('*/api/listings', () => HttpResponse.json({ items: [], has_more: false })))
  renderAt(<HomePage />)
  await screen.findByText('Ainda não há anúncios.')
  expect(screen.getByRole('link', { name: 'Anunciar' })).toHaveAttribute('href', '/listings/new')
})

describe('convite do feed vazio', () => {
  const emptyFeed = () => server.use(http.get('*/api/listings', () => HttpResponse.json({ items: [], has_more: false })))

  test('visitante vê o link Anunciar', async () => {
    emptyFeed()
    renderAt(<HomePage />)
    const box = await screen.findByTestId('feed-empty')
    expect(within(box).getByRole('link', { name: 'Anunciar' })).toHaveAttribute('href', '/listings/new')
  })

  test('logado com e-mail não confirmado não vê o link', async () => {
    useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({
      neighborhood_id: 'n1', neighborhood_name: 'Vila Barros', neighborhood_kind: 'bairro',
      publish_refusal: 'Confirme seu e-mail para anunciar',
    }))
    emptyFeed()
    renderAt(<HomePage />)
    const box = await screen.findByTestId('feed-empty')
    expect(within(box).getByText('Seja o primeiro a anunciar no seu bairro.')).toBeInTheDocument()
    expect(within(box).queryByRole('link', { name: 'Anunciar' })).not.toBeInTheDocument()
  })

  test('em "Todos" o texto não fala do bairro', async () => {
    emptyFeed()
    renderAt(<HomePage />)
    const box = await screen.findByTestId('feed-empty')
    expect(within(box).getByText('Seja o primeiro a anunciar.')).toBeInTheDocument()
    expect(box).not.toHaveTextContent('no seu bairro')
  })
})

describe('filtros de Imóveis', () => {
  const params = (request: Request) => {
    const q = new URL(request.url).searchParams
    return ['scope', 'category', 'purpose', 'property_type', 'q'].map(k => `${k}=${q.get(k) ?? ''}`).join('&')
  }

  test('o chip Imóveis mostra os filtros de finalidade e tipo; as outras categorias não', async () => {
    server.use(http.get('*/api/listings', () => HttpResponse.json({ items: [], has_more: false })))
    renderAt(<HomePage />)
    await screen.findByText('Ainda não há anúncios.')
    expect(screen.queryByRole('group', { name: 'Finalidade' })).toBeNull()

    await userEvent.click(screen.getByRole('button', { name: 'Imóveis' }))
    expect(within(screen.getByRole('group', { name: 'Finalidade' })).getAllByRole('button').map(b => b.textContent))
      .toEqual(['Qualquer finalidade', 'Venda', 'Aluguel'])
    expect(within(screen.getByRole('group', { name: 'Tipo de imóvel' })).getAllByRole('button').map(b => b.textContent))
      .toEqual(['Qualquer tipo', 'Casa', 'Apartamento', 'Quarto ou kitnet', 'Terreno', 'Comercial'])

    await userEvent.click(within(screen.getByRole('group', { name: 'Categoria' })).getByRole('button', { name: 'Serviço' }))
    expect(screen.queryByRole('group', { name: 'Finalidade' })).toBeNull()
  })

  test('finalidade e tipo vão na requisição junto com a busca e o alcance; sair de Imóveis os limpa', async () => {
    login()
    localStorage.setItem(FEED_SCOPE_KEY, 'vizinhos')
    const seen: string[] = []
    server.use(http.get('*/api/listings', ({ request }) => {
      seen.push(params(request))
      return HttpResponse.json({ items: [], has_more: false })
    }))
    renderAt(<HomePage />, { route: '/?q=garagem' })
    await screen.findByText(/Nada encontrado/)
    const categories = () => within(screen.getByRole('group', { name: 'Categoria' }))

    await userEvent.click(categories().getByRole('button', { name: 'Imóveis' }))
    await userEvent.click(within(screen.getByRole('group', { name: 'Finalidade' })).getByRole('button', { name: 'Aluguel' }))
    await userEvent.click(screen.getByRole('button', { name: 'Casa' }))
    await vi.waitFor(() => expect(seen.at(-1)).toBe('scope=vizinhos&category=property&purpose=rent&property_type=house&q=garagem'))

    await userEvent.click(categories().getByRole('button', { name: 'Desapego' }))
    await vi.waitFor(() => expect(seen.at(-1)).toBe('scope=vizinhos&category=giveaway&purpose=&property_type=&q=garagem'))

    // Voltando a Imóveis, os filtros começam limpos.
    await userEvent.click(categories().getByRole('button', { name: 'Imóveis' }))
    await vi.waitFor(() => expect(seen.at(-1)).toBe('scope=vizinhos&category=property&purpose=&property_type=&q=garagem'))
    expect(screen.getByRole('button', { name: 'Qualquer finalidade' })).toHaveAttribute('aria-pressed', 'true')
  })

  test('tocar de novo no chip Imóveis mantém finalidade e tipo e não refaz a busca', async () => {
    const seen: string[] = []
    server.use(http.get('*/api/listings', ({ request }) => {
      seen.push(params(request))
      return HttpResponse.json({ items: [], has_more: false })
    }))
    renderAt(<HomePage />)
    await screen.findByText('Ainda não há anúncios.')
    await userEvent.click(screen.getByRole('button', { name: 'Imóveis' }))
    await userEvent.click(within(screen.getByRole('group', { name: 'Finalidade' })).getByRole('button', { name: 'Aluguel' }))
    await userEvent.click(screen.getByRole('button', { name: 'Casa' }))
    const filtered = 'scope=&category=property&purpose=rent&property_type=house&q='
    await vi.waitFor(() => expect(seen.at(-1)).toBe(filtered))
    const count = seen.length

    await userEvent.click(within(screen.getByRole('group', { name: 'Categoria' })).getByRole('button', { name: 'Imóveis' }))
    expect(within(screen.getByRole('group', { name: 'Finalidade' })).getByRole('button', { name: 'Aluguel' })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('button', { name: 'Casa' })).toHaveAttribute('aria-pressed', 'true')
    expect(seen).toHaveLength(count)
    expect(seen.at(-1)).toBe(filtered)
  })

  test('sem resultado, avisa e "Ver todos os imóveis" tira finalidade e tipo', async () => {
    server.use(http.get('*/api/listings', ({ request }) => {
      const q = new URL(request.url).searchParams
      return HttpResponse.json({ items: q.get('property_type') ? [] : [makeListing({ id: 'i1', title: 'Casa na rua 5', category: 'property' })], has_more: false })
    }))
    renderAt(<HomePage />)
    await userEvent.click(screen.getByRole('button', { name: 'Imóveis' }))
    await screen.findByText('Casa na rua 5')
    await userEvent.click(screen.getByRole('button', { name: 'Terreno' }))
    await screen.findByText('Ainda não há anúncios nesta categoria.')

    await userEvent.click(screen.getByRole('button', { name: 'Ver todos os imóveis' }))
    await screen.findByText('Casa na rua 5')
    expect(screen.getByRole('button', { name: 'Imóveis' })).toHaveAttribute('aria-pressed', 'true')
  })

  test('troca rápida de filtro: a resposta antiga não sobrescreve a nova', async () => {
    let releaseOld!: () => void
    const gate = new Promise<void>(r => { releaseOld = r })
    server.use(http.get('*/api/listings', async ({ request }) => {
      const q = new URL(request.url).searchParams
      if (q.get('property_type') === 'land') {
        await gate
        return HttpResponse.json({ items: [makeListing({ id: 'v', title: 'Terreno antigo', category: 'property' })], has_more: false })
      }
      if (q.get('property_type') === 'room') return HttpResponse.json({ items: [makeListing({ id: 'a', title: 'Kitnet nova', category: 'property' })], has_more: false })
      return HttpResponse.json({ items: [], has_more: false })
    }))
    renderAt(<HomePage />)
    await userEvent.click(screen.getByRole('button', { name: 'Imóveis' }))
    await screen.findByText('Ainda não há anúncios nesta categoria.')
    await userEvent.click(screen.getByRole('button', { name: 'Terreno' }))
    await userEvent.click(screen.getByRole('button', { name: 'Quarto ou kitnet' }))
    await screen.findByText('Kitnet nova')

    releaseOld()
    await act(async () => { await new Promise(r => setTimeout(r, 20)) })
    expect(screen.getByText('Kitnet nova')).toBeInTheDocument()
    expect(screen.queryByText('Terreno antigo')).toBeNull()
  })
})

test('o carrossel de destaques fica entre a busca e os filtros', async () => {
  server.use(
    http.get('*/api/listings', () => HttpResponse.json({ items: [], has_more: false })),
    http.get('*/api/highlights/carousel', () => HttpResponse.json({ items: [{
      id: 'h1', kind: 'event', title: 'Festa do bairro', summary: '', location: 'Clube', ticket_price: 'Grátis',
      starts_at: '2026-12-20T23:00:00Z', ends_at: null, neighborhood_id: 'n1', neighborhood_name: 'Parque Cecap',
      neighborhood_kind: 'bairro', banner_photo: null, sponsored: true,
    }] })),
  )
  renderAt(<HomePage />)
  const carousel = await screen.findByRole('region', { name: 'Destaques' })
  const search = screen.getByRole('search')
  const filters = screen.getByRole('group', { name: 'Categoria' })
  expect(search.compareDocumentPosition(carousel) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(carousel.compareDocumentPosition(filters) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  await screen.findByText('Ainda não há anúncios.')
})

test('sem destaque a home não mostra o carrossel', async () => {
  server.use(http.get('*/api/listings', () => HttpResponse.json({ items: [], has_more: false })))
  renderAt(<HomePage />)
  await screen.findByText('Ainda não há anúncios.')
  expect(screen.queryByRole('region', { name: 'Destaques' })).toBeNull()
})
