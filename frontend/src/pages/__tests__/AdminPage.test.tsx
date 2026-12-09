import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import AdminPage from '../AdminPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { usePendingHighlightsStore } from '../../store/pendingHighlightsStore'

beforeEach(() => {
  usePendingHighlightsStore.setState({ pending: null })
  server.use(
    http.get('*/api/admin/overview', () => HttpResponse.json({
      users: { total: 120, confirmed: 95, suspended: 0, confirmed_percent: 79 },
      listings: { by_status: { active: 40, paused: 7, sold: 12, expired: 3 }, total: 62 },
      pending: { open_reports: 4, listings_with_open_reports: 3, unconfirmed_accounts: 25 },
      activity_30_days: [],
      top_neighborhoods: { items: [], others: 0 },
      neighborhoods_with_active_listings: 5,
      last_7_days: { new_users: 9, new_listings: 14 },
      reports: { open: 4 },
    })),
    http.get('*/api/admin/reports', () => HttpResponse.json({ items: [], has_more: false, page_size: 20 })),
    http.get('*/api/admin/highlights', () => HttpResponse.json({ items: [] })),
    http.get('*/api/admin/listings', () => HttpResponse.json({ items: [], has_more: false, page_size: 20 })),
    http.get('*/api/admin/users', () => HttpResponse.json({ items: [], has_more: false, page_size: 20 })),
    http.get('*/api/admin/actions', () => HttpResponse.json({ items: [], has_more: false, page_size: 20 })),
  )
})

test('tem as abas Visão geral, Denúncias, Anúncios, Destaques, Usuários, Bairros e Histórico, começando pela Visão geral', async () => {
  renderAt(<AdminPage />, { route: '/admin', path: '/admin' })

  const tabs = screen.getAllByRole('tab')
  expect(tabs.map(t => t.textContent)).toEqual(['Visão geral', 'Denúncias', 'Anúncios', 'Destaques', 'Usuários', 'Bairros', 'Histórico'])
  expect(screen.getByRole('tab', { name: 'Visão geral' })).toHaveAttribute('aria-selected', 'true')
  expect(screen.getByRole('tabpanel', { name: 'Visão geral' })).toBeInTheDocument()
  expect(await screen.findByText('120')).toBeInTheDocument()
})

test('trocar de aba mostra o painel dela e grava a aba no endereço', async () => {
  renderAt(<AdminPage />, { route: '/admin', path: '/admin' })

  await userEvent.click(screen.getByRole('tab', { name: 'Anúncios' }))
  expect(screen.getByRole('tab', { name: 'Anúncios' })).toHaveAttribute('aria-selected', 'true')
  expect(screen.getByRole('tabpanel', { name: 'Anúncios' })).toBeInTheDocument()
  expect(await screen.findByText('Nenhum anúncio encontrado.')).toBeInTheDocument()

  await userEvent.click(screen.getByRole('tab', { name: 'Usuários' }))
  expect(screen.getByRole('tabpanel', { name: 'Usuários' })).toBeInTheDocument()
  expect(await screen.findByText('Nenhuma conta encontrada.')).toBeInTheDocument()

  await userEvent.click(screen.getByRole('tab', { name: 'Histórico' }))
  expect(await screen.findByText('Nenhum registro encontrado.')).toBeInTheDocument()

  await userEvent.click(screen.getByRole('tab', { name: 'Denúncias' }))
  expect(screen.getByRole('tabpanel', { name: 'Denúncias' })).toBeInTheDocument()
  expect(await screen.findByText('Nenhuma denúncia aberta.')).toBeInTheDocument()
})

test('abre direto na aba do endereço', async () => {
  renderAt(<AdminPage />, { route: '/admin?aba=historico', path: '/admin' })

  expect(screen.getByRole('tab', { name: 'Histórico' })).toHaveAttribute('aria-selected', 'true')
  expect(await screen.findByText('Nenhum registro encontrado.')).toBeInTheDocument()
})

test('aba desconhecida no endereço cai na Visão geral', () => {
  renderAt(<AdminPage />, { route: '/admin?aba=nada', path: '/admin' })
  expect(screen.getByRole('tab', { name: 'Visão geral' })).toHaveAttribute('aria-selected', 'true')
})

test('setas do teclado andam entre as abas', async () => {
  renderAt(<AdminPage />, { route: '/admin', path: '/admin' })

  screen.getByRole('tab', { name: 'Visão geral' }).focus()
  await userEvent.keyboard('{ArrowRight}')
  expect(screen.getByRole('tab', { name: 'Denúncias' })).toHaveFocus()
  expect(screen.getByRole('tab', { name: 'Denúncias' })).toHaveAttribute('aria-selected', 'true')
  await userEvent.keyboard('{ArrowLeft}{ArrowLeft}')
  expect(screen.getByRole('tab', { name: 'Histórico' })).toHaveFocus()

  await userEvent.keyboard('{Home}')
  expect(screen.getByRole('tab', { name: 'Visão geral' })).toHaveFocus()
  expect(screen.getByRole('tab', { name: 'Visão geral' })).toHaveAttribute('aria-selected', 'true')
  await userEvent.keyboard('{End}')
  expect(screen.getByRole('tab', { name: 'Histórico' })).toHaveFocus()
  expect(screen.getByRole('tab', { name: 'Histórico' })).toHaveAttribute('aria-selected', 'true')
})

test('só a aba ativa aponta para um painel, que existe e recebe foco', () => {
  renderAt(<AdminPage />, { route: '/admin?aba=anuncios', path: '/admin' })

  const active = screen.getByRole('tab', { name: 'Anúncios' })
  const panel = screen.getByRole('tabpanel')
  expect(active).toHaveAttribute('aria-controls', panel.id)
  expect(panel).toHaveAttribute('tabindex', '0')
  expect(screen.getByRole('tab', { name: 'Visão geral' })).not.toHaveAttribute('aria-controls')
  expect(screen.getByRole('tab', { name: 'Histórico' })).not.toHaveAttribute('aria-controls')
})

test('link da pendência abre a aba Usuários já filtrada, e o filtro vem do endereço', async () => {
  const calls: URLSearchParams[] = []
  server.use(http.get('*/api/admin/users', ({ request }) => {
    calls.push(new URL(request.url).searchParams)
    return HttpResponse.json({ items: [], has_more: false, page_size: 20 })
  }))
  renderAt(<AdminPage />, { route: '/admin', path: '/admin' })

  await userEvent.click(await screen.findByRole('link', { name: '25 contas sem confirmar o e-mail' }))
  expect(screen.getByRole('tab', { name: 'Usuários' })).toHaveAttribute('aria-selected', 'true')
  expect(await screen.findByLabelText('Situação')).toHaveValue('nao_confirmado')
  expect(calls.at(-1)?.get('status')).toBe('nao_confirmado')
})

test('filtro da aba Anúncios vem do endereço, e trocar a aba limpa o filtro', async () => {
  const calls: URLSearchParams[] = []
  server.use(http.get('*/api/admin/listings', ({ request }) => {
    calls.push(new URL(request.url).searchParams)
    return HttpResponse.json({ items: [], has_more: false, page_size: 20 })
  }))
  renderAt(<AdminPage />, { route: '/admin?aba=anuncios&status=active', path: '/admin' })

  expect(await screen.findByLabelText('Status')).toHaveValue('active')
  await waitFor(() => expect(calls.at(-1)?.get('status')).toBe('active'))
  await userEvent.selectOptions(screen.getByLabelText('Status'), 'paused')
  await waitFor(() => expect(calls.at(-1)?.get('status')).toBe('paused'))

  await userEvent.click(screen.getByRole('tab', { name: 'Usuários' }))
  await userEvent.click(screen.getByRole('tab', { name: 'Anúncios' }))
  expect(await screen.findByLabelText('Status')).toHaveValue('')
})

test('valores inválidos no endereço caem no padrão', async () => {
  renderAt(<AdminPage />, { route: '/admin?aba=usuarios&status=xyz', path: '/admin' })
  expect(await screen.findByLabelText('Situação')).toHaveValue('')
})

test('situação das denúncias vem do endereço', async () => {
  server.use(http.get('*/api/admin/reports', () => HttpResponse.json({ items: [], has_more: false, page_size: 20 })))
  renderAt(<AdminPage />, { route: '/admin?aba=denuncias&situacao=procedente', path: '/admin' })
  expect(await screen.findByLabelText('Situação')).toHaveValue('procedente')
})

test('a aba Destaques mostra a bolinha com os pedidos aguardando', async () => {
  server.use(http.get('*/api/admin/highlights', () => HttpResponse.json({ items: [{ id: 'a' }, { id: 'b' }, { id: 'c' }] })))
  renderAt(<AdminPage />, { route: '/admin', path: '/admin' })
  expect(await screen.findByRole('tab', { name: /Destaques\s*3\s*pedidos aguardando/ })).toBeInTheDocument()
})

test('sem pedidos de destaque a aba Destaques não tem bolinha', async () => {
  renderAt(<AdminPage />, { route: '/admin', path: '/admin' })
  await screen.findByRole('tab', { name: 'Visão geral' })
  await waitFor(() => expect(usePendingHighlightsStore.getState().pending).toBe(0))
  expect(screen.getByRole('tab', { name: 'Destaques' })).toBeInTheDocument()
})
