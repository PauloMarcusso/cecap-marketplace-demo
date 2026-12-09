import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { MemoryRouter } from 'react-router-dom'
import ReportQueue from '../ReportQueue'
import { server } from '../../../test/server'
import { useOpenReportsStore } from '../../../store/openReportsStore'
import type { ReportGroup, ResolvedReport } from '../../../api/types'

const ana = { id: 'u-ana', name: 'Ana', email: 'ana@example.com' }
const caio = { id: 'u-caio', name: 'Caio', email: 'caio@example.com' }
const dono = { id: 'u-dono', name: 'Davi', email: 'davi@example.com' }

const makeGroup = (o: Partial<ReportGroup> = {}): ReportGroup => ({
  listing: { id: 'l1', title: 'iPhone barato', status: 'active', photo: '', owner: dono },
  count: 2,
  by_reason: { golpe: 1, outro: 1 },
  oldest_at: '2026-11-05T15:30:00Z',
  reports: [
    { id: 'r1', reason: 'golpe', details: 'Pediu Pix adiantado', created_at: '2026-11-05T15:30:00Z', reporter: ana },
    { id: 'r2', reason: 'outro', details: 'Foto de outro site', created_at: '2026-11-06T10:00:00Z', reporter: caio },
  ],
  ...o,
})

const makeResolved = (o: Partial<ResolvedReport> = {}): ResolvedReport => ({
  id: 'r1', listing_id: 'l1', listing_title: 'iPhone barato', reason: 'golpe', details: 'Pediu Pix adiantado',
  listing_owner: { id: 'u9', name: 'Davi', email: 'davi@example.com' },
  created_at: '2026-11-05T15:30:00Z', reporter: ana, status: 'procedente', resolved_at: '2026-11-06T12:00:00Z',
  resolved_by: { id: 'adm', name: 'Bia Admin', email: 'bia@example.com' }, resolution_note: '', ...o,
})

const page = <T,>(items: T[], has_more = false) => HttpResponse.json({ items, has_more, page_size: 20 })

// Guarda a query de cada GET /admin/reports e responde com `respond`.
function serve(respond: (params: URLSearchParams) => Response | Promise<Response>) {
  const calls: URLSearchParams[] = []
  server.use(http.get('*/api/admin/reports', ({ request }) => {
    const params = new URL(request.url).searchParams
    calls.push(params)
    return respond(params)
  }))
  return calls
}

// O contador do menu, que a fila pede de novo depois de cada ação.
function serveCount(open: () => number) {
  server.use(http.get('*/api/admin/reports/open-count', () => HttpResponse.json({ open: open() })))
}

beforeEach(() => useOpenReportsStore.setState({ open: null }))

const renderIt = () => render(<MemoryRouter><ReportQueue /></MemoryRouter>)
const groupOf = async (title: string) => (await screen.findByText(title)).closest('li[data-group]') as HTMLElement

test('a fila agrupa por anúncio, na ordem da API, com contagem, motivos, dono e quem denunciou', async () => {
  const calls = serve(() => page([
    makeGroup(),
    makeGroup({
      listing: { id: 'l2', title: 'Sofá', status: 'paused', photo: '', owner: dono }, count: 1, by_reason: { spam: 1 },
      reports: [{ id: 'r3', reason: 'spam', details: '', created_at: '2026-11-04T09:00:00Z', reporter: ana }],
    }),
  ]))
  renderIt()

  const first = await groupOf('iPhone barato')
  expect(calls[0].get('status')).toBe('open')
  expect(calls[0].get('page')).toBe('1')
  const titles = screen.getAllByRole('heading', { level: 3 }).map(h => h.textContent)
  expect(titles).toEqual(['iPhone barato', 'Sofá'])

  expect(within(first).getByText('2 denúncias')).toBeInTheDocument()
  expect(within(first).getByText('Golpe ou fraude: 1 · Outro: 1')).toBeInTheDocument()
  expect(within(first).getByText(/Davi/)).toHaveTextContent('Dono: Davi (davi@example.com)')
  expect(within(first).getByRole('link', { name: 'iPhone barato' })).toHaveAttribute('href', '/listings/l1')
  const reports = within(first).getAllByRole('listitem')
  expect(reports[0]).toHaveTextContent('Golpe ou fraude')
  expect(reports[0]).toHaveTextContent('Pediu Pix adiantado')
  expect(reports[0]).toHaveTextContent('Ana (ana@example.com)')
  expect(reports[0]).toHaveTextContent('05/11/2026, 12:30:00')
  expect(reports[1]).toHaveTextContent('Caio (caio@example.com)')

  const second = await groupOf('Sofá')
  expect(within(second).getByText('1 denúncia')).toBeInTheDocument()
  expect(within(second).getByText('Pausado')).toBeInTheDocument()
  // Só o anúncio ativo abre o detalhe.
  expect(within(second).queryByRole('link')).not.toBeInTheDocument()
})

test('fila vazia avisa que não há denúncias abertas', async () => {
  serve(() => page([]))
  renderIt()
  expect(await screen.findByText('Nenhuma denúncia aberta.')).toBeInTheDocument()
})

test('falha ao carregar avisa', async () => {
  serve(() => new HttpResponse(null, { status: 500 }))
  renderIt()
  expect(await screen.findByText('Não foi possível carregar as denúncias.')).toBeInTheDocument()
})

test('remover exige motivo, usa a rota da aba Anúncios, tira o grupo da fila e atualiza o contador', async () => {
  let removed = false
  let open = 2
  serve(() => page(removed ? [] : [makeGroup()]))
  serveCount(() => open)
  const bodies: unknown[] = []
  server.use(http.post('*/api/admin/listings/l1/remove', async ({ request }) => {
    bodies.push(await request.json())
    removed = true
    open = 0
    return new HttpResponse(null, { status: 204 })
  }))
  renderIt()

  const group = await groupOf('iPhone barato')
  const button = within(group).getByRole('button', { name: 'Remover anúncio' })
  expect(button).toBeDisabled()
  await userEvent.type(within(group).getByLabelText('Motivo da remoção'), '  Golpe do Pix ')
  await userEvent.click(button)

  expect(await screen.findByText('Nenhuma denúncia aberta.')).toBeInTheDocument()
  expect(screen.queryByText('iPhone barato')).not.toBeInTheDocument()
  expect(bodies).toEqual([{ reason: 'Golpe do Pix' }])
  await vi.waitFor(() => expect(useOpenReportsStore.getState().open).toBe(0))
})

test('arquivar com nota manda a nota, tira o grupo da fila e atualiza o contador', async () => {
  let archived = false
  let open = 3
  serve(() => page(archived ? [makeGroup({ listing: { id: 'l2', title: 'Sofá', status: 'active', photo: '', owner: dono } })] : [
    makeGroup(), makeGroup({ listing: { id: 'l2', title: 'Sofá', status: 'active', photo: '', owner: dono } }),
  ]))
  serveCount(() => open)
  const bodies: unknown[] = []
  server.use(http.post('*/api/admin/listings/l1/reports/archive', async ({ request }) => {
    bodies.push(await request.json())
    archived = true
    open = 1
    return new HttpResponse(null, { status: 204 })
  }))
  renderIt()

  const group = await groupOf('iPhone barato')
  await userEvent.type(within(group).getByLabelText('Nota do arquivamento (opcional)'), 'Anúncio legítimo')
  await userEvent.click(within(group).getByRole('button', { name: 'Arquivar denúncias' }))

  await vi.waitFor(() => expect(screen.queryByText('iPhone barato')).not.toBeInTheDocument())
  expect(screen.getByText('Sofá')).toBeInTheDocument()
  expect(bodies).toEqual([{ note: 'Anúncio legítimo' }])
  await vi.waitFor(() => expect(useOpenReportsStore.getState().open).toBe(1))
})

test('arquivar sem nota funciona e manda corpo sem nota', async () => {
  let archived = false
  serve(() => page(archived ? [] : [makeGroup()]))
  serveCount(() => 0)
  const bodies: unknown[] = []
  server.use(http.post('*/api/admin/listings/l1/reports/archive', async ({ request }) => {
    bodies.push(await request.json())
    archived = true
    return new HttpResponse(null, { status: 204 })
  }))
  renderIt()

  const group = await groupOf('iPhone barato')
  await userEvent.click(within(group).getByRole('button', { name: 'Arquivar denúncias' }))

  expect(await screen.findByText('Nenhuma denúncia aberta.')).toBeInTheDocument()
  expect(bodies).toEqual([{}])
})

test('arquivar um grupo já resolvido (404) avisa e tira o grupo da fila', async () => {
  let gone = false
  serve(() => page(gone ? [] : [makeGroup()]))
  serveCount(() => 0)
  server.use(http.post('*/api/admin/listings/l1/reports/archive', () => {
    gone = true
    return HttpResponse.json({ error: 'Este anúncio não tem denúncias abertas' }, { status: 404 })
  }))
  renderIt()

  const group = await groupOf('iPhone barato')
  await userEvent.click(within(group).getByRole('button', { name: 'Arquivar denúncias' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('Este anúncio não tem mais denúncias abertas.')
  await vi.waitFor(() => expect(screen.queryByText('iPhone barato')).not.toBeInTheDocument())
})

test('ação recusada pela API mostra o erro e mantém o grupo', async () => {
  serve(() => page([makeGroup()]))
  server.use(http.post('*/api/admin/listings/l1/reports/archive', () =>
    HttpResponse.json({ error: 'a nota pode ter até 500 caracteres', field: 'note' }, { status: 400 })))
  renderIt()

  const group = await groupOf('iPhone barato')
  await userEvent.type(within(group).getByLabelText('Nota do arquivamento (opcional)'), 'x')
  await userEvent.click(within(group).getByRole('button', { name: 'Arquivar denúncias' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('a nota pode ter até 500 caracteres')
  expect(screen.getByText('iPhone barato')).toBeInTheDocument()
})

describe('denúncias resolvidas', () => {
  test.each([
    ['Resolvidas', 'resolved'],
    ['Procedentes', 'procedente'],
    ['Improcedentes', 'improcedente'],
    ['Apagadas pelo dono', 'apagado_pelo_dono'],
  ])('o filtro %s pede status=%s', async (label, status) => {
    const calls = serve(params => params.get('status') === 'open' ? page([makeGroup()]) : page([makeResolved()]))
    renderIt()
    await screen.findByText('iPhone barato')

    await userEvent.selectOptions(screen.getByLabelText('Situação'), label)
    await vi.waitFor(() => expect(calls.at(-1)?.get('status')).toBe(status))
    expect(calls.at(-1)?.get('page')).toBe('1')
  })

  test('mostra situação, motivo, anunciante, quem denunciou, quem resolveu e a nota', async () => {
    serve(params => params.get('status') === 'open' ? page([]) : page([
      makeResolved(),
      makeResolved({
        id: 'r2', listing_id: null, listing_title: 'Sofá', status: 'improcedente', reason: 'spam', details: '',
        resolved_by: null, resolution_note: 'Anúncio legítimo', reporter: caio, listing_owner: null,
      }),
      makeResolved({
        id: 'r3', listing_id: null, listing_title: 'Bicicleta', status: 'apagado_pelo_dono', resolved_by: null,
      }),
    ]))
    renderIt()
    await screen.findByText('Nenhuma denúncia aberta.')
    await userEvent.selectOptions(screen.getByLabelText('Situação'), 'Resolvidas')

    const first = (await screen.findByText('iPhone barato')).closest('li')!
    expect(within(first).getByText('Procedente')).toBeInTheDocument()
    expect(first).toHaveTextContent('Golpe ou fraude')
    expect(first).toHaveTextContent('Pediu Pix adiantado')
    expect(first).toHaveTextContent('Anunciante: Davi (davi@example.com)')
    expect(first).toHaveTextContent('Ana (ana@example.com)')
    expect(first).toHaveTextContent('Bia Admin (bia@example.com)')
    expect(first).toHaveTextContent('06/11/2026, 09:00:00')

    const second = screen.getByText('Sofá').closest('li')!
    expect(within(second).getByText('Improcedente')).toBeInTheDocument()
    expect(second).toHaveTextContent('anúncio apagado')
    expect(second).toHaveTextContent('Admin apagado')
    expect(second).toHaveTextContent('Anunciante: Conta apagada')
    expect(second).toHaveTextContent('Nota: Anúncio legítimo')

    const third = screen.getByText('Bicicleta').closest('li')!
    expect(within(third).getByText('Apagado pelo dono')).toBeInTheDocument()
    expect(third).toHaveTextContent('O dono apagou o anúncio')
    expect(third).toHaveTextContent('Anunciante: Davi (davi@example.com)')
    // Resolvidas são só consulta: sem ações.
    expect(screen.queryByRole('button', { name: /Remover|Arquivar/ })).not.toBeInTheDocument()
  })

  test('sem resolvidas avisa', async () => {
    serve(params => params.get('status') === 'open' ? page([]) : page([]))
    renderIt()
    await screen.findByText('Nenhuma denúncia aberta.')
    await userEvent.selectOptions(screen.getByLabelText('Situação'), 'Procedentes')
    expect(await screen.findByText('Nenhuma denúncia resolvida encontrada.')).toBeInTheDocument()
  })
})

test('a fila mostra a miniatura do anúncio ou o quadro "sem foto", sem telefone nem endereço', async () => {
  serve(() => page([
    makeGroup({ listing: { id: 'l1', title: 'iPhone barato', status: 'active', photo: 'http://x/i.jpg', owner: dono } }),
    makeGroup({ listing: { id: 'l2', title: 'Sofá', status: 'active', photo: '', owner: dono } }),
  ]))
  renderIt()

  const first = await groupOf('iPhone barato')
  expect(first.querySelector('img')).toHaveAttribute('src', 'http://x/i.jpg')
  const second = await groupOf('Sofá')
  expect(within(second).getByRole('img', { name: 'Anúncio sem foto' })).toBeInTheDocument()
  expect(second.querySelector('img')).toBeNull()
  expect(second).not.toHaveTextContent(/telefone|whatsapp|rua /i)
})
