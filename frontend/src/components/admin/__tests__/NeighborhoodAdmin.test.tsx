import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import NeighborhoodAdmin from '../NeighborhoodAdmin'
import { server } from '../../../test/server'
import type { AdminNeighborhood } from '../../../api/types'

const mk = (o: Partial<AdminNeighborhood> = {}): AdminNeighborhood => ({
  id: 'n1', name: 'Parque Cecap', city: 'Guarulhos', state: 'SP', kind: 'bairro', users: 12, active_listings: 7, borders: 2, ...o,
})
const cecap = mk()
const jd = mk({ id: 'n2', name: 'Jd. Cecap', users: 1, active_listings: 0, borders: 1 })
const cunha = mk({ id: 'n3', name: 'Cunha', city: 'Cunha', kind: 'cidade', borders: 0 })

function serveList(items: () => AdminNeighborhood[]) {
  const calls: (string | null)[] = []
  server.use(http.get('*/api/admin/neighborhoods', ({ request }) => {
    calls.push(new URL(request.url).searchParams.get('q'))
    return HttpResponse.json({ items: items() })
  }))
  return calls
}

test('lista os bairros com cidade, UF, tipo e números', async () => {
  serveList(() => [cecap, cunha])
  render(<NeighborhoodAdmin />)
  expect(await screen.findByText('Parque Cecap')).toBeInTheDocument()
  expect(screen.getByText('Guarulhos/SP')).toBeInTheDocument()
  const row = screen.getByText('Parque Cecap').closest('tr')!
  for (const text of ['12 usuários', '7 anúncios ativos', '2 fronteiras']) expect(within(row).getByText(text)).toBeInTheDocument()
  expect(screen.getByText('Cunha (cidade toda)')).toBeInTheDocument()
  expect(screen.getByText('Cidade toda')).toBeInTheDocument()
})

test('a busca manda q à API', async () => {
  const calls = serveList(() => [cecap])
  render(<NeighborhoodAdmin />)
  await screen.findByText('Parque Cecap')
  await userEvent.type(screen.getByLabelText('Buscar'), 'cec')
  await waitFor(() => expect(calls).toContain('cec'))
})

test('adiciona uma fronteira e a lista recarrega', async () => {
  let borders = 2
  serveList(() => [mk({ borders }), jd])
  server.use(http.get('*/api/admin/neighborhoods/n1/borders', () => HttpResponse.json({ items: [] })))
  const bodies: unknown[] = []
  server.use(http.post('*/api/admin/neighborhoods/n1/borders', async ({ request }) => {
    bodies.push(await request.json()); borders = 3
    return new HttpResponse(null, { status: 204 })
  }))
  render(<NeighborhoodAdmin />)
  const card = (await screen.findByText('Parque Cecap')).closest<HTMLElement>('tbody, li')!
  await userEvent.click(within(card).getByRole('button', { name: 'Fronteiras' }))
  await within(card).findByText('Sem fronteiras.')
  await userEvent.selectOptions(within(card).getByLabelText('Novo vizinho'), 'n2')
  await userEvent.type(within(card).getByLabelText('Nota (opcional)'), 'vizinhos')
  await userEvent.click(within(card).getByRole('button', { name: 'Adicionar fronteira' }))
  expect(await screen.findByText(/3 fronteiras/)).toBeInTheDocument()
  expect(bodies).toEqual([{ neighbor_id: 'n2', reason: 'vizinhos' }])
})

test('mostra a recusa de par repetido', async () => {
  serveList(() => [cecap, jd])
  server.use(
    http.get('*/api/admin/neighborhoods/n1/borders', () => HttpResponse.json({ items: [jd] })),
    http.post('*/api/admin/neighborhoods/n1/borders', () =>
      HttpResponse.json({ error: 'Esses bairros já fazem fronteira' }, { status: 409 })),
  )
  render(<NeighborhoodAdmin />)
  const card = (await screen.findByText('Parque Cecap')).closest<HTMLElement>('tbody, li')!
  await userEvent.click(within(card).getByRole('button', { name: 'Fronteiras' }))
  await within(card).findByRole('button', { name: 'Remover a fronteira com Jd. Cecap' })
  await userEvent.selectOptions(within(card).getByLabelText('Novo vizinho'), 'n2')
  await userEvent.click(within(card).getByRole('button', { name: 'Adicionar fronteira' }))
  expect(await within(card).findByRole('alert')).toHaveTextContent('Esses bairros já fazem fronteira')
})

test('remove uma fronteira', async () => {
  serveList(() => [cecap, jd])
  let removed = false
  server.use(
    http.get('*/api/admin/neighborhoods/n1/borders', () => HttpResponse.json({ items: removed ? [] : [jd] })),
    http.post('*/api/admin/neighborhoods/n1/borders/remove', async ({ request }) => {
      expect(await request.json()).toEqual({ neighbor_id: 'n2' }); removed = true
      return new HttpResponse(null, { status: 204 })
    }),
  )
  render(<NeighborhoodAdmin />)
  const card = (await screen.findByText('Parque Cecap')).closest<HTMLElement>('tbody, li')!
  await userEvent.click(within(card).getByRole('button', { name: 'Fronteiras' }))
  await userEvent.click(await within(card).findByRole('button', { name: 'Remover a fronteira com Jd. Cecap' }))
  expect(await within(card).findByText('Sem fronteiras.')).toBeInTheDocument()
})

test('a nota do campo de adicionar não vai junto ao remover uma fronteira', async () => {
  serveList(() => [cecap, jd])
  const bodies: unknown[] = []
  server.use(
    http.get('*/api/admin/neighborhoods/n1/borders', () => HttpResponse.json({ items: [jd] })),
    http.post('*/api/admin/neighborhoods/n1/borders/remove', async ({ request }) => {
      bodies.push(await request.json())
      return new HttpResponse(null, { status: 204 })
    }),
  )
  render(<NeighborhoodAdmin />)
  const card = (await screen.findByText('Parque Cecap')).closest<HTMLElement>('tbody, li')!
  await userEvent.click(within(card).getByRole('button', { name: 'Fronteiras' }))
  await userEvent.type(within(card).getByLabelText('Nota (opcional)'), 'nota de outro vizinho')
  await userEvent.click(await within(card).findByRole('button', { name: 'Remover a fronteira com Jd. Cecap' }))
  await waitFor(() => expect(bodies).toHaveLength(1))
  expect(bodies).toEqual([{ neighbor_id: 'n2' }])
})

test('a junção só oferece bairros da mesma cidade como o backend: ñ não vira n, caixa e acento sim', async () => {
  const pena = mk({ id: 'p1', name: 'Centro', city: 'Peña', state: 'SP' })
  const penaSemTil = mk({ id: 'p2', name: 'Vila', city: 'Pena', state: 'SP' })
  const sp = mk({ id: 's1', name: 'Sé', city: 'São Paulo', state: 'SP' })
  const spFold = mk({ id: 's2', name: 'Lapa', city: ' sao paulo ', state: 'sp' })
  serveList(() => [pena, penaSemTil, sp, spFold])
  render(<NeighborhoodAdmin />)
  const open = async (name: string) => {
    const card = (await screen.findByText(name)).closest<HTMLElement>('tbody, li')!
    await userEvent.click(within(card).getByRole('button', { name: 'Juntar bairros' }))
    return within(card).getByLabelText('Bairro que sai')
  }
  const peSel = await open('Centro')
  expect(within(peSel).queryByRole('option', { name: /Vila/ })).not.toBeInTheDocument()
  const spSel = await open('Sé')
  expect(within(spSel).getByRole('option', { name: /Lapa/ })).toBeInTheDocument()
})

const preview = { keep: cecap, leaving: jd, users: 1, listings: 0, borders_moved: 1, borders_discarded: 0 }

test('a junção mostra a prévia e só executa depois de confirmada', async () => {
  let items = [cecap, jd]
  serveList(() => items)
  server.use(http.get('*/api/admin/neighborhoods/n1/merge-preview', ({ request }) => {
    expect(new URL(request.url).searchParams.get('from_id')).toBe('n2')
    return HttpResponse.json(preview)
  }))
  const bodies: unknown[] = []
  server.use(http.post('*/api/admin/neighborhoods/n1/merge', async ({ request }) => {
    bodies.push(await request.json()); items = [cecap]
    return HttpResponse.json(preview)
  }))
  render(<NeighborhoodAdmin />)
  const card = (await screen.findByText('Parque Cecap')).closest<HTMLElement>('tbody, li')!
  await userEvent.click(within(card).getByRole('button', { name: 'Juntar bairros' }))
  await userEvent.selectOptions(within(card).getByLabelText('Bairro que sai'), 'n2')
  await userEvent.click(within(card).getByRole('button', { name: 'Ver prévia' }))
  const box = await within(card).findByRole('group', { name: 'Prévia da junção' })
  expect(within(box).getByText('Juntar Jd. Cecap em Parque Cecap?')).toBeInTheDocument()
  expect(within(box).getByText(/1 usuário passa/)).toBeInTheDocument()
  expect(within(box).getByText(/0 anúncios passam/)).toBeInTheDocument()
  expect(within(box).getByText(/1 fronteira passa/)).toBeInTheDocument()
  expect(bodies).toEqual([])
  await userEvent.click(within(box).getByRole('button', { name: 'Confirmar junção' }))
  await waitFor(() => expect(screen.queryByRole('heading', { name: 'Jd. Cecap' })).not.toBeInTheDocument())
  expect(bodies).toEqual([{ from_id: 'n2' }])
})

test('cancelar a prévia não junta nada e a recusa da API aparece', async () => {
  serveList(() => [cecap, jd])
  server.use(
    http.get('*/api/admin/neighborhoods/n1/merge-preview', () => HttpResponse.json(preview)),
    http.post('*/api/admin/neighborhoods/n1/merge', () => HttpResponse.json({ error: 'Bairro não encontrado' }, { status: 404 })),
  )
  render(<NeighborhoodAdmin />)
  const card = (await screen.findByText('Parque Cecap')).closest<HTMLElement>('tbody, li')!
  await userEvent.click(within(card).getByRole('button', { name: 'Juntar bairros' }))
  await userEvent.selectOptions(within(card).getByLabelText('Bairro que sai'), 'n2')
  await userEvent.click(within(card).getByRole('button', { name: 'Ver prévia' }))
  await userEvent.click(await within(card).findByRole('button', { name: 'Cancelar' }))
  expect(within(card).queryByRole('group', { name: 'Prévia da junção' })).not.toBeInTheDocument()
  await userEvent.click(within(card).getByRole('button', { name: 'Ver prévia' }))
  await userEvent.click(await within(card).findByRole('button', { name: 'Confirmar junção' }))
  expect(await within(card).findByRole('alert')).toHaveTextContent('Bairro não encontrado')
})

test('depois de juntar, mostra os números reais da resposta, não os da prévia', async () => {
  serveList(() => [cecap, jd])
  server.use(
    http.get('*/api/admin/neighborhoods/n1/merge-preview', () => HttpResponse.json(preview)),
    http.post('*/api/admin/neighborhoods/n1/merge', () =>
      HttpResponse.json({ ...preview, users: 3, listings: 1, borders_moved: 2 })),
  )
  render(<NeighborhoodAdmin />)
  const card = (await screen.findByText('Parque Cecap')).closest<HTMLElement>('tbody, li')!
  await userEvent.click(within(card).getByRole('button', { name: 'Juntar bairros' }))
  await userEvent.selectOptions(within(card).getByLabelText('Bairro que sai'), 'n2')
  await userEvent.click(within(card).getByRole('button', { name: 'Ver prévia' }))
  await userEvent.click(await within(card).findByRole('button', { name: 'Confirmar junção' }))
  expect(await within(card).findByRole('status')).toHaveTextContent('Juntado: 3 usuários, 1 anúncio, 2 fronteiras somadas.')
})

test('o bairro que sai só oferece bairros da mesma cidade, UF e tipo', async () => {
  const santos = mk({ id: 'n4', name: 'Vila Miriam', city: 'Santos' })
  const rj = mk({ id: 'n5', name: 'Vila Nova', state: 'RJ' })
  serveList(() => [cecap, jd, cunha, santos, rj])
  render(<NeighborhoodAdmin />)
  const card = (await screen.findByText('Parque Cecap')).closest<HTMLElement>('tbody, li')!
  await userEvent.click(within(card).getByRole('button', { name: 'Juntar bairros' }))
  const select = within(card).getByLabelText('Bairro que sai')
  const options = within(select).getAllByRole('option').map(o => o.textContent)
  expect(options).toEqual(['Escolha um bairro', 'Jd. Cecap · Guarulhos/SP'])
})

test('cidade e UF na junção contam sem caixa nem acento', async () => {
  const sp = mk({ id: 'n6', name: 'Vila A', city: 'São Paulo', state: 'SP' })
  const sp2 = mk({ id: 'n7', name: 'Vila B', city: 'Sao Paulo', state: 'sp' })
  serveList(() => [sp, sp2])
  render(<NeighborhoodAdmin />)
  const card = (await screen.findByText('Vila A')).closest<HTMLElement>('tbody, li')!
  await userEvent.click(within(card).getByRole('button', { name: 'Juntar bairros' }))
  const options = within(within(card).getByLabelText('Bairro que sai')).getAllByRole('option').map(o => o.textContent)
  expect(options).toEqual(['Escolha um bairro', 'Vila B · Sao Paulo/sp'])
})

test('apagar a busca longa para um rascunho curto limpa o erro', async () => {
  serveList(() => [cecap])
  render(<NeighborhoodAdmin />)
  await screen.findByText('Parque Cecap')
  const input = screen.getByLabelText('Buscar')
  await userEvent.click(input)
  await userEvent.paste('a'.repeat(101))
  expect(await screen.findByText('A busca pode ter até 100 caracteres')).toBeInTheDocument()
  await userEvent.clear(input)
  await userEvent.type(input, 'a')
  await waitFor(() => expect(screen.queryByText('A busca pode ter até 100 caracteres')).not.toBeInTheDocument())
})

test('avisa quando a lista completa dos selects não carrega', async () => {
  server.use(http.get('*/api/admin/neighborhoods', ({ request }) =>
    new URL(request.url).searchParams.get('q')
      ? HttpResponse.json({ items: [cecap] })
      : HttpResponse.json({ error: 'falhou' }, { status: 500 })))
  render(<NeighborhoodAdmin />)
  await userEvent.type(screen.getByLabelText('Buscar'), 'cec')
  expect(await screen.findByText('Parque Cecap')).toBeInTheDocument()
  expect(await screen.findByText(/Não foi possível carregar a lista de bairros/)).toBeInTheDocument()
})

describe('layout e acessibilidade', () => {
  afterEach(() => { Reflect.deleteProperty(window, 'matchMedia') })
  const mobile = () => {
    window.matchMedia = vi.fn().mockImplementation((query: string) => ({
      matches: false, media: query, addEventListener: vi.fn(), removeEventListener: vi.fn(),
    })) as unknown as typeof window.matchMedia
  }

  test('no computador é uma tabela com cabeçalhos e o painel abre numa linha abaixo', async () => {
    serveList(() => [cecap])
    server.use(http.get('*/api/admin/neighborhoods/n1/borders', () => HttpResponse.json({ items: [] })))
    render(<NeighborhoodAdmin />)

    const table = await screen.findByRole('table', { name: 'Bairros' })
    for (const h of ['Bairro', 'Tipo', 'Cidade', 'Usuários', 'Anúncios ativos', 'Fronteiras', 'Ações']) {
      expect(within(table).getByRole('columnheader', { name: h })).toBeInTheDocument()
    }
    const group = screen.getByText('Parque Cecap').closest<HTMLElement>('tbody')!
    await userEvent.click(within(group).getByRole('button', { name: 'Fronteiras' }))
    expect(await within(group).findByText('Sem fronteiras.')).toBeInTheDocument()
  })

  test('no celular são cartões, sem tabela, com os números juntos e as ações', async () => {
    mobile()
    serveList(() => [cecap])
    render(<NeighborhoodAdmin />)

    const card = (await screen.findByText('Parque Cecap')).closest('li')!
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
    expect(within(card).getByText('12 usuários · 7 anúncios ativos · 2 fronteiras')).toBeInTheDocument()
    expect(within(card).getByRole('button', { name: 'Juntar bairros' })).toBeInTheDocument()
  })
})
