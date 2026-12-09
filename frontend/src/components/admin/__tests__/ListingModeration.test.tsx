import { fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { MemoryRouter } from 'react-router-dom'
import ListingModeration from '../ListingModeration'
import { server } from '../../../test/server'
import { makeListing } from '../../../test/fixtures'
import type { AdminListing } from '../../../api/types'
import { useOpenReportsStore } from '../../../store/openReportsStore'

const makeAdminListing = (o: Partial<AdminListing> = {}): AdminListing => ({
  ...makeListing(),
  neighborhood_id: 'n1', neighborhood_name: 'Parque Cecap', neighborhood_kind: 'bairro',
  owner: { name: 'Ana', email: 'ana@example.com' },
  ...o,
})
const page = (items: AdminListing[], has_more = false) => HttpResponse.json({ items, has_more, page_size: 20 })

// Guarda a query de cada GET /admin/listings e responde com `respond`.
function serve(respond: (params: URLSearchParams) => Response | Promise<Response>) {
  const calls: URLSearchParams[] = []
  server.use(http.get('*/api/admin/listings', ({ request }) => {
    const params = new URL(request.url).searchParams
    calls.push(params)
    return respond(params)
  }))
  return calls
}

const renderIt = () => render(<MemoryRouter><ListingModeration /></MemoryRouter>)

// Remover o anúncio resolve as denúncias dele: a tela pede de novo o contador do menu.
beforeEach(() => {
  server.use(http.get('*/api/admin/reports/open-count', () => HttpResponse.json({ open: 0 })))
})

test('lista anúncios em qualquer status com categoria, bairro, dono e data, pela rota do admin', async () => {
  serve(() => page([
    makeAdminListing({ id: 'a', title: 'Bicicleta', status: 'active', category: 'sale' }),
    makeAdminListing({ id: 'p', title: 'Sofá', status: 'paused', category: 'giveaway' }),
    makeAdminListing({ id: 's', title: 'Geladeira', status: 'sold' }),
    makeAdminListing({ id: 'e', title: 'Aula de violão', status: 'expired', category: 'service',
      neighborhood_name: 'Cunha', neighborhood_kind: 'cidade', owner: { name: 'Caio', email: 'caio@example.com' } }),
  ]))
  renderIt()

  const active = (await screen.findByText('Bicicleta')).closest<HTMLElement>('tr, li')!
  expect(within(active).getByText('Ativo')).toBeInTheDocument()
  expect(within(active).getByText(/Venda/)).toBeInTheDocument()
  expect(within(active).getByRole('button', { name: 'Parque Cecap' })).toBeInTheDocument()
  expect(within(active).getByRole('button', { name: 'Ana' })).toBeInTheDocument()
  expect(within(active).getByText(/ana@example\.com/)).toBeInTheDocument()
  expect(within(active).getByText(/01\/08\/2026/)).toBeInTheDocument()
  // Só o anúncio ativo abre o detalhe: os outros dariam 404 para quem não é o dono.
  expect(within(active).getByRole('link', { name: 'Bicicleta' })).toHaveAttribute('href', '/listings/a')

  const paused = screen.getByText('Sofá').closest<HTMLElement>('tr, li')!
  expect(within(paused).getByText('Pausado')).toBeInTheDocument()
  expect(within(paused).queryByRole('link')).not.toBeInTheDocument()
  expect(within(screen.getByText('Geladeira').closest<HTMLElement>('tr, li')!).getByText('Vendido')).toBeInTheDocument()
  const expired = screen.getByText('Aula de violão').closest<HTMLElement>('tr, li')!
  expect(within(expired).getByText('Expirado')).toBeInTheDocument()
  expect(within(expired).queryByRole('link')).not.toBeInTheDocument()
  expect(within(screen.getByText('Geladeira').closest<HTMLElement>('tr, li')!).queryByRole('link')).not.toBeInTheDocument()
  expect(within(expired).getByRole('button', { name: 'Cunha (cidade toda)' })).toBeInTheDocument()
})

test('não mostra telefone nem WhatsApp na lista', async () => {
  // O tipo não tem esses campos; o cast simula uma API que mandasse contato por engano.
  const comContato = { ...makeAdminListing({ title: 'Bicicleta' }), contact_phone: '11988887777', contact_whatsapp: '11977776666' } as AdminListing
  serve(() => page([comContato]))
  renderIt()

  const item = (await screen.findByText('Bicicleta')).closest<HTMLElement>('tr, li')!
  expect(item).not.toHaveTextContent('11988887777')
  expect(item).not.toHaveTextContent('11977776666')
})

test('filtros de status e categoria mandam os parâmetros', async () => {
  const calls = serve(() => page([makeAdminListing({ title: 'Bicicleta' })]))
  renderIt()
  await screen.findByText('Bicicleta')
  expect(calls[0].get('status')).toBeNull()
  expect(calls[0].get('page')).toBe('1')

  await userEvent.selectOptions(screen.getByLabelText('Status'), 'paused')
  await vi.waitFor(() => expect(calls.at(-1)?.get('status')).toBe('paused'))

  await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'rent')
  await vi.waitFor(() => expect(calls.at(-1)?.get('category')).toBe('rent'))
  expect(calls.at(-1)?.get('status')).toBe('paused')

  await userEvent.selectOptions(screen.getByLabelText('Status'), '')
  await vi.waitFor(() => expect(calls.at(-1)?.get('status')).toBeNull())
})

test('busca manda q depois da pausa e só a partir de 2 caracteres', async () => {
  const calls = serve(() => page([makeAdminListing({ title: 'Bicicleta' })]))
  renderIt()
  await screen.findByText('Bicicleta')

  await userEvent.type(screen.getByLabelText('Buscar'), 'b')
  await new Promise(r => setTimeout(r, 400))
  expect(calls.every(c => c.get('q') === null)).toBe(true)

  await userEvent.type(screen.getByLabelText('Buscar'), 'ic')
  await vi.waitFor(() => expect(calls.at(-1)?.get('q')).toBe('bic'))

  await userEvent.clear(screen.getByLabelText('Buscar'))
  await vi.waitFor(() => expect(calls.at(-1)?.get('q')).toBeNull())
})

test('Enter busca na hora', async () => {
  const calls = serve(() => page([makeAdminListing({ title: 'Bicicleta' })]))
  renderIt()
  await screen.findByText('Bicicleta')

  await userEvent.type(screen.getByLabelText('Buscar'), 'sofá{Enter}')
  expect(calls.at(-1)?.get('q')).toBe('sofá')
})

test('busca longa demais avisa sem chamar a API', async () => {
  const calls = serve(() => page([makeAdminListing({ title: 'Bicicleta' })]))
  renderIt()
  await screen.findByText('Bicicleta')

  await userEvent.click(screen.getByLabelText('Buscar'))
  await userEvent.paste('a'.repeat(101))
  await userEvent.keyboard('{Enter}')

  expect(screen.getByText('A busca pode ter até 100 caracteres')).toBeInTheDocument()
  expect(calls.every(c => c.get('q') === null)).toBe(true)
})

test('clicar no dono e no bairro filtra por eles, com chips que tiram o filtro', async () => {
  const calls = serve(() => page([makeAdminListing({ title: 'Bicicleta', user_id: 'u7', neighborhood_id: 'n3' })]))
  renderIt()
  await screen.findByText('Bicicleta')

  await userEvent.click(screen.getByRole('button', { name: 'Ana' }))
  await vi.waitFor(() => expect(calls.at(-1)?.get('user_id')).toBe('u7'))
  expect(screen.getByText('Dono: Ana')).toBeInTheDocument()

  await userEvent.click(await screen.findByRole('button', { name: 'Parque Cecap' }))
  await vi.waitFor(() => expect(calls.at(-1)?.get('neighborhood_id')).toBe('n3'))
  expect(calls.at(-1)?.get('user_id')).toBe('u7')
  expect(screen.getByText('Bairro: Parque Cecap')).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Tirar o filtro Dono: Ana' }))
  await vi.waitFor(() => expect(calls.at(-1)?.get('user_id')).toBeNull())
  expect(calls.at(-1)?.get('neighborhood_id')).toBe('n3')
  expect(screen.queryByText('Dono: Ana')).not.toBeInTheDocument()
})

test('Carregar mais pede a página seguinte com os mesmos filtros', async () => {
  const calls = serve(params => params.get('page') === '2'
    ? page([makeAdminListing({ id: 'b', title: 'Sofá' })])
    : page([makeAdminListing({ id: 'a', title: 'Bicicleta' })], true))
  renderIt()
  await screen.findByText('Bicicleta')
  await userEvent.selectOptions(screen.getByLabelText('Status'), 'sold')
  await vi.waitFor(() => expect(calls.at(-1)?.get('status')).toBe('sold'))

  await userEvent.click(await screen.findByRole('button', { name: 'Carregar mais' }))

  expect(await screen.findByText('Sofá')).toBeInTheDocument()
  expect(screen.getByText('Bicicleta')).toBeInTheDocument()
  expect(calls.at(-1)?.get('page')).toBe('2')
  expect(calls.at(-1)?.get('status')).toBe('sold')
  expect(screen.queryByRole('button', { name: 'Carregar mais' })).not.toBeInTheDocument()
})

test('filtro recusado pela API mostra a mensagem junto do campo', async () => {
  serve(params => params.get('category')
    ? HttpResponse.json({ error: 'Categoria inválida', field: 'category' }, { status: 400 })
    : page([makeAdminListing({ title: 'Bicicleta' })]))
  renderIt()
  await screen.findByText('Bicicleta')

  await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'sale')

  expect(await screen.findByText('Categoria inválida')).toBeInTheDocument()
  expect(screen.getByLabelText('Categoria')).toHaveAttribute('aria-invalid', 'true')
  expect(screen.queryByText('Bicicleta')).not.toBeInTheDocument()
})

test('falha ao carregar avisa', async () => {
  serve(() => new HttpResponse(null, { status: 500 }))
  renderIt()
  expect(await screen.findByText('Não foi possível carregar os anúncios.')).toBeInTheDocument()
})

test('sem resultados, diz que não achou nada', async () => {
  serve(() => page([]))
  renderIt()
  expect(await screen.findByText('Nenhum anúncio encontrado.')).toBeInTheDocument()
})

test('remover exige motivo, chama a rota e tira o anúncio da lista', async () => {
  let body: unknown
  let removed = false
  serve(() => page(removed ? [] : [makeAdminListing({ id: 'x1', title: 'Golpe do Pix' })]))
  server.use(http.post('*/api/admin/listings/x1/remove', async ({ request }) => {
    body = await request.json()
    removed = true
    return new HttpResponse(null, { status: 204 })
  }))
  renderIt()

  await screen.findByText('Golpe do Pix')
  expect(screen.getByRole('button', { name: 'Remover' })).toBeDisabled()
  await userEvent.type(screen.getByLabelText('Motivo da remoção'), '   ')
  expect(screen.getByRole('button', { name: 'Remover' })).toBeDisabled()

  await userEvent.type(screen.getByLabelText('Motivo da remoção'), 'Golpe')
  await userEvent.click(screen.getByRole('button', { name: 'Remover' }))

  await vi.waitFor(() => expect(screen.queryByText('Golpe do Pix')).not.toBeInTheDocument())
  expect(body).toEqual({ reason: 'Golpe' })
})

test('depois de remover, recarrega as páginas exibidas com os filtros e não pula anúncios', async () => {
  let store = ['a', 'b', 'c', 'd', 'e'].map(id => makeAdminListing({ id, title: `Anúncio ${id.toUpperCase()}` }))
  const size = 2
  const calls = serve(params => {
    const p = Number(params.get('page'))
    return page(store.slice((p - 1) * size, p * size), store.length > p * size)
  })
  server.use(http.post('*/api/admin/listings/:id/remove', ({ params }) => {
    store = store.filter(l => l.id !== params.id)
    return new HttpResponse(null, { status: 204 })
  }))
  renderIt()

  await screen.findByText('Anúncio A')
  await userEvent.selectOptions(screen.getByLabelText('Status'), 'active')
  await vi.waitFor(() => expect(calls.at(-1)?.get('status')).toBe('active'))
  await userEvent.click(await screen.findByRole('button', { name: 'Carregar mais' }))
  await screen.findByText('Anúncio D')

  await userEvent.type(screen.getAllByLabelText('Motivo da remoção')[0], 'Golpe')
  await userEvent.click(screen.getAllByRole('button', { name: 'Remover' })[0])

  expect(await screen.findByText('Anúncio E')).toBeInTheDocument()
  expect(screen.queryByText('Anúncio A')).not.toBeInTheDocument()
  expect(screen.getByText('Anúncio B')).toBeInTheDocument()
  expect(calls.at(-1)?.get('status')).toBe('active')
  expect(screen.queryByRole('button', { name: 'Carregar mais' })).not.toBeInTheDocument()
})

test('remoção recusada mostra o erro e mantém o anúncio', async () => {
  serve(() => page([makeAdminListing({ id: 'x1', title: 'Golpe do Pix' })]))
  server.use(http.post('*/api/admin/listings/x1/remove', () =>
    HttpResponse.json({ error: 'informe o motivo da remoção', field: 'reason' }, { status: 400 })))
  renderIt()

  await screen.findByText('Golpe do Pix')
  await userEvent.type(screen.getByLabelText('Motivo da remoção'), 'Golpe')
  await userEvent.click(screen.getByRole('button', { name: 'Remover' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('informe o motivo da remoção')
  expect(screen.getByText('Golpe do Pix')).toBeInTheDocument()
})

test('anúncio que já não existe (404) sai da lista, que é recarregada, em vez de ficar com Remover', async () => {
  let gone = false
  const calls = serve(() => page(gone ? [] : [makeAdminListing({ id: 'x1', title: 'Golpe do Pix' })]))
  server.use(http.post('*/api/admin/listings/x1/remove', () => {
    gone = true // outro admin removeu antes
    return HttpResponse.json({ error: 'não encontrado' }, { status: 404 })
  }))
  renderIt()

  await screen.findByText('Golpe do Pix')
  const before = calls.length
  await userEvent.type(screen.getByLabelText('Motivo da remoção'), 'Golpe')
  await userEvent.click(screen.getByRole('button', { name: 'Remover' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('Este anúncio não existe mais.')
  await vi.waitFor(() => expect(screen.queryByText('Golpe do Pix')).not.toBeInTheDocument())
  await vi.waitFor(() => expect(calls.length).toBeGreaterThan(before))
})

test('Carregar mais não repete o anúncio que a página anterior já mostrou', async () => {
  // Um anúncio novo entrou entre as cargas: o último da página 1 volta como primeiro da 2.
  serve(params => params.get('page') === '2'
    ? page([makeAdminListing({ id: 'b', title: 'Bicicleta' }), makeAdminListing({ id: 'c', title: 'Sofá' })])
    : page([makeAdminListing({ id: 'a', title: 'Geladeira' }), makeAdminListing({ id: 'b', title: 'Bicicleta' })], true))
  renderIt()
  await screen.findByText('Bicicleta')

  await userEvent.click(await screen.findByRole('button', { name: 'Carregar mais' }))

  expect(await screen.findByText('Sofá')).toBeInTheDocument()
  expect(screen.getAllByText('Bicicleta')).toHaveLength(1)
  expect(screen.getAllByRole('row')).toHaveLength(4) // cabeçalho + 3 anúncios
})

test('dono sem nome aparece pelo e-mail, e sem nome nem e-mail como "Dono não encontrado"', async () => {
  serve(() => page([
    makeAdminListing({ id: 'a', title: 'Bicicleta', owner: { name: '', email: 'ana@example.com' } }),
    makeAdminListing({ id: 'b', title: 'Sofá', owner: { name: '', email: '' } }),
  ]))
  renderIt()

  const first = (await screen.findByText('Bicicleta')).closest<HTMLElement>('tr, li')!
  expect(within(first).getByRole('button', { name: 'ana@example.com' })).toBeInTheDocument()
  expect(within(first).queryByText('(ana@example.com)')).not.toBeInTheDocument()
  const second = screen.getByText('Sofá').closest<HTMLElement>('tr, li')!
  await userEvent.click(within(second).getByRole('button', { name: 'Dono não encontrado' }))
  expect(await screen.findByText('Dono: Dono não encontrado')).toBeInTheDocument()
})

test('remoção ok mas recarga falha: tira o anúncio e avisa que a lista não atualizou', async () => {
  let removed = false
  serve(() => removed
    ? new HttpResponse(null, { status: 500 })
    : page([makeAdminListing({ id: 'x1', title: 'Golpe do Pix' })]))
  server.use(http.post('*/api/admin/listings/x1/remove', () => {
    removed = true
    return new HttpResponse(null, { status: 204 })
  }))
  renderIt()

  await screen.findByText('Golpe do Pix')
  await userEvent.type(screen.getByLabelText('Motivo da remoção'), 'Golpe')
  await userEvent.click(screen.getByRole('button', { name: 'Remover' }))

  expect(await screen.findByText('Anúncio removido, mas não foi possível atualizar a lista.')).toBeInTheDocument()
  expect(screen.queryByText('Golpe do Pix')).not.toBeInTheDocument()
})

test('anúncio sem id de bairro mostra o bairro em texto, sem botão de filtro', async () => {
  serve(() => page([makeAdminListing({ title: 'Bicicleta', neighborhood_id: undefined })]))
  renderIt()

  const item = (await screen.findByText('Bicicleta')).closest<HTMLElement>('tr, li')!
  expect(within(item).getByText(/Parque Cecap/)).toBeInTheDocument()
  expect(within(item).queryByRole('button', { name: 'Parque Cecap' })).not.toBeInTheDocument()
})

test('limpar a busca tira o q; com 1 caractere a busca anterior fica, sem aviso, como na Home', async () => {
  const calls = serve(() => page([makeAdminListing({ title: 'Bicicleta' })]))
  renderIt()
  await screen.findByText('Bicicleta')
  const input = screen.getByLabelText('Buscar')

  await userEvent.type(input, 'bic{Enter}')
  expect(calls.at(-1)?.get('q')).toBe('bic')

  await userEvent.type(input, '{Backspace}{Backspace}')
  await new Promise(r => setTimeout(r, 400))
  expect(calls.at(-1)?.get('q')).toBe('bic')
  expect(screen.queryByText(/ao menos|pelo menos|mínimo/i)).not.toBeInTheDocument()

  await userEvent.clear(input)
  await vi.waitFor(() => expect(calls.at(-1)?.get('q')).toBeNull())
})

test('voltar a um filtro depois de carregar mais nele começa da página 1, sem misturar listas', async () => {
  const calls = serve(params => {
    const status = params.get('status')
    const p = params.get('page')
    if (status === 'sold') return page([makeAdminListing({ id: 's1', title: 'Geladeira vendida' })])
    return p === '2'
      ? page([makeAdminListing({ id: 'a2', title: 'Anúncio página 2' })])
      : page([makeAdminListing({ id: 'a1', title: 'Anúncio página 1' })], true)
  })
  renderIt()
  await screen.findByText('Anúncio página 1')
  await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))
  await screen.findByText('Anúncio página 2')

  await userEvent.selectOptions(screen.getByLabelText('Status'), 'sold')
  await screen.findByText('Geladeira vendida')
  await userEvent.selectOptions(screen.getByLabelText('Status'), '')

  await screen.findByText('Anúncio página 1')
  expect(screen.queryByText('Geladeira vendida')).not.toBeInTheDocument()
  expect(screen.queryByText('Anúncio página 2')).not.toBeInTheDocument()
  expect(calls.at(-1)?.get('page')).toBe('1')
})

test('ao trocar o filtro, os anúncios do filtro anterior somem até a resposta chegar', async () => {
  let release!: () => void
  const gate = new Promise<void>(r => { release = r })
  serve(async params => {
    if (params.get('status') === 'sold') {
      await gate
      return page([makeAdminListing({ id: 's1', title: 'Geladeira vendida' })])
    }
    return page([makeAdminListing({ id: 'a1', title: 'Bicicleta' })])
  })
  renderIt()
  await screen.findByText('Bicicleta')

  await userEvent.selectOptions(screen.getByLabelText('Status'), 'sold')

  expect(screen.queryByText('Bicicleta')).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Remover' })).not.toBeInTheDocument()
  expect(screen.getByRole('status', { name: 'Carregando anúncios' })).toBeInTheDocument()
  expect(screen.queryByText('Nenhum anúncio encontrado.')).not.toBeInTheDocument()
  release()
  expect(await screen.findByText('Geladeira vendida')).toBeInTheDocument()
})

test('trocar o filtro enquanto a lista recarrega depois de remover não traz de volta o filtro antigo', async () => {
  let removed = false
  let release!: () => void
  const gate = new Promise<void>(r => { release = r })
  serve(async params => {
    if (params.get('status') === 'sold') return page([makeAdminListing({ id: 's1', title: 'Geladeira vendida' })])
    if (removed) {
      await gate
      return page([makeAdminListing({ id: 'b', title: 'Anúncio antigo B' })])
    }
    return page([makeAdminListing({ id: 'a', title: 'Anúncio antigo A' }), makeAdminListing({ id: 'b', title: 'Anúncio antigo B' })])
  })
  server.use(http.post('*/api/admin/listings/a/remove', () => {
    removed = true
    return new HttpResponse(null, { status: 204 })
  }))
  renderIt()
  await screen.findByText('Anúncio antigo A')

  await userEvent.type(screen.getAllByLabelText('Motivo da remoção')[0], 'Golpe')
  await userEvent.click(screen.getAllByRole('button', { name: 'Remover' })[0])
  await vi.waitFor(() => expect(removed).toBe(true))
  await userEvent.selectOptions(screen.getByLabelText('Status'), 'sold')
  await screen.findByText('Geladeira vendida')

  release()
  await new Promise(r => setTimeout(r, 50))
  expect(screen.queryByText('Anúncio antigo B')).not.toBeInTheDocument()
  expect(screen.getByText('Geladeira vendida')).toBeInTheDocument()
  expect(screen.queryByRole('alert')).not.toBeInTheDocument()
})

// Portão que segura uma resposta do MSW até o teste soltar.
function gate() {
  let release!: () => void
  const wait = new Promise<void>(r => { release = r })
  return { wait, release }
}

test('o fim de uma remoção não reativa o botão de outra que ainda está em andamento', async () => {
  let removedA = false
  const reloadA = gate()
  const postB = gate()
  serve(async () => {
    if (removedA) {
      await reloadA.wait
      return page([makeAdminListing({ id: 'b', title: 'Anúncio B' })])
    }
    return page([makeAdminListing({ id: 'a', title: 'Anúncio A' }), makeAdminListing({ id: 'b', title: 'Anúncio B' })])
  })
  server.use(
    http.post('*/api/admin/listings/a/remove', () => {
      removedA = true
      return new HttpResponse(null, { status: 204 })
    }),
    http.post('*/api/admin/listings/b/remove', async () => {
      await postB.wait
      return new HttpResponse(null, { status: 204 })
    }),
  )
  renderIt()
  const itemB = (await screen.findByText('Anúncio B')).closest<HTMLElement>('tr, li')!
  const itemA = screen.getByText('Anúncio A').closest<HTMLElement>('tr, li')!

  await userEvent.type(within(itemA).getByLabelText('Motivo da remoção'), 'Golpe')
  await userEvent.click(within(itemA).getByRole('button', { name: 'Remover' }))
  await vi.waitFor(() => expect(removedA).toBe(true))
  await userEvent.type(within(itemB).getByLabelText('Motivo da remoção'), 'Golpe')
  await userEvent.click(within(itemB).getByRole('button', { name: 'Remover' }))
  expect(within(itemB).getByRole('button', { name: 'Remover' })).toBeDisabled()

  reloadA.release()
  await vi.waitFor(() => expect(screen.queryByText('Anúncio A')).not.toBeInTheDocument())
  expect(within(screen.getByText('Anúncio B').closest<HTMLElement>('tr, li')!).getByRole('button', { name: 'Remover' })).toBeDisabled()
  // Termina a remoção de B dentro do teste, para a recarga dela não cair no teste seguinte.
  postB.release()
  await vi.waitFor(() => expect(screen.getByText('Anúncio B').closest<HTMLElement>('tr, li')!.querySelector('button:disabled')).toBeNull())
})

test('recarga antiga que chega depois de uma mais nova não traz de volta o anúncio removido', async () => {
  let gets = 0
  const firstReload = gate()
  serve(async () => {
    gets++
    if (gets === 1) return page(['a', 'b', 'c'].map(id => makeAdminListing({ id, title: `Anúncio ${id.toUpperCase()}` })))
    if (gets === 2) {
      // Retrato tirado depois de remover A e antes de remover B.
      await firstReload.wait
      return page(['b', 'c'].map(id => makeAdminListing({ id, title: `Anúncio ${id.toUpperCase()}` })))
    }
    return page([makeAdminListing({ id: 'c', title: 'Anúncio C' })])
  })
  server.use(http.post('*/api/admin/listings/:id/remove', () => new HttpResponse(null, { status: 204 })))
  renderIt()
  await screen.findByText('Anúncio A')

  await userEvent.type(screen.getAllByLabelText('Motivo da remoção')[0], 'Golpe')
  await userEvent.click(screen.getAllByRole('button', { name: 'Remover' })[0])
  await vi.waitFor(() => expect(gets).toBe(2))
  const itemB = screen.getByText('Anúncio B').closest<HTMLElement>('tr, li')!
  await userEvent.type(within(itemB).getByLabelText('Motivo da remoção'), 'Golpe')
  await userEvent.click(within(itemB).getByRole('button', { name: 'Remover' }))
  await vi.waitFor(() => expect(screen.queryByText('Anúncio B')).not.toBeInTheDocument())

  firstReload.release()
  await new Promise(r => setTimeout(r, 50))
  expect(screen.queryByText('Anúncio B')).not.toBeInTheDocument()
  expect(screen.queryByText('Anúncio A')).not.toBeInTheDocument()
  expect(screen.getByText('Anúncio C')).toBeInTheDocument()
})

test('durante a recarga depois de remover, Carregar mais não aparece', async () => {
  let removed = false
  const reload = gate()
  serve(async params => {
    if (params.get('page') === '2') return page([makeAdminListing({ id: 'z', title: 'Anúncio Z' })])
    if (removed) {
      await reload.wait
      return page([makeAdminListing({ id: 'b', title: 'Anúncio B' })], true)
    }
    return page([makeAdminListing({ id: 'a', title: 'Anúncio A' }), makeAdminListing({ id: 'b', title: 'Anúncio B' })], true)
  })
  server.use(http.post('*/api/admin/listings/a/remove', () => {
    removed = true
    return new HttpResponse(null, { status: 204 })
  }))
  renderIt()
  await screen.findByText('Anúncio A')
  expect(screen.getByRole('button', { name: 'Carregar mais' })).toBeInTheDocument()

  await userEvent.type(screen.getAllByLabelText('Motivo da remoção')[0], 'Golpe')
  await userEvent.click(screen.getAllByRole('button', { name: 'Remover' })[0])
  await vi.waitFor(() => expect(removed).toBe(true))
  expect(screen.queryByRole('button', { name: 'Carregar mais' })).not.toBeInTheDocument()

  reload.release()
  await vi.waitFor(() => expect(screen.queryByText('Anúncio A')).not.toBeInTheDocument())
  expect(await screen.findByRole('button', { name: 'Carregar mais' })).toBeInTheDocument()
})

test('falha no Carregar mais avisa e mantém os anúncios já carregados', async () => {
  serve(params => params.get('page') === '2'
    ? new HttpResponse(null, { status: 500 })
    : page([makeAdminListing({ id: 'a', title: 'Bicicleta' })], true))
  renderIt()
  await screen.findByText('Bicicleta')

  await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))

  expect(await screen.findByText('Não foi possível carregar os anúncios.')).toBeInTheDocument()
  expect(screen.getByText('Bicicleta')).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Carregar mais' })).not.toBeInTheDocument()
})

test('remover pede de novo o contador de denúncias do menu (a remoção resolve as denúncias)', async () => {
  let removed = false
  serve(() => page(removed ? [] : [makeAdminListing({ id: 'x1', title: 'Golpe do Pix' })]))
  server.use(
    http.get('*/api/admin/reports/open-count', () => HttpResponse.json({ open: removed ? 0 : 2 })),
    http.post('*/api/admin/listings/x1/remove', () => { removed = true; return new HttpResponse(null, { status: 204 }) }),
  )
  useOpenReportsStore.setState({ open: 2 })
  renderIt()

  await screen.findByText('Golpe do Pix')
  await userEvent.type(screen.getByLabelText('Motivo da remoção'), 'Golpe')
  await userEvent.click(screen.getByRole('button', { name: 'Remover' }))

  await vi.waitFor(() => expect(useOpenReportsStore.getState().open).toBe(0))
})

test('o anúncio encerrado mostra o rótulo da categoria e o filtro de status usa o termo neutro', async () => {
  serve(() => page([
    makeAdminListing({ id: 'g', title: 'Sofá velho', status: 'sold', category: 'giveaway' }),
    makeAdminListing({ id: 'r', title: 'Furadeira', status: 'sold', category: 'rent' }),
  ]))
  renderIt()

  expect(within((await screen.findByText('Sofá velho')).closest<HTMLElement>('tr, li')!).getByText('Doado')).toBeInTheDocument()
  expect(within(screen.getByText('Furadeira').closest<HTMLElement>('tr, li')!).getByText('Alugado')).toBeInTheDocument()
  expect(screen.getByRole('option', { name: 'Encerrado' })).toBeInTheDocument()
})

test('mostra imóveis com finalidade e tipo e o encerramento "Alugado" pela finalidade', async () => {
  serve(() => page([
    makeAdminListing({ id: 'i', title: 'Apartamento centro', category: 'property', purpose: 'rent', property_type: 'apartment', status: 'sold' }),
  ]))
  renderIt()
  const item = (await screen.findByText('Apartamento centro')).closest<HTMLElement>('tr, li')!
  expect(within(item).getByText(/Imóveis · Aluguel · Apartamento/)).toBeInTheDocument()
  expect(within(item).getByText('Alugado')).toBeInTheDocument()
})

describe('layout, miniatura e acessibilidade', () => {
  afterEach(() => { Reflect.deleteProperty(window, 'matchMedia') })
  const mobile = () => {
    window.matchMedia = vi.fn().mockImplementation((query: string) => ({
      matches: false, media: query, addEventListener: vi.fn(), removeEventListener: vi.fn(),
    })) as unknown as typeof window.matchMedia
  }

  test('no computador é uma tabela com cabeçalhos, miniatura decorativa e o link do anúncio', async () => {
    serve(() => page([
      makeAdminListing({ id: 'a', title: 'Bicicleta', photos: ['http://x/b.jpg'] }),
      makeAdminListing({ id: 'b', title: 'Sofá', photos: [] }),
    ]))
    renderIt()

    const table = await screen.findByRole('table', { name: 'Anúncios' })
    for (const h of ['Foto', 'Anúncio', 'Status', 'Bairro', 'Dono', 'Publicado em', 'Ações']) {
      expect(within(table).getByRole('columnheader', { name: h })).toBeInTheDocument()
    }
    const row = screen.getByText('Bicicleta').closest('tr')!
    expect(row.querySelector('img')).toHaveAttribute('src', 'http://x/b.jpg')
    expect(within(row).getByRole('link', { name: 'Bicicleta' })).toHaveAttribute('href', '/listings/a')
    expect(within(row).getByRole('button', { name: 'Remover' })).toBeInTheDocument()
    // Sem foto: quadro com texto acessível, não uma imagem quebrada.
    const bare = screen.getByText('Sofá').closest('tr')!
    expect(within(bare).getByRole('img', { name: 'Anúncio sem foto' })).toBeInTheDocument()
    expect(bare.querySelector('img')).toBeNull()
  })

  test('foto que não carrega troca a imagem quebrada pelo quadro "Sem foto"', async () => {
    serve(() => page([makeAdminListing({ id: 'a', title: 'Bicicleta', photos: ['http://x/b.jpg'] })]))
    renderIt()

    const row = (await screen.findByText('Bicicleta')).closest('tr')!
    fireEvent.error(row.querySelector('img')!)
    expect(row.querySelector('img')).toBeNull()
    expect(within(row).getByRole('img', { name: 'Anúncio sem foto' })).toBeInTheDocument()
  })

  test('no celular são cartões, sem tabela, com a mesma miniatura e a remoção', async () => {
    mobile()
    serve(() => page([makeAdminListing({ id: 'a', title: 'Bicicleta', photos: ['http://x/b.jpg'] })]))
    renderIt()

    const card = (await screen.findByText('Bicicleta')).closest('li')!
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
    expect(card.querySelector('img')).toHaveAttribute('src', 'http://x/b.jpg')
    expect(within(card).getByRole('button', { name: 'Remover' })).toBeInTheDocument()
    expect(card).not.toHaveTextContent('11999990000')
  })
})
