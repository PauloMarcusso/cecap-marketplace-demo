import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { render } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import HighlightAdmin from '../HighlightAdmin'
import { server } from '../../../test/server'
import { makeHighlight } from '../../../test/fixtures'
import type { AdminHighlight } from '../../../api/types'
import { usePendingHighlightsStore } from '../../../store/pendingHighlightsStore'

beforeEach(() => { usePendingHighlightsStore.setState({ pending: null }) })
const confirmWith = async (name: string) =>
  userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name }))

// Com microssegundos, como o Postgres devolve: passar por Date perderia os dígitos.
const UPDATED = '2026-11-25T12:00:00.123456Z'
const make = (o: Partial<AdminHighlight> = {}): AdminHighlight => ({
  ...makeHighlight({ status: 'pending', updated_at: UPDATED, submitted_at: '2026-11-25T12:00:00Z', description: 'Noite de pagode', summary: '' }),
  owner: { name: 'Clube Recreativo', email: 'clube@example.com' },
  ...o,
})

const NOTICE = { mode: 'free', text: 'Gratuito por enquanto.' }
function serve(items: AdminHighlight[], detail: AdminHighlight = items[0]) {
  server.use(
    http.get('*/api/highlights/price-notice', () => HttpResponse.json(NOTICE)),
    http.get('*/api/admin/highlights', () => HttpResponse.json({ items })),
    http.get('*/api/admin/highlights/:id', () => HttpResponse.json(detail)),
  )
}
const show = () => render(<MemoryRouter><HighlightAdmin /></MemoryRouter>)
const openFirst = async () => {
  await userEvent.click(await screen.findByRole('button', { name: /Conferir o pedido/ }))
  await screen.findByRole('button', { name: 'Aprovar' })
}

test('a fila mostra quem pediu, o bairro, as datas e o link antes de aprovar, sem telefone nem endereço', async () => {
  serve([make({ title: 'Show do Zeca' })])
  show()
  const card = (await screen.findByText('Show do Zeca')).closest('article')!
  expect(within(card).getByText(/Clube Recreativo \(clube@example.com\)/)).toBeInTheDocument()
  expect(within(card).getByText(/Parque Cecap/)).toBeInTheDocument()
  expect(within(card).getByText(/Período pedido:/)).toBeInTheDocument()
  const link = within(card).getByRole('link', { name: 'https://ingressos.example/zeca' })
  expect(link).toHaveAttribute('target', '_blank')
  expect(link).toHaveAttribute('rel', 'noopener noreferrer')
  expect(card.textContent).not.toMatch(/telefone|whatsapp|endereço/i)
})

test('a aba mostra uma parte por vez, começando pelos pedidos, e a parte fica no endereço', async () => {
  serve([])
  render(<MemoryRouter initialEntries={['/admin?aba=destaques&secao=aviso']}><HighlightAdmin /></MemoryRouter>)
  expect(await screen.findByLabelText('Texto do aviso')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Aviso de preço' })).toHaveAttribute('aria-pressed', 'true')
  await userEvent.click(screen.getByRole('button', { name: 'Pedidos para aprovar' }))
  expect(screen.queryByLabelText('Texto do aviso')).not.toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Pedidos para aprovar' })).toHaveAttribute('aria-pressed', 'true')
})

test('fila vazia mostra o aviso', async () => {
  serve([])
  show()
  expect(await screen.findByText('Nenhum destaque aguardando aprovação.')).toBeInTheDocument()
})

test('aprovar reenvia o updated_at exatamente como veio e a fila é recarregada', async () => {
  let queue = [make()]
  let body: unknown
  server.use(
    http.get('*/api/highlights/price-notice', () => HttpResponse.json(NOTICE)),
    http.get('*/api/admin/highlights', () => HttpResponse.json({ items: queue })),
    http.get('*/api/admin/highlights/:id', () => HttpResponse.json(queue[0])),
    http.post('*/api/admin/highlights/h1/approve', async ({ request }) => {
      body = await request.json()
      queue = []
      return HttpResponse.json(make({ status: 'approved' }))
    }),
  )
  show()
  await openFirst()
  expect(screen.getByText('Noite de pagode')).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Aprovar' }))
  await confirmWith('Aprovar')
  await screen.findByText('Nenhum destaque aguardando aprovação.')
  expect(body).toEqual({ updated_at: UPDATED })
})

test('aprovação sem vaga mostra a mensagem do servidor com o bairro e mantém o pedido aberto', async () => {
  serve([make()])
  server.use(http.post('*/api/admin/highlights/h1/approve', () =>
    HttpResponse.json({ error: 'Sem vaga: Parque Cecap já teria 5 destaques no ar ao mesmo tempo nesse período' }, { status: 409 })))
  show()
  await openFirst()
  await userEvent.click(screen.getByRole('button', { name: 'Aprovar' }))
  await confirmWith('Aprovar')
  expect(await screen.findByRole('alert')).toHaveTextContent('Sem vaga: Parque Cecap já teria 5 destaques')
  expect(screen.getByRole('button', { name: 'Aprovar' })).toBeInTheDocument()
})

test('recusar exige motivo e o envia com o updated_at', async () => {
  serve([make()])
  let body: unknown
  server.use(http.post('*/api/admin/highlights/h1/reject', async ({ request }) => {
    body = await request.json()
    return HttpResponse.json(make({ status: 'rejected' }))
  }))
  show()
  await openFirst()
  const reject = screen.getByRole('button', { name: 'Recusar' })
  expect(reject).toBeDisabled()
  await userEvent.type(screen.getByLabelText('Motivo da recusa'), 'Link não abre')
  await userEvent.click(reject)
  await confirmWith('Recusar')
  await waitFor(() => expect(body).toEqual({ updated_at: UPDATED, reason: 'Link não abre' }))
})

test('numa revisão mostra a versão no ar e tira do ar o aprovado, com motivo obrigatório', async () => {
  const live = makeHighlight({ id: 'live', status: 'approved', title: 'Versão no ar' })
  const rev = make({ id: 'rev', revision_of: 'live', title: 'Versão nova', approved: live, updated_at: '2026-11-26T10:00:00.654321Z' })
  serve([rev])
  let removed: unknown
  server.use(http.post('*/api/admin/highlights/live/remove', async ({ request }) => {
    removed = await request.json()
    return HttpResponse.json(live)
  }))
  show()
  expect(await screen.findByText('Nova versão de um aprovado')).toBeInTheDocument()
  await openFirst()
  expect(screen.getByText(/Versão no ar agora: Versão no ar/)).toBeInTheDocument()
  const off = screen.getByRole('button', { name: 'Tirar do ar' })
  expect(off).toBeDisabled()
  await userEvent.type(screen.getByLabelText('Motivo para tirar do ar'), 'Conteúdo proibido')
  await userEvent.click(off)
  await confirmWith('Tirar do ar')
  await waitFor(() => expect(removed).toEqual({ reason: 'Conteúdo proibido' }))
})

test('"o pedido mudou" mostra a mensagem e reabre a versão nova', async () => {
  const first = make({ title: 'Antes' })
  let current = first
  server.use(
    http.get('*/api/highlights/price-notice', () => HttpResponse.json(NOTICE)),
    http.get('*/api/admin/highlights', () => HttpResponse.json({ items: [current] })),
    http.get('*/api/admin/highlights/:id', () => HttpResponse.json(current)),
    http.post('*/api/admin/highlights/h1/approve', () => {
      current = make({ title: 'Depois', updated_at: '2026-11-26T09:00:00.000001Z' })
      return HttpResponse.json({ error: 'O pedido mudou; abra de novo para conferir' }, { status: 409 })
    }),
  )
  show()
  await openFirst()
  await userEvent.click(screen.getByRole('button', { name: 'Aprovar' }))
  await confirmWith('Aprovar')
  expect(await screen.findByRole('alert')).toHaveTextContent('O pedido mudou; abra de novo para conferir')
  await waitFor(() => expect(screen.getAllByText('Depois').length).toBeGreaterThan(0))
})

test('o editor do aviso de preço carrega o aviso, salva o modo e o texto e confirma', async () => {
  serve([])
  let body: unknown
  server.use(http.post('*/api/admin/highlights/price-notice', async ({ request }) => {
    const sent = await request.json() as Record<string, string>
    body = sent
    return HttpResponse.json(sent)
  }))
  show()
  await userEvent.click(screen.getByRole('button', { name: 'Aviso de preço' }))
  const text = await screen.findByLabelText('Texto do aviso')
  await waitFor(() => expect(text).toHaveValue('Gratuito por enquanto.'))
  expect(screen.getByRole('radio', { name: 'Gratuito por enquanto' })).toBeChecked()
  await userEvent.click(screen.getByRole('radio', { name: 'Valor a combinar comigo' }))
  await userEvent.clear(text)
  expect(screen.getByRole('button', { name: 'Salvar aviso' })).toBeDisabled()
  await userEvent.type(text, '  Fale comigo para combinar.  ')
  await userEvent.click(screen.getByRole('button', { name: 'Salvar aviso' }))
  expect(await screen.findByRole('status')).toHaveTextContent('Aviso salvo')
  expect(body).toEqual({ mode: 'negotiable', text: 'Fale comigo para combinar.' })
})

test('"Destaques no ar" lista os aprovados pedindo status=approved e tira do ar com motivo obrigatório', async () => {
  let live = [make({ id: 'ar1', status: 'approved', title: 'Festa no ar', live_from: '2020-11-20T12:00:00Z', live_until: '2099-12-05T12:00:00Z' })]
  let statusParam: string | null = null
  let removed: unknown
  server.use(
    http.get('*/api/highlights/price-notice', () => HttpResponse.json(NOTICE)),
    http.get('*/api/admin/highlights', ({ request }) => {
      statusParam = new URL(request.url).searchParams.get('status')
      return HttpResponse.json({ items: statusParam === 'approved' ? live : [] })
    }),
    http.post('*/api/admin/highlights/ar1/remove', async ({ request }) => {
      removed = await request.json()
      live = []
      return HttpResponse.json(make({ status: 'removed' }))
    }),
  )
  show()
  await userEvent.click(screen.getByRole('button', { name: 'Destaques no ar' }))
  const card = (await screen.findByText('Festa no ar')).closest('article')!
  expect(statusParam).toBe('approved')
  // Recolhido: só o resumo, até o admin abrir.
  const toggle = within(card).getByRole('button', { name: /Festa no ar/ })
  expect(toggle).toHaveAttribute('aria-expanded', 'false')
  expect(within(card).getByText(/^Sai do ar em .* · em \d+ dias$/)).toBeInTheDocument()
  expect(within(card).queryByLabelText('Motivo para tirar do ar')).not.toBeInTheDocument()
  await userEvent.click(toggle)
  expect(toggle).toHaveAttribute('aria-expanded', 'true')
  expect(within(card).getByText(/Clube Recreativo \(clube@example.com\)/)).toBeInTheDocument()
  expect(within(card).getByText(/Parque Cecap/)).toBeInTheDocument()
  expect(within(card).getByText('Sai do ar')).toBeInTheDocument()
  expect(within(card).getByRole('link', { name: 'https://ingressos.example/zeca' })).toBeInTheDocument()
  const off = within(card).getByRole('button', { name: 'Tirar do ar' })
  expect(off).toBeDisabled()
  await userEvent.type(within(card).getByLabelText('Motivo para tirar do ar'), 'Golpe')
  await userEvent.click(off)
  await confirmWith('Tirar do ar')
  await waitFor(() => expect(removed).toEqual({ reason: 'Golpe' }))
  expect(await screen.findByText('Nenhum destaque no ar.')).toBeInTheDocument()
})

test('"Destaques no ar" separa o que está no carrossel agora, os agendados e os de período terminado, com as datas em destaque', async () => {
  const later = make({ id: 'f2', status: 'approved', title: 'Bazar de dezembro', live_from: '2099-12-10T12:00:00Z', live_until: '2099-12-20T12:00:00Z' })
  const future = make({ id: 'f1', status: 'approved', title: 'Aulas de reforço', live_from: '2099-11-27T12:00:00Z', live_until: '2099-12-17T12:00:00Z' })
  const lasting = make({ id: 'n2', status: 'approved', title: 'Feira longa', live_from: '2020-11-20T12:00:00Z', live_until: '2099-12-30T12:00:00Z' })
  const now = make({ id: 'n1', status: 'approved', title: 'Festa no ar', live_from: '2020-11-20T12:00:00Z', live_until: '2099-12-05T12:00:00Z' })
  const over = make({ id: 'o1', status: 'approved', title: 'Show passado', live_from: '2020-11-01T12:00:00Z', live_until: '2020-11-02T12:00:00Z' })
  server.use(
    http.get('*/api/highlights/price-notice', () => HttpResponse.json(NOTICE)),
    http.get('*/api/admin/highlights', () => HttpResponse.json({ items: [later, lasting, future, over, now] })),
  )
  show()
  await userEvent.click(screen.getByRole('button', { name: 'Destaques no ar' }))
  await screen.findByText('Aulas de reforço')
  const titles = (name: string) => within(screen.getByRole('region', { name: new RegExp(`^${name}`) }))
    .getAllByRole('article').map(a => a.querySelector('button > span > span')!.textContent)
  // No carrossel: quem sai primeiro vem antes. Agendados: quem entra primeiro vem antes.
  expect(titles('No carrossel agora')).toEqual(['Festa no ar', 'Feira longa'])
  expect(titles('Agendados')).toEqual(['Aulas de reforço', 'Bazar de dezembro'])
  expect(titles('Período terminado')).toEqual(['Show passado'])

  const fCard = screen.getByText('Aulas de reforço').closest('article')!
  expect(within(fCard).getByText(/^Entra no ar em .* · em \d+ dias$/)).toBeInTheDocument()
  await userEvent.click(within(fCard).getByRole('button', { name: /Aulas de reforço/ }))
  expect(within(fCard).getByText('Agendado')).toBeInTheDocument()
  expect(within(fCard).getByText('Entra no ar')).toBeInTheDocument()
  expect(within(fCard).getByText('Fica até')).toBeInTheDocument()
  expect(within(fCard).queryByText('Sai do ar')).not.toBeInTheDocument()
  const nCard = screen.getByText('Festa no ar').closest('article')!
  await userEvent.click(within(nCard).getByRole('button', { name: /Festa no ar/ }))
  expect(within(nCard).getByText('No carrossel')).toBeInTheDocument()
  expect(within(nCard).getByText('Sai do ar')).toBeInTheDocument()
  expect(within(nCard).getByText('No ar desde')).toBeInTheDocument()
  expect(within(nCard).getByText(/^em \d+ dias$/)).toBeInTheDocument()

  await userEvent.type(within(fCard).getByLabelText('Motivo para tirar do ar'), 'x')
  await userEvent.click(within(fCard).getByRole('button', { name: 'Tirar do ar' }))
  expect(within(screen.getByRole('dialog')).getByText(/^em .*, até /)).toBeInTheDocument()
  expect(within(screen.getByRole('dialog')).getByText('Entra no ar:')).toBeInTheDocument()
})

test('"Destaques no ar" mostra o grupo vazio do carrossel quando só há agendados', async () => {
  const future = make({ id: 'f1', status: 'approved', title: 'Aulas de reforço', live_from: '2099-11-27T12:00:00Z', live_until: '2099-12-17T12:00:00Z' })
  server.use(
    http.get('*/api/highlights/price-notice', () => HttpResponse.json(NOTICE)),
    http.get('*/api/admin/highlights', () => HttpResponse.json({ items: [future] })),
  )
  show()
  await userEvent.click(screen.getByRole('button', { name: 'Destaques no ar' }))
  expect(await screen.findByText('Nenhum destaque no carrossel agora.')).toBeInTheDocument()
  expect(screen.queryByRole('region', { name: /^Período terminado/ })).not.toBeInTheDocument()
})

test('o diálogo de aprovar diz quando entra no ar: ao aprovar, ou na data futura', async () => {
  serve([make({ kind: 'event', show_from: null })])
  show()
  await openFirst()
  await userEvent.click(screen.getByRole('button', { name: 'Aprovar' }))
  expect(within(screen.getByRole('dialog')).getByText('Entra no ar ao aprovar')).toBeInTheDocument()
})

test('o diálogo de aprovar de uma divulgação com início futuro mostra a data de entrada', async () => {
  serve([make({ kind: 'promo', starts_at: '2099-11-27T12:00:00Z', ends_at: '2099-12-17T12:00:00Z' })])
  show()
  await openFirst()
  await userEvent.click(screen.getByRole('button', { name: 'Aprovar' }))
  expect(within(screen.getByRole('dialog')).getByText(/^Entra no ar em /)).toBeInTheDocument()
})

test('aprovar um pedido que já não existe (404) mostra o erro, recarrega a fila e fecha o item', async () => {
  let queue = [make()]
  server.use(
    http.get('*/api/highlights/price-notice', () => HttpResponse.json(NOTICE)),
    http.get('*/api/admin/highlights', () => HttpResponse.json({ items: queue })),
    http.get('*/api/admin/highlights/:id', () => HttpResponse.json(queue[0])),
    http.post('*/api/admin/highlights/h1/approve', () => {
      queue = []
      return HttpResponse.json({ error: 'Destaque não encontrado' }, { status: 404 })
    }),
  )
  show()
  await openFirst()
  await userEvent.click(screen.getByRole('button', { name: 'Aprovar' }))
  await confirmWith('Aprovar')
  expect(await screen.findByText('Nenhum destaque aguardando aprovação.')).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Aprovar' })).not.toBeInTheDocument()
})

test('Aprovar e Recusar ficam lado a lado, abaixo do campo de motivo, e só espaços não liberam Recusar', async () => {
  serve([make()])
  show()
  await openFirst()
  const approve = screen.getByRole('button', { name: 'Aprovar' })
  const reject = screen.getByRole('button', { name: 'Recusar' })
  expect(approve.parentElement).toBe(reject.parentElement)
  const reason = screen.getByLabelText('Motivo da recusa')
  expect(reason.compareDocumentPosition(approve) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  await userEvent.type(reason, '   ')
  expect(reject).toBeDisabled()
})

test('cancelar a confirmação não chama a API; Esc cancela e o foco volta ao botão', async () => {
  serve([make({ title: 'Show do Zeca' })])
  let calls = 0
  server.use(
    http.post('*/api/admin/highlights/h1/approve', () => { calls++; return HttpResponse.json(make()) }),
    http.post('*/api/admin/highlights/h1/reject', () => { calls++; return HttpResponse.json(make()) }),
  )
  show()
  await openFirst()
  const approve = screen.getByRole('button', { name: 'Aprovar' })
  await userEvent.click(approve)
  const dialog = screen.getByRole('dialog')
  expect(dialog).toHaveTextContent('Tem certeza que deseja aprovar o destaque?')
  expect(dialog).toHaveTextContent('Show do Zeca')
  expect(dialog).toHaveTextContent('Evento')
  expect(dialog).toHaveTextContent('Parque Cecap')
  expect(within(dialog).getByRole('button', { name: 'Cancelar' })).toHaveFocus()
  await userEvent.keyboard('{Escape}')
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(approve).toHaveFocus()

  await userEvent.type(screen.getByLabelText('Motivo da recusa'), 'Link não abre')
  await userEvent.click(screen.getByRole('button', { name: 'Recusar' }))
  expect(screen.getByRole('dialog')).toHaveTextContent('Tem certeza que deseja recusar o destaque?')
  expect(screen.getByRole('dialog')).toHaveTextContent('Link não abre')
  await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Cancelar' }))
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(calls).toBe(0)
})

test('cancelar o "Tirar do ar" não chama a API e a confirmação mostra o motivo', async () => {
  const live = make({ id: 'ar1', status: 'approved', title: 'Festa no ar', live_from: '2020-11-20T12:00:00Z', live_until: '2099-12-05T12:00:00Z' })
  server.use(
    http.get('*/api/highlights/price-notice', () => HttpResponse.json(NOTICE)),
    http.get('*/api/admin/highlights', () => HttpResponse.json({ items: [live] })),
  )
  let calls = 0
  server.use(http.post('*/api/admin/highlights/ar1/remove', () => { calls++; return HttpResponse.json(live) }))
  show()
  await userEvent.click(screen.getByRole('button', { name: 'Destaques no ar' }))
  await userEvent.click(await screen.findByRole('button', { name: /Festa no ar/ }))
  await userEvent.type(screen.getByLabelText('Motivo para tirar do ar'), 'Golpe')
  await userEvent.click(screen.getByRole('button', { name: 'Tirar do ar' }))
  const dialog = screen.getByRole('dialog')
  expect(dialog).toHaveTextContent('Tem certeza que deseja tirar o destaque do ar?')
  expect(dialog).toHaveTextContent('Festa no ar')
  expect(dialog).toHaveTextContent('Golpe')
  await userEvent.click(within(dialog).getByRole('button', { name: 'Cancelar' }))
  expect(calls).toBe(0)
})

test('a bolinha com os pedidos aguardando aparece no botão "Pedidos para aprovar"', async () => {
  serve([make(), make({ id: 'h2', title: 'Outro' })])
  show()
  await userEvent.click(screen.getByRole('button', { name: 'Aviso de preço' }))
  await userEvent.click(screen.getByRole('button', { name: /Pedidos para aprovar/ }))
  expect(await screen.findByRole('button', { name: /Pedidos para aprovar\s*2\s*pedidos aguardando/ })).toBeInTheDocument()
})

test('sem pedidos, o botão "Pedidos para aprovar" não tem bolinha', async () => {
  serve([])
  show()
  await screen.findByText('Nenhum destaque aguardando aprovação.')
  expect(screen.getByRole('button', { name: 'Pedidos para aprovar' })).toBeInTheDocument()
})
