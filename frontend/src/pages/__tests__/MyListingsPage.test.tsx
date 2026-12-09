import { fireEvent, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import MyListingsPage from '../MyListingsPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeHighlight, makeListing, makeMe } from '../../test/fixtures'
import type { Listing } from '../../api/types'
import { useAuthStore } from '../../store/authStore'

const page = (items: Listing[], has_more = false, page_size = 20) => ({ items, has_more, page_size })

function loginAs(publish_refusal?: string) {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ publish_refusal }))
}

beforeEach(() => loginAs())

// Abre o menu "Mais ações" do card e escolhe um item.
async function pick(card: HTMLElement, name: string) {
  await userEvent.click(within(card).getByRole('button', { name: /^Mais ações/ }))
  await userEvent.click(within(card).getByRole('menuitem', { name }))
}
const menuItem = async (card: HTMLElement, name: string) => {
  await userEvent.click(within(card).getByRole('button', { name: /^Mais ações/ }))
  return within(card).queryByRole('menuitem', { name })
}

test('quem não pode anunciar encerra os anúncios, mas não os mantém no ar', async () => {
  loginAs('Confirme seu e-mail para anunciar')
  server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([
    makeListing({ id: 'a1', title: 'Bicicleta', status: 'active' }),
    makeListing({ id: 'p1', title: 'Sofá', status: 'paused' }),
  ]))))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const active = (await screen.findByText('Bicicleta')).closest('li')!
  const paused = screen.getByText('Sofá').closest('li')!
  expect(screen.getByText(/Confirme seu e-mail para anunciar\. Você ainda pode pausar/)).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Renovar' })).not.toBeInTheDocument()
  expect(within(paused).queryByRole('button', { name: 'Reativar' })).not.toBeInTheDocument()
  expect(await menuItem(paused, 'Reativar')).not.toBeInTheDocument()
  expect(await menuItem(active, 'Pausar')).toBeInTheDocument()
  expect(within(active).getByRole('menuitem', { name: 'Vendido' })).toBeInTheDocument()
  expect(within(active).getByRole('menuitem', { name: 'Remover' })).toBeInTheDocument()
})

const inDays = (d: number) => new Date(Date.now() + d * 24 * 60 * 60 * 1000).toISOString()

test('anúncio expirado tem botão Renovar que reativa e diz até quando', async () => {
  let listing = makeListing({ id: 'e1', title: 'Cadeira', status: 'expired' })
  server.use(
    http.get('*/api/me/listings', () => HttpResponse.json(page([listing]))),
    http.patch('*/api/listings/e1/renew', () => {
      listing = { ...listing, status: 'active', expires_at: '2026-12-04T12:00:00Z' }
      return HttpResponse.json(listing)
    }),
  )
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const card = (await screen.findByText('Cadeira')).closest('li')!
  expect(within(card).getByText(/Expirado/)).toBeInTheDocument()
  expect(within(card).queryByText(/Renovado até/)).not.toBeInTheDocument()
  await userEvent.click(within(card).getByRole('button', { name: 'Renovar' }))

  expect(await within(card).findByText(/Ativo/)).toBeInTheDocument()
  expect(screen.getByRole('status')).toHaveTextContent('"Cadeira": Renovado até 04/12/2026')
  expect(within(card).queryByRole('button', { name: 'Renovar' })).not.toBeInTheDocument()
})

test('em Expirados, o renovado sai da lista e o aviso de até quando continua na tela', async () => {
  let listing = makeListing({ id: 'e1', title: 'Cadeira', status: 'expired' })
  server.use(
    http.get('*/api/me/listings', ({ request }) => {
      const s = new URL(request.url).searchParams.get('status')
      return HttpResponse.json(page(!s || s === listing.status ? [listing] : []))
    }),
    http.patch('*/api/listings/e1/renew', () => {
      listing = { ...listing, status: 'active', expires_at: '2026-12-04T12:00:00Z' }
      return HttpResponse.json(listing)
    }),
  )
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
  await screen.findByText('Cadeira')
  await userEvent.click(screen.getByRole('button', { name: 'Expirados' }))
  await userEvent.click(within(await cardOf('Cadeira')).getByRole('button', { name: 'Renovar' }))

  expect(await screen.findByRole('status')).toHaveTextContent('"Cadeira": Renovado até 04/12/2026')
  expect(screen.queryByText('Cadeira')).not.toBeInTheDocument()
})

test('renovação que termina depois da troca de filtro não deixa aviso no filtro novo', async () => {
  let release!: () => void
  const gate = new Promise<void>(r => { release = r })
  const listing = makeListing({ id: 'e1', title: 'Cadeira', status: 'expired' })
  let renewed = false
  server.use(
    http.get('*/api/me/listings', () => HttpResponse.json(page([listing]))),
    http.patch('*/api/listings/e1/renew', async () => {
      await gate
      renewed = true
      return HttpResponse.json({ ...listing, status: 'active', expires_at: '2026-12-04T12:00:00Z' })
    }),
  )
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
  await userEvent.click(within(await cardOf('Cadeira')).getByRole('button', { name: 'Renovar' }))
  await userEvent.click(screen.getByRole('button', { name: 'Encerrados' }))
  release()

  await vi.waitFor(() => expect(renewed).toBe(true))
  // A renovação saiu da lista (não casa com Vendidos); o aviso também não pode aparecer.
  await vi.waitFor(() => expect(screen.queryByText('Cadeira')).not.toBeInTheDocument())
  expect(screen.queryByText(/Renovado até/)).not.toBeInTheDocument()
})

test('renovação que termina depois de outra ação ainda mostra o aviso', async () => {
  let release!: () => void
  const gate = new Promise<void>(r => { release = r })
  const expired = makeListing({ id: 'e1', title: 'Cadeira', status: 'expired' })
  const active = makeListing({ id: 'a1', title: 'Mesa', status: 'active', expires_at: inDays(20) })
  server.use(
    http.get('*/api/me/listings', () => HttpResponse.json(page([expired, active]))),
    http.patch('*/api/listings/e1/renew', async () => {
      await gate
      return HttpResponse.json({ ...expired, status: 'active', expires_at: '2026-12-04T12:00:00Z' })
    }),
    http.patch('*/api/listings/a1/status', () => HttpResponse.json({ ...active, status: 'paused' })),
  )
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
  await userEvent.click(within(await cardOf('Cadeira')).getByRole('button', { name: 'Renovar' }))
  const mesa = await cardOf('Mesa')
  await pick(mesa, 'Pausar')
  await within(mesa).findByText('Pausado')
  release()

  expect(await screen.findByRole('status')).toHaveTextContent('"Cadeira": Renovado até 04/12/2026')
})

test('ação que termina não libera os botões de outra ação ainda em andamento', async () => {
  let releaseB!: () => void
  const gateB = new Promise<void>(r => { releaseB = r })
  const a = makeListing({ id: 'a1', title: 'Mesa', status: 'active', expires_at: inDays(20) })
  const b = makeListing({ id: 'b1', title: 'Cadeira', status: 'active', expires_at: inDays(20) })
  server.use(
    http.get('*/api/me/listings', () => HttpResponse.json(page([a, b]))),
    http.patch('*/api/listings/b1/status', async () => {
      await gateB
      return HttpResponse.json({ ...b, status: 'paused' })
    }),
    http.patch('*/api/listings/a1/status', () => HttpResponse.json({ ...a, status: 'paused' })),
  )
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
  const cadeira = await cardOf('Cadeira')
  await pick(cadeira, 'Pausar')
  const mesa = await cardOf('Mesa')
  await pick(mesa, 'Pausar')
  await within(mesa).findByText('Pausado')

  await userEvent.click(within(cadeira).getByRole('button', { name: /^Mais ações/ }))
  expect(within(cadeira).getByRole('menuitem', { name: 'Pausar' })).toBeDisabled()
  releaseB()
  expect(await within(cadeira).findByText('Pausado')).toBeInTheDocument()
})

test('erro de uma ação que termina depois da troca de filtro não aparece no filtro novo', async () => {
  let release!: () => void
  const gate = new Promise<void>(r => { release = r })
  let failed = false
  const listing = makeListing({ id: 'a1', title: 'Mesa', status: 'active', expires_at: inDays(20) })
  server.use(
    http.get('*/api/me/listings', () => HttpResponse.json(page([listing]))),
    http.patch('*/api/listings/a1/status', async () => {
      await gate
      failed = true
      return HttpResponse.json({ error: 'falhou' }, { status: 500 })
    }),
  )
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
  await pick(await cardOf('Mesa'), 'Pausar')
  await userEvent.click(screen.getByRole('button', { name: 'Pausados' }))
  release()

  await vi.waitFor(() => expect(failed).toBe(true))
  await new Promise(r => setTimeout(r, 20)) // dá tempo de a resposta chegar à tela
  expect(screen.queryByRole('alert')).not.toBeInTheDocument()
})

test('o aviso de renovado some na ação seguinte', async () => {
  const sent = serveStatusChanges(makeListing({ id: 'v1', title: 'Mesa', status: 'expired' }))
  server.use(http.patch('*/api/listings/v1/renew', () =>
    HttpResponse.json(makeListing({ id: 'v1', title: 'Mesa', status: 'active', expires_at: '2026-12-04T12:00:00Z' }))))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
  const card = await cardOf('Mesa')
  await userEvent.click(within(card).getByRole('button', { name: 'Renovar' }))
  await screen.findByText(/Renovado até/)

  await pick(card, 'Vendido')
  await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Vendido' }))

  await vi.waitFor(() => expect(sent).toEqual(['sold']))
  expect(screen.queryByText(/Renovado até/)).not.toBeInTheDocument()
})

test('Renovar aparece no ativo que vence em até 3 dias, e não nos demais (pausado não renova)', async () => {
  server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([
    makeListing({ id: 'a1', title: 'Ativo perto', status: 'active', expires_at: inDays(2) }),
    makeListing({ id: 'a2', title: 'Ativo longe', status: 'active', expires_at: inDays(20) }),
    makeListing({ id: 'p1', title: 'Pausado perto', status: 'paused', expires_at: inDays(1) }),
    makeListing({ id: 'p2', title: 'Pausado longe', status: 'paused', expires_at: inDays(4) }),
    makeListing({ id: 's1', title: 'Vendido perto', status: 'sold', expires_at: inDays(1) }),
  ]))))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const renew = async (title: string) => menuItem(await cardOf(title), 'Renovar')
  expect(await renew('Ativo perto')).toBeInTheDocument()
  expect(await renew('Pausado perto')).not.toBeInTheDocument()
  expect(await renew('Ativo longe')).not.toBeInTheDocument()
  expect(await renew('Pausado longe')).not.toBeInTheDocument()
  expect(await renew('Vendido perto')).not.toBeInTheDocument()
})

test('vendido não tem Renovar nem Pausar', async () => {
  server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([makeListing({ status: 'sold' })]))))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  await screen.findByText('TV 50"')
  expect(screen.queryByRole('button', { name: 'Renovar' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Pausar' })).not.toBeInTheDocument()
})

function serveStatusChanges(initial: Listing) {
  let listing = initial
  const sent: string[] = []
  server.use(
    http.get('*/api/me/listings', () => HttpResponse.json(page([listing]))),
    http.patch(`*/api/listings/${initial.id}/status`, async ({ request }) => {
      const { status } = await request.json() as { status: Listing['status'] }
      sent.push(status)
      listing = { ...listing, status }
      return HttpResponse.json(listing)
    }),
  )
  return sent
}

async function cardOf(title: string) {
  return (await screen.findByText(title)).closest('li')!
}

test('Pausar muda o anúncio ativo para pausado e oferece Reativar', async () => {
  const sent = serveStatusChanges(makeListing({ id: 'a1', title: 'Mesa', status: 'active' }))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const card = await cardOf('Mesa')
  await pick(card, 'Pausar')

  expect(await within(card).findByText('Pausado')).toBeInTheDocument()
  expect(within(card).getByRole('button', { name: 'Reativar' })).toBeInTheDocument()
  expect(await menuItem(card, 'Pausar')).not.toBeInTheDocument()
  expect(sent).toEqual(['paused'])
})

test('Reativar volta o anúncio pausado para ativo', async () => {
  const sent = serveStatusChanges(makeListing({ id: 'p1', title: 'Mesa', status: 'paused' }))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const card = await cardOf('Mesa')
  await userEvent.click(within(card).getByRole('button', { name: 'Reativar' }))

  expect(await within(card).findByText('Ativo')).toBeInTheDocument()
  expect(await menuItem(card, 'Pausar')).toBeInTheDocument()
  expect(sent).toEqual(['active'])
})

test('cancelar a confirmação de Vendido não muda nada', async () => {
  const sent = serveStatusChanges(makeListing({ id: 'v1', title: 'Mesa', status: 'active' }))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const card = await cardOf('Mesa')
  await pick(card, 'Vendido')
  const dialog = screen.getByRole('dialog')
  expect(dialog).toHaveTextContent('Um anúncio vendido é encerrado e não pode ser reativado')
  await userEvent.click(within(dialog).getByRole('button', { name: 'Cancelar' }))

  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(sent).toEqual([])
  expect(within(card).getByText('Ativo')).toBeInTheDocument()
})

test('Vendido marca o anúncio e tira as ações de status', async () => {
  const sent = serveStatusChanges(makeListing({ id: 'v1', title: 'Mesa', status: 'active' }))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const card = await cardOf('Mesa')
  await pick(card, 'Vendido')
  await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Vendido' }))

  await vi.waitFor(() => expect(sent).toEqual(['sold']))
  expect(await within(card).findByText('Vendido')).toBeInTheDocument()
  expect(await menuItem(card, 'Pausar')).not.toBeInTheDocument()
  expect(within(card).queryByRole('menuitem', { name: 'Vendido' })).not.toBeInTheDocument()
  expect(within(card).getByRole('menuitem', { name: 'Remover' })).toBeInTheDocument()
})

test.each([
  ['sale', 'Vendido'], ['giveaway', 'Doado'], ['rent', 'Alugado'], ['service', 'Encerrado'], ['wanted', 'Encerrado'],
] as const)('o rótulo de encerrar em %s é %s, no menu e no status', async (category, label) => {
  const sent = serveStatusChanges(makeListing({ id: 'c1', title: 'Item', category, status: 'active' }))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const card = await cardOf('Item')
  await pick(card, label)
  await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: label }))

  await vi.waitFor(() => expect(sent).toEqual(['sold'])) // o valor na API continua sold
  expect(await within(card).findByText(label, { selector: 'span' })).toBeInTheDocument()
})

test.each([['sale', 'Vendido'], ['rent', 'Alugado']] as const)('imóvel para %s encerra como %s', async (purpose, label) => {
  const sent = serveStatusChanges(makeListing({ id: 'c2', title: 'Casa', category: 'property', purpose, property_type: 'house', status: 'active' }))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const card = await cardOf('Casa')
  await pick(card, label)
  expect(within(screen.getByRole('dialog')).getByText(`Marcar como ${label.toLowerCase()}?`)).toBeInTheDocument()
  await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: label }))

  await vi.waitFor(() => expect(sent).toEqual(['sold']))
  expect(await within(card).findByText(label, { selector: 'span' })).toBeInTheDocument()
})

describe('ação principal por estado', () => {
  test('Ativo: Editar; Pausado: Reativar; Expirado: Renovar; Encerrado: Editar', async () => {
    server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([
      makeListing({ id: 'a1', title: 'Bicicleta', status: 'active', expires_at: inDays(20) }),
      makeListing({ id: 'p1', title: 'Sofá', status: 'paused' }),
      makeListing({ id: 'e1', title: 'Fogão', status: 'expired' }),
      makeListing({ id: 's1', title: 'Rádio', status: 'sold' }),
    ]))))
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

    expect(within(await cardOf('Bicicleta')).getByRole('link', { name: 'Editar' })).toBeInTheDocument()
    expect(within(await cardOf('Sofá')).getByRole('button', { name: 'Reativar' })).toBeInTheDocument()
    expect(within(await cardOf('Fogão')).getByRole('button', { name: 'Renovar' })).toBeInTheDocument()
    expect(within(await cardOf('Rádio')).getByRole('link', { name: 'Editar' })).toBeInTheDocument()
  })

  test('as outras ações ficam fora da vista até abrir "Mais ações"', async () => {
    server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([makeListing({ id: 'p1', title: 'Sofá', status: 'paused' })]))))
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

    const card = await cardOf('Sofá')
    expect(within(card).queryByRole('button', { name: 'Remover' })).not.toBeInTheDocument()
    expect(within(card).queryByRole('menuitem')).not.toBeInTheDocument()
    await userEvent.click(within(card).getByRole('button', { name: /^Mais ações/ }))
    expect(within(card).getAllByRole('menuitem').map(i => i.textContent)).toEqual(['Editar', 'Vendido', 'Remover'])
  })
})

describe('menu "Mais ações"', () => {
  beforeEach(() => {
    server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([makeListing({ id: 'a1', title: 'Mesa', status: 'active', expires_at: inDays(20) })]))))
  })

  test('abre com Enter, anda com setas, fecha com Esc e devolve o foco ao botão', async () => {
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    const card = await cardOf('Mesa')
    const trigger = within(card).getByRole('button', { name: /^Mais ações/ })
    trigger.focus()
    await userEvent.keyboard('{Enter}')

    expect(trigger).toHaveAttribute('aria-expanded', 'true')
    expect(within(card).getByRole('menuitem', { name: 'Pausar' })).toHaveFocus()
    await userEvent.keyboard('{ArrowDown}')
    expect(within(card).getByRole('menuitem', { name: 'Vendido' })).toHaveFocus()
    await userEvent.keyboard('{ArrowUp}{ArrowUp}')
    expect(within(card).getByRole('menuitem', { name: 'Remover' })).toHaveFocus() // volta dando a volta

    await userEvent.keyboard('{Escape}')
    expect(within(card).queryByRole('menu')).not.toBeInTheDocument()
    expect(trigger).toHaveAttribute('aria-expanded', 'false')
    expect(trigger).toHaveFocus()
  })

  test('Tab dentro do menu fecha e o foco segue a partir do botão, sem cair no body', async () => {
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    const card = await cardOf('Mesa')
    const trigger = within(card).getByRole('button', { name: /^Mais ações/ })
    trigger.focus()
    await userEvent.keyboard('{Enter}')

    // keydown sem o movimento padrão do Tab: o foco já tem de estar no botão, de onde o Tab segue.
    const item = within(card).getByRole('menuitem', { name: 'Pausar' })
    const notPrevented = fireEvent.keyDown(item, { key: 'Tab' })

    expect(notPrevented).toBe(true)
    expect(within(card).queryByRole('menu')).not.toBeInTheDocument()
    expect(trigger).toHaveFocus()
  })

  test('o diálogo de confirmação prende o foco, fecha com Esc e devolve o foco ao botão do menu', async () => {
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    const card = await cardOf('Mesa')
    const trigger = within(card).getByRole('button', { name: /^Mais ações/ })
    await pick(card, 'Remover')

    const dialog = screen.getByRole('dialog')
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(within(dialog).getByRole('button', { name: 'Cancelar' })).toHaveFocus()
    await userEvent.tab()
    expect(within(dialog).getByRole('button', { name: 'Remover' })).toHaveFocus()
    await userEvent.tab()
    expect(within(dialog).getByRole('button', { name: 'Cancelar' })).toHaveFocus()
    await userEvent.keyboard('{Escape}')

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(trigger).toHaveFocus()
  })
})

test('a linha mostra preço e "Categoria · Bairro", e o vencido diz "Expirou em"', async () => {
  server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([
    makeListing({ id: 'e1', title: 'Cadeira', status: 'expired', price: 120, category: 'sale', neighborhood_name: 'Parque Cecap', expires_at: '2026-08-01T12:00:00Z' }),
    makeListing({ id: 'a1', title: 'Mesa', status: 'active', category: 'rent', price: 800, period: 'month', neighborhood_name: 'Cunha', neighborhood_kind: 'cidade', expires_at: '2026-12-01T12:00:00Z' }),
  ]))))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const expired = await cardOf('Cadeira')
  expect(within(expired).getByText('Venda · Parque Cecap')).toBeInTheDocument()
  expect(within(expired).getByText(/R\$\s*120,00/)).toBeInTheDocument()
  expect(within(expired).getByText('Expirou em 01/08/2026')).toBeInTheDocument()
  const active = await cardOf('Mesa')
  expect(within(active).getByText('Aluguel · Cunha (cidade toda)')).toBeInTheDocument()
  expect(within(active).getByText('expira em 01/12/2026')).toBeInTheDocument()
})

test('enquanto carrega mostra um esqueleto com role="status"', async () => {
  server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([]))))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
  expect(screen.getByRole('status', { name: 'Carregando seus anúncios' })).toBeInTheDocument()
  expect(screen.queryByText('Carregando...')).not.toBeInTheDocument()
  await screen.findByText('Você ainda não tem anúncios.')
})

test('falha numa ação mostra o erro e mantém o anúncio', async () => {
  server.use(
    http.get('*/api/me/listings', () => HttpResponse.json(page([makeListing({ id: 'a1', title: 'Mesa' })]))),
    http.patch('*/api/listings/a1/status', () => HttpResponse.json({ error: 'mudança de status não permitida' }, { status: 422 })),
  )
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const card = await cardOf('Mesa')
  await pick(card, 'Pausar')

  expect(await screen.findByRole('alert')).toHaveTextContent('mudança de status não permitida')
  expect(within(card).getByText('Ativo')).toBeInTheDocument()
})

describe('Remover', () => {
  let deleted: string[]
  beforeEach(() => {
    deleted = []
    server.use(
      http.get('*/api/me/listings', () => HttpResponse.json(page([
        makeListing({ id: 'r1', title: 'Mesa' }),
        makeListing({ id: 'r2', title: 'Cadeira' }),
      ]))),
      http.delete('*/api/listings/:id', ({ params }) => {
        deleted.push(params.id as string)
        return new HttpResponse(null, { status: 204 })
      }),
    )
  })
  afterEach(() => { vi.restoreAllMocks() })

  test('confirmado, apaga e tira só aquele anúncio da lista', async () => {
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

    const card = await cardOf('Mesa')
    await pick(card, 'Remover')
    expect(screen.getByRole('dialog')).toHaveTextContent('Remover o anúncio "Mesa"?')
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Remover' }))

    await vi.waitFor(() => expect(screen.queryByText('Mesa')).not.toBeInTheDocument())
    expect(screen.getByText('Cadeira')).toBeInTheDocument()
    expect(deleted).toEqual(['r1'])
  })

  test('cancelado, não chama a API e mantém o anúncio', async () => {
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

    const card = await cardOf('Mesa')
    await pick(card, 'Remover')
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Cancelar' }))

    expect(screen.getByText('Mesa')).toBeInTheDocument()
    expect(deleted).toEqual([])
  })
})

describe('paginação', () => {
  // Servidor com paginação de verdade sobre uma lista mutável; o tamanho da página vem na resposta.
  function serveMany(n: number, pageSize = 20) {
    let all = Array.from({ length: n }, (_, i) => makeListing({ id: `m${i + 1}`, title: `Anúncio ${i + 1}` }))
    const pages: string[] = []
    server.use(
      http.get('*/api/me/listings', ({ request }) => {
        const p = new URL(request.url).searchParams.get('page') ?? '1'
        pages.push(p)
        const start = (Number(p) - 1) * pageSize
        return HttpResponse.json(page(all.slice(start, start + pageSize), all.length > start + pageSize, pageSize))
      }),
      http.delete('*/api/listings/:id', ({ params }) => {
        all = all.filter(l => l.id !== params.id)
        return new HttpResponse(null, { status: 204 })
      }),
    )
    return pages
  }
  afterEach(() => { vi.restoreAllMocks() })

  test('passa de 20 anúncios com Carregar mais', async () => {
    serveMany(21)
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await screen.findByText('Anúncio 20')
    expect(screen.queryByText('Anúncio 21')).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))

    expect(await screen.findByText('Anúncio 21')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Carregar mais' })).not.toBeInTheDocument()
  })

  test('remover antes de Carregar mais não pula anúncio', async () => {
    const pages = serveMany(21)
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    const card = await cardOf('Anúncio 1')

    await pick(card, 'Remover')
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Remover' }))
    await vi.waitFor(() => expect(screen.queryByText('Anúncio 1')).not.toBeInTheDocument())
    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))

    expect(await screen.findByText('Anúncio 21')).toBeInTheDocument()
    expect(screen.getAllByRole('listitem')).toHaveLength(20)
    expect(pages).toEqual(['1', '1'])
  })

  test('depois de várias remoções, Carregar mais ainda traz os anúncios que faltam', async () => {
    serveMany(25)
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    for (const n of [1, 2, 3]) {
      const card = await cardOf(`Anúncio ${n}`)
      await pick(card, 'Remover')
      await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Remover' }))
      await vi.waitFor(() => expect(screen.queryByText(`Anúncio ${n}`)).not.toBeInTheDocument())
    }

    // Restam 22 no servidor e 17 na tela: cada clique traz anúncios novos até acabar.
    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))
    expect(await screen.findByText('Anúncio 23')).toBeInTheDocument()
    expect(screen.getAllByRole('listitem')).toHaveLength(20)

    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))
    expect(await screen.findByText('Anúncio 25')).toBeInTheDocument()
    expect(screen.getAllByRole('listitem')).toHaveLength(22)
    expect(screen.queryByRole('button', { name: 'Carregar mais' })).not.toBeInTheDocument()
  })

  test('usa o tamanho de página informado pelo servidor', async () => {
    const pages = serveMany(8, 5)
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    const card = await cardOf('Anúncio 1')
    await pick(card, 'Remover')
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Remover' }))
    await vi.waitFor(() => expect(screen.queryByText('Anúncio 1')).not.toBeInTheDocument())

    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))
    expect(await screen.findByText('Anúncio 6')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))

    expect(await screen.findByText('Anúncio 8')).toBeInTheDocument()
    expect(screen.getAllByRole('listitem')).toHaveLength(7)
    expect(pages).toEqual(['1', '1', '2'])
  })

  test('erro no Carregar mais avisa e deixa tentar de novo', async () => {
    serveMany(21)
    let failNext = true
    server.use(http.get('*/api/me/listings', ({ request }) => {
      if (new URL(request.url).searchParams.get('page') === '2' && failNext) {
        failNext = false
        return new HttpResponse(null, { status: 500 })
      }
    }))
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await screen.findByText('Anúncio 20')

    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))
    expect(await screen.findByText('Não foi possível carregar mais anúncios.')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))

    expect(await screen.findByText('Anúncio 21')).toBeInTheDocument()
    expect(screen.queryByText('Não foi possível carregar mais anúncios.')).not.toBeInTheDocument()
  })
})

test('todo anúncio tem botão Editar que abre a tela de edição, mesmo vendido', async () => {
  server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([makeListing({ id: 's1', status: 'sold' })]))))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  await userEvent.click(await screen.findByRole('link', { name: 'Editar' }))

  expect(await screen.findByText('outra página: /my-listings/s1/edit')).toBeInTheDocument()
})

describe('miniatura', () => {
  test('mostra a primeira foto com alt descritivo e, sem foto, o ícone neutro', async () => {
    server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([
      makeListing({ id: 'f1', title: 'Bicicleta', photos: ['http://img/1.jpg', 'http://img/2.jpg'] }),
      makeListing({ id: 'f2', title: 'Sofá', photos: [] }),
    ]))))
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

    const withPhoto = await cardOf('Bicicleta')
    const img = within(withPhoto).getByRole('img', { name: 'Foto do anúncio Bicicleta' })
    expect(img).toHaveAttribute('src', 'http://img/1.jpg')
    const noPhoto = await cardOf('Sofá')
    expect(within(noPhoto).queryByRole('img')).not.toBeInTheDocument()
    expect(within(noPhoto).getByTestId('thumb-placeholder')).toBeInTheDocument()
  })

  test('foto que não carrega vira o ícone neutro', async () => {
    server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([
      makeListing({ id: 'f1', title: 'Bicicleta', photos: ['http://img/quebrada.jpg'] }),
    ]))))
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    const card = await cardOf('Bicicleta')

    fireEvent.error(within(card).getByRole('img', { name: 'Foto do anúncio Bicicleta' }))

    expect(within(card).queryByRole('img')).not.toBeInTheDocument()
    expect(within(card).getByTestId('thumb-placeholder')).toBeInTheDocument()
  })
})

describe('filtros', () => {
  // Servidor que filtra de verdade por ?status= e registra os parâmetros recebidos.
  function serveFiltered(all: Listing[], pageSize = 20) {
    const calls: { status: string | null; page: string | null }[] = []
    server.use(http.get('*/api/me/listings', ({ request }) => {
      const q = new URL(request.url).searchParams
      calls.push({ status: q.get('status'), page: q.get('page') })
      const rows = all.filter(l => !q.get('status') || l.status === q.get('status'))
      const start = (Number(q.get('page') ?? '1') - 1) * pageSize
      return HttpResponse.json(page(rows.slice(start, start + pageSize), rows.length > start + pageSize, pageSize))
    }))
    return calls
  }
  const three = () => [
    makeListing({ id: 'a1', title: 'Mesa', status: 'active' }),
    makeListing({ id: 'p1', title: 'Cadeira', status: 'paused' }),
    makeListing({ id: 's1', title: 'Sofá', status: 'sold' }),
  ]

  test('oferece Todos, Ativos, Pausados, Expirados e Encerrados, com Todos marcado e sem status', async () => {
    const calls = serveFiltered(three())
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await screen.findByText('Mesa')

    for (const name of ['Todos', 'Ativos', 'Pausados', 'Expirados', 'Encerrados']) {
      expect(screen.getByRole('button', { name })).toBeInTheDocument()
    }
    expect(screen.getByRole('button', { name: 'Todos' })).toHaveAttribute('aria-pressed', 'true')
    expect(calls).toEqual([{ status: null, page: '1' }])
  })

  test('trocar o filtro pede o status certo e mostra só aquela situação', async () => {
    const calls = serveFiltered(three())
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await screen.findByText('Mesa')

    await userEvent.click(screen.getByRole('button', { name: 'Pausados' }))

    expect(await screen.findByText('Cadeira')).toBeInTheDocument()
    expect(screen.queryByText('Mesa')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Pausados' })).toHaveAttribute('aria-pressed', 'true')
    expect(calls.at(-1)).toEqual({ status: 'paused', page: '1' })

    await userEvent.click(screen.getByRole('button', { name: 'Todos' }))
    expect(await screen.findByText('Mesa')).toBeInTheDocument()
    expect(calls.at(-1)).toEqual({ status: null, page: '1' })
  })

  test('Carregar mais mantém o filtro e trocar de filtro volta para a página 1', async () => {
    const many = Array.from({ length: 21 }, (_, i) => makeListing({ id: `v${i + 1}`, title: `Vendido ${i + 1}`, status: 'sold' }))
    const calls = serveFiltered([...many, makeListing({ id: 'a1', title: 'Mesa', status: 'active' })])
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await screen.findByText('Vendido 1')

    await userEvent.click(screen.getByRole('button', { name: 'Encerrados' }))
    await screen.findByText('Vendido 20')
    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))
    expect(await screen.findByText('Vendido 21')).toBeInTheDocument()
    expect(calls.at(-1)).toEqual({ status: 'sold', page: '2' })

    await userEvent.click(screen.getByRole('button', { name: 'Ativos' }))
    expect(await screen.findByText('Mesa')).toBeInTheDocument()
    expect(calls.at(-1)).toEqual({ status: 'active', page: '1' })
  })

  test('filtro sem anúncios mostra mensagem daquele filtro, sem convite para criar o primeiro', async () => {
    serveFiltered([makeListing({ id: 'a1', title: 'Mesa', status: 'active' })])
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await screen.findByText('Mesa')

    await userEvent.click(screen.getByRole('button', { name: 'Encerrados' }))

    expect(await screen.findByText('Você não tem anúncios encerrados.')).toBeInTheDocument()
    expect(screen.queryByText('Criar o primeiro anúncio')).not.toBeInTheDocument()
    expect(screen.queryByText('Você ainda não tem anúncios.')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Todos' })).toBeInTheDocument()
  })

  test('trocar de filtro com Carregar mais em andamento descarta a página antiga e não trava o botão', async () => {
    let release!: () => void
    const gate = new Promise<void>(r => { release = r })
    const first = Array.from({ length: 20 }, (_, i) => makeListing({ id: `a${i + 1}`, title: `Anúncio ${i + 1}`, status: 'active' }))
    server.use(http.get('*/api/me/listings', async ({ request }) => {
      const q = new URL(request.url).searchParams
      if (q.get('status') === 'sold') return HttpResponse.json(page([]))
      if (q.get('page') === '2') {
        await gate
        return HttpResponse.json(page([makeListing({ id: 'velho', title: 'Página velha', status: 'active' })]))
      }
      return HttpResponse.json(page(first, true))
    }))
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await screen.findByText('Anúncio 20')

    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))
    await userEvent.click(screen.getByRole('button', { name: 'Encerrados' }))
    await screen.findByText('Você não tem anúncios encerrados.')
    await userEvent.click(screen.getByRole('button', { name: 'Todos' }))
    await screen.findByText('Anúncio 20')
    release()

    expect(await screen.findByRole('button', { name: 'Carregar mais' })).toBeEnabled()
    await new Promise(r => setTimeout(r, 20)) // dá tempo de a resposta velha chegar
    expect(screen.queryByText('Página velha')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Carregar mais' })).toBeEnabled()
  })

  test('resposta atrasada de um filtro anterior não sobrescreve o filtro atual', async () => {
    let releaseAll!: () => void
    const gate = new Promise<void>(r => { releaseAll = r })
    server.use(http.get('*/api/me/listings', async ({ request }) => {
      if (new URL(request.url).searchParams.get('status') === 'paused') {
        await gate
        return HttpResponse.json(page([makeListing({ id: 'p1', title: 'Cadeira', status: 'paused' })]))
      }
      return HttpResponse.json(page([makeListing({ id: 'a1', title: 'Mesa', status: 'active' })]))
    }))
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await screen.findByText('Mesa')

    await userEvent.click(screen.getByRole('button', { name: 'Pausados' }))
    await userEvent.click(screen.getByRole('button', { name: 'Ativos' }))
    await screen.findByText('Mesa')
    releaseAll()
    await new Promise(r => setTimeout(r, 50))

    expect(screen.getByText('Mesa')).toBeInTheDocument()
    expect(screen.queryByText('Cadeira')).not.toBeInTheDocument()
  })

  test('ação que termina depois da troca de filtro segue o filtro atual', async () => {
    let release!: () => void
    const gate = new Promise<void>(r => { release = r })
    let all = three()
    server.use(
      http.get('*/api/me/listings', ({ request }) => {
        const s = new URL(request.url).searchParams.get('status')
        return HttpResponse.json(page(all.filter(l => !s || l.status === s)))
      }),
      http.patch('*/api/listings/a1/status', async () => {
        await gate
        all = all.map(l => (l.id === 'a1' ? { ...l, status: 'paused' } : l))
        return HttpResponse.json(all.find(l => l.id === 'a1'))
      }),
    )
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await screen.findByText('Mesa')
    await userEvent.click(screen.getByRole('button', { name: 'Ativos' }))
    await pick(await cardOf('Mesa'), 'Pausar')
    await userEvent.click(screen.getByRole('button', { name: 'Todos' }))
    await screen.findByText('Sofá')
    release()

    // Em "Todos" o anúncio pausado continua na lista, com a situação nova.
    await vi.waitFor(() => expect(within(screen.getByText('Mesa').closest('li')!).getByText('Pausado')).toBeInTheDocument())
  })

  test('com filtro, o anúncio que deixa de casar sai da lista depois da ação', async () => {
    let all = three()
    server.use(
      http.get('*/api/me/listings', ({ request }) => {
        const s = new URL(request.url).searchParams.get('status')
        return HttpResponse.json(page(all.filter(l => !s || l.status === s)))
      }),
      http.patch('*/api/listings/a1/status', async ({ request }) => {
        const { status } = await request.json() as { status: Listing['status'] }
        all = all.map(l => (l.id === 'a1' ? { ...l, status } : l))
        return HttpResponse.json(all.find(l => l.id === 'a1'))
      }),
    )
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await screen.findByText('Mesa')
    await userEvent.click(screen.getByRole('button', { name: 'Ativos' }))
    const card = await cardOf('Mesa')

    await pick(card, 'Pausar')

    await vi.waitFor(() => expect(screen.queryByText('Mesa')).not.toBeInTheDocument())
  })

  test('em Todos, o anúncio continua na lista depois da ação', async () => {
    serveStatusChanges(makeListing({ id: 'a1', title: 'Mesa', status: 'active' }))
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    const card = await cardOf('Mesa')
    await pick(card, 'Pausar')
    expect(await within(card).findByText('Pausado')).toBeInTheDocument()
  })

  test('erro ao trocar de filtro avisa, mas mantém os filtros para tentar outro', async () => {
    server.use(http.get('*/api/me/listings', ({ request }) => {
      if (new URL(request.url).searchParams.get('status') === 'sold') return new HttpResponse(null, { status: 500 })
      return HttpResponse.json(page([makeListing({ id: 'a1', title: 'Mesa' })]))
    }))
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await screen.findByText('Mesa')

    await userEvent.click(screen.getByRole('button', { name: 'Encerrados' }))
    expect(await screen.findByText('Não foi possível carregar seus anúncios.')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Todos' }))

    expect(await screen.findByText('Mesa')).toBeInTheDocument()
    expect(screen.queryByText('Não foi possível carregar seus anúncios.')).not.toBeInTheDocument()
  })
})

test('só os anúncios ativos têm o botão de compartilhar', async () => {
  server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([
    makeListing({ id: 'a1', title: 'Bicicleta', status: 'active' }),
    makeListing({ id: 'p1', title: 'Sofá', status: 'paused' }),
    makeListing({ id: 's1', title: 'Mesa', status: 'sold' }),
    makeListing({ id: 'e1', title: 'Cadeira', status: 'expired' }),
  ]))))
  renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })

  const active = (await screen.findByText('Bicicleta')).closest('li')!
  expect(within(active).getByRole('button', { name: 'Compartilhar' })).toBeInTheDocument()
  for (const t of ['Sofá', 'Mesa', 'Cadeira']) {
    expect(within(screen.getByText(t).closest('li')!).queryByRole('button', { name: 'Compartilhar' })).not.toBeInTheDocument()
  }
})

describe('Meu painel e Denúncias', () => {
  const reportPage = (items: unknown[], has_more = false) => ({ items, has_more, page_size: 20 })
  const made = (o = {}) => ({ id: 'r1', listing_id: 'l1', listing_title: 'Bicicleta', reason: 'golpe', details: 'Pediu Pix', status: 'open', created_at: '2026-10-01T12:00:00Z', resolved_at: null, ...o })

  test('o título é Meu painel e /my-listings abre Meus anúncios', async () => {
    server.use(http.get('*/api/me/listings', () => HttpResponse.json(page([makeListing({ title: 'Bicicleta' })]))))
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    expect(screen.getByRole('heading', { name: 'Meu painel' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Meus anúncios' })).toHaveAttribute('aria-selected', 'true')
    expect(await screen.findByText('Bicicleta')).toBeInTheDocument()
  })

  test('Denúncias: "Que fiz" mostra título, motivo, detalhes, data e status em português', async () => {
    server.use(http.get('*/api/me/reports/made', () => HttpResponse.json(reportPage([
      made(),
      made({ id: 'r2', listing_id: null, listing_title: 'Sofá', reason: 'outro', status: 'apagado_pelo_dono', resolved_at: '2026-10-02T12:00:00Z' }),
    ]))))
    renderAt(<MyListingsPage />, { route: '/my-listings?secao=denuncias', path: '/my-listings' })
    expect(screen.getByRole('tab', { name: 'Denúncias' })).toHaveAttribute('aria-selected', 'true')
    const first = (await screen.findByText('Bicicleta')).closest('li')!
    expect(within(first).getByText('Aberta')).toBeInTheDocument()
    expect(within(first).getByText('Motivo: Golpe ou fraude')).toBeInTheDocument()
    expect(within(first).getByText('Detalhes: Pediu Pix')).toBeInTheDocument()
    expect(within(screen.getByText('Sofá').closest('li')!).getByText('Apagado pelo dono')).toBeInTheDocument()
  })

  test('"Que fiz" vazio explica', async () => {
    server.use(http.get('*/api/me/reports/made', () => HttpResponse.json(reportPage([]))))
    renderAt(<MyListingsPage />, { route: '/my-listings?secao=denuncias', path: '/my-listings' })
    expect(await screen.findByText('Você ainda não fez denúncias.')).toBeInTheDocument()
  })

  test('"Que recebi" mostra o resultado e nada de quem denunciou', async () => {
    server.use(
      http.get('*/api/me/reports/made', () => HttpResponse.json(reportPage([]))),
      http.get('*/api/me/reports/received', () => HttpResponse.json(reportPage([
        { id: 'r9', listing_title: 'Violão', reason: 'proibido', created_at: '2026-10-01T12:00:00Z', result: 'procedente', resolved_at: '2026-10-03T12:00:00Z' },
      ]))),
    )
    renderAt(<MyListingsPage />, { route: '/my-listings?secao=denuncias', path: '/my-listings' })
    await userEvent.click(await screen.findByRole('button', { name: 'Que recebi' }))
    const card = (await screen.findByText('Violão')).closest('li')!
    expect(within(card).getByText('Procedente')).toBeInTheDocument()
    expect(within(card).getByText('Motivo: Item proibido')).toBeInTheDocument()
    expect(within(card).queryByText(/Detalhes/)).not.toBeInTheDocument()
  })

  test('"Que recebi" vazio explica', async () => {
    server.use(
      http.get('*/api/me/reports/made', () => HttpResponse.json(reportPage([]))),
      http.get('*/api/me/reports/received', () => HttpResponse.json(reportPage([]))),
    )
    renderAt(<MyListingsPage />, { route: '/my-listings?secao=denuncias', path: '/my-listings' })
    await userEvent.click(await screen.findByRole('button', { name: 'Que recebi' }))
    expect(await screen.findByText('Nenhuma denúncia procedente sobre seus anúncios.')).toBeInTheDocument()
  })

  test('trocar para Denúncias pela aba pede só as denúncias', async () => {
    server.use(
      http.get('*/api/me/listings', () => HttpResponse.json(page([]))),
      http.get('*/api/me/reports/made', () => HttpResponse.json(reportPage([made()]))),
    )
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await userEvent.click(screen.getByRole('tab', { name: 'Denúncias' }))
    expect(await screen.findByText('Bicicleta')).toBeInTheDocument()
  })
})

describe('Meu painel: abas, estado e "Carregar mais" das denúncias', () => {
  const rp = (items: unknown[], has_more = false) => ({ items, has_more, page_size: 20 })
  const made = (o = {}) => ({ id: 'r1', listing_id: 'l1', listing_title: 'Bicicleta', reason: 'golpe', details: 'x', status: 'open', created_at: '2026-10-01T12:00:00Z', resolved_at: null, ...o })

  test('resposta atrasada da página 2 de "feitas" não entra em "recebidas"', async () => {
    let release: () => void = () => {}
    const gate = new Promise<void>(r => { release = r })
    server.use(
      http.get('*/api/me/reports/made', async ({ request }) => {
        if (new URL(request.url).searchParams.get('page') === '2') {
          await gate
          return HttpResponse.json(rp([made({ id: 'r2', listing_title: 'Atrasada' })]))
        }
        return HttpResponse.json(rp([made()], true))
      }),
      http.get('*/api/me/reports/received', () => HttpResponse.json(rp([]))),
    )
    renderAt(<MyListingsPage />, { route: '/my-listings?secao=denuncias', path: '/my-listings' })
    await screen.findByText('Bicicleta')
    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))
    await userEvent.click(screen.getByRole('button', { name: 'Que recebi' }))
    await screen.findByText('Nenhuma denúncia procedente sobre seus anúncios.')
    release()
    await new Promise(r => setTimeout(r, 50))
    expect(screen.queryByText('Atrasada')).not.toBeInTheDocument()
    expect(screen.getByText('Nenhuma denúncia procedente sobre seus anúncios.')).toBeInTheDocument()
  })

  test('falha no "Carregar mais" das denúncias mantém a lista e deixa tentar de novo', async () => {
    let fail = true
    server.use(http.get('*/api/me/reports/made', ({ request }) => {
      if (new URL(request.url).searchParams.get('page') === '2') {
        if (fail) return new HttpResponse(null, { status: 500 })
        return HttpResponse.json(rp([made({ id: 'r2', listing_title: 'Segunda' })]))
      }
      return HttpResponse.json(rp([made()], true))
    }))
    renderAt(<MyListingsPage />, { route: '/my-listings?secao=denuncias', path: '/my-listings' })
    await screen.findByText('Bicicleta')
    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))
    expect(await screen.findByText('Não foi possível carregar mais denúncias.')).toBeInTheDocument()
    expect(screen.getByText('Bicicleta')).toBeInTheDocument()
    fail = false
    await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))
    expect(await screen.findByText('Segunda')).toBeInTheDocument()
    expect(screen.getByText('Bicicleta')).toBeInTheDocument()
    expect(screen.queryByText('Não foi possível carregar mais denúncias.')).not.toBeInTheDocument()
  })

  test('as abas respondem a setas, Home e End, com tabIndex móvel', async () => {
    server.use(
      http.get('*/api/me/listings', () => HttpResponse.json(page([]))),
      http.get('*/api/me/reports/made', () => HttpResponse.json(rp([]))),
      http.get('*/api/me/highlights', () => HttpResponse.json({ items: [] })),
    )
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    const anuncios = screen.getByRole('tab', { name: 'Meus anúncios' })
    const destaques = screen.getByRole('tab', { name: 'Meus destaques' })
    const denuncias = screen.getByRole('tab', { name: 'Denúncias' })
    expect(anuncios).toHaveAttribute('tabindex', '0')
    expect(denuncias).toHaveAttribute('tabindex', '-1')
    anuncios.focus()
    await userEvent.keyboard('{ArrowRight}')
    expect(destaques).toHaveAttribute('aria-selected', 'true')
    await userEvent.keyboard('{ArrowRight}')
    expect(denuncias).toHaveAttribute('aria-selected', 'true')
    expect(denuncias).toHaveFocus()
    expect(denuncias).toHaveAttribute('tabindex', '0')
    await userEvent.keyboard('{Home}')
    expect(anuncios).toHaveAttribute('aria-selected', 'true')
    expect(anuncios).toHaveFocus()
    await userEvent.keyboard('{End}')
    expect(denuncias).toHaveAttribute('aria-selected', 'true')
    await userEvent.keyboard('{ArrowLeft}')
    expect(destaques).toHaveAttribute('aria-selected', 'true')
  })

  test('o filtro de Meus anúncios se mantém ao ir a Denúncias e voltar; Denúncias só carrega ao abrir', async () => {
    const statuses: (string | null)[] = []
    let madeCalls = 0
    server.use(
      http.get('*/api/me/listings', ({ request }) => {
        statuses.push(new URL(request.url).searchParams.get('status'))
        return HttpResponse.json(page([]))
      }),
      http.get('*/api/me/reports/made', () => { madeCalls++; return HttpResponse.json(rp([])) }),
    )
    renderAt(<MyListingsPage />, { route: '/my-listings', path: '/my-listings' })
    await userEvent.click(screen.getByRole('button', { name: 'Pausados' }))
    await screen.findByText('Você não tem anúncios pausados.')
    expect(madeCalls).toBe(0)
    await userEvent.click(screen.getByRole('tab', { name: 'Denúncias' }))
    await screen.findByText('Você ainda não fez denúncias.')
    await userEvent.click(screen.getByRole('tab', { name: 'Meus anúncios' }))
    expect(screen.getByRole('button', { name: 'Pausados' })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByText('Você não tem anúncios pausados.')).toBeInTheDocument()
    expect(statuses).toEqual([null, 'paused'])
  })
})

test('a aba Meus destaques abre pelo endereço e lista os destaques da conta', async () => {
  server.use(
    http.get('*/api/me/listings', () => HttpResponse.json(page([]))),
    http.get('*/api/me/highlights', () => HttpResponse.json({ items: [makeHighlight({ title: 'Show do Zeca' })] })),
  )
  renderAt(<MyListingsPage />, { route: '/my-listings?secao=destaques', path: '/my-listings' })
  expect(await screen.findByText('Show do Zeca')).toBeInTheDocument()
  expect(screen.getByRole('tab', { name: 'Meus destaques' })).toHaveAttribute('aria-selected', 'true')
})
