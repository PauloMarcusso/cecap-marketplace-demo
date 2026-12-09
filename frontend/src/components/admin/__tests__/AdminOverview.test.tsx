import { render, screen } from '@testing-library/react'
import { within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { MemoryRouter } from 'react-router-dom'
import AdminOverview from '../AdminOverview'
import { server } from '../../../test/server'

const base = {
  users: { total: 120, confirmed: 95, suspended: 2, confirmed_percent: 79 },
  listings: { by_status: { active: 40, paused: 7, sold: 12, expired: 3 }, total: 62 },
  pending: { open_reports: 6, listings_with_open_reports: 4, unconfirmed_accounts: 25 },
  activity_30_days: [],
  top_neighborhoods: { items: [], others: 0 },
  neighborhoods_with_active_listings: 5,
  last_7_days: { new_users: 9, new_listings: 14 },
  reports: { open: 6 },
}
const serve = (data: object) => server.use(http.get('*/api/admin/overview', () => HttpResponse.json(data)))
const renderIt = () => render(<MemoryRouter><AdminOverview /></MemoryRouter>)
const href = (name: string | RegExp) => screen.getByRole('link', { name }).getAttribute('href')

test('pendências mostram denúncias e anúncios e levam às listas filtradas', async () => {
  serve(base)
  renderIt()

  expect(await screen.findByRole('link', { name: '6 denúncias abertas em 4 anúncios' })).toBeInTheDocument()
  expect(href('6 denúncias abertas em 4 anúncios')).toBe('/admin?aba=denuncias')
  expect(href('25 contas sem confirmar o e-mail')).toBe('/admin?aba=usuarios&status=nao_confirmado')
})

test('singular nas pendências', async () => {
  serve({ ...base, pending: { open_reports: 1, listings_with_open_reports: 1, unconfirmed_accounts: 1 } })
  renderIt()
  expect(await screen.findByRole('link', { name: '1 denúncia aberta em 1 anúncio' })).toBeInTheDocument()
  expect(screen.getByRole('link', { name: '1 conta sem confirmar o e-mail' })).toBeInTheDocument()
})

test('os quatro indicadores mostram o número e levam à aba certa', async () => {
  serve(base)
  renderIt()

  await screen.findByText('Usuários')
  expect(screen.getByText('120')).toBeInTheDocument()
  expect(screen.getByText('40')).toBeInTheDocument()
  expect(screen.getByText('79%')).toBeInTheDocument()
  expect(screen.getByText('5')).toBeInTheDocument()
  expect(href('Ver usuários')).toBe('/admin?aba=usuarios')
  expect(href('Ver anúncios ativos')).toBe('/admin?aba=anuncios&status=active')
  expect(href('Ver quem falta confirmar')).toBe('/admin?aba=usuarios&status=nao_confirmado')
  expect(href('Ver bairros')).toBe('/admin?aba=bairros')
})

test('sem contas não suspensas por confirmar, o cartão de e-mails não aponta para a lista de não confirmados', async () => {
  serve({ ...base, users: { total: 10, confirmed: 9, suspended: 1, confirmed_percent: 90 }, pending: { open_reports: 0, listings_with_open_reports: 0, unconfirmed_accounts: 0 } })
  renderIt()

  await screen.findByText('90%')
  expect(screen.queryByRole('link', { name: 'Ver quem falta confirmar' })).toBeNull()
  expect(href('Ver todas as contas')).toBe('/admin?aba=usuarios')
})

test('números altos saem com separador de milhar em pendências, indicadores, status e ranking', async () => {
  serve({
    ...base,
    users: { total: 1500000, confirmed: 1000, suspended: 0, confirmed_percent: 0.1 },
    listings: { by_status: { active: 12500, paused: 0, sold: 0, expired: 0 }, total: 12500 },
    pending: { open_reports: 1500000, listings_with_open_reports: 2000, unconfirmed_accounts: 1499000 },
    top_neighborhoods: { items: [hood('1', 'Parque Cecap', 'bairro', 3000)], others: 0 },
    neighborhoods_with_active_listings: 1200,
  })
  renderIt()

  expect(await screen.findByRole('link', { name: '1.500.000 denúncias abertas em 2.000 anúncios' })).toBeInTheDocument()
  expect(screen.getByRole('link', { name: '1.499.000 contas sem confirmar o e-mail' })).toBeInTheDocument()
  expect(screen.getByText('1.500.000')).toBeInTheDocument()
  expect(screen.getByText('12.500')).toBeInTheDocument()
  expect(screen.getByText('1.200')).toBeInTheDocument()
  expect(screen.getByText('Ativos: 12.500 (100%)')).toBeInTheDocument()
  expect(screen.getByRole('img', { name: /Status dos anúncios/ })).toHaveAccessibleName(/Total 12\.500\. Ativos: 12\.500/)
  expect(screen.getByText('3.000 anúncios ativos')).toBeInTheDocument()
})

test('app sem dados: zeros, estado positivo e nenhuma pendência com link', async () => {
  serve({
    ...base,
    users: { total: 0, confirmed: 0, suspended: 0, confirmed_percent: 0 },
    listings: { by_status: { active: 0, paused: 0, sold: 0, expired: 0 }, total: 0 },
    pending: { open_reports: 0, listings_with_open_reports: 0, unconfirmed_accounts: 0 },
    neighborhoods_with_active_listings: 0,
  })
  renderIt()

  expect(await screen.findByText('Nada pendente por aqui.')).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: /denúncia/ })).not.toBeInTheDocument()
  expect(screen.queryByRole('link', { name: /sem confirmar/ })).not.toBeInTheDocument()
  expect(screen.getByText('0%')).toBeInTheDocument()
})

test('avisa quando não consegue carregar e tenta de novo', async () => {
  server.use(http.get('*/api/admin/overview', () => new HttpResponse(null, { status: 500 })))
  renderIt()
  expect(await screen.findByText('Não foi possível carregar a visão geral.')).toBeInTheDocument()

  serve(base)
  await userEvent.click(screen.getByRole('button', { name: 'Tentar de novo' }))
  expect(await screen.findByText('79%')).toBeInTheDocument()
})

const days = (n: number, f: (i: number) => [number, number]) =>
  Array.from({ length: n }, (_, i) => ({ date: `2026-11-${String(i + 1).padStart(2, '0')}`, new_listings: f(i)[0], new_users: f(i)[1] }))
const hood = (id: string, name: string, kind = 'bairro', n = 3) => ({ id, name, city: 'Guarulhos', state: 'SP', kind, active_listings: n })

test('atividade tudo zero: sem NaN no SVG, com texto alternativo e tabela fechada', async () => {
  serve({ ...base, activity_30_days: days(30, () => [0, 0]) })
  const { container } = renderIt()
  const svg = await screen.findByRole('img', { name: /Atividade em 30 dias/ })
  expect(svg).toHaveAccessibleName(/Nenhuma atividade de 01\/11 a 30\/11/)
  expect(container.innerHTML).not.toMatch(/NaN|Infinity/)
  expect(screen.getByText(/Anúncios novos \(linha contínua, círculos\): 0 no período/)).toBeInTheDocument()
  expect(screen.getByText(/Cadastros \(linha tracejada, quadrados\): 0 no período/)).toBeInTheDocument()
  expect(container.querySelector('details')).not.toHaveAttribute('open')
  expect(container.querySelectorAll('tbody tr')).toHaveLength(30)
})

test('atividade com valores altos usa rótulo curto e soma o período', async () => {
  serve({ ...base, activity_30_days: days(30, i => [i === 3 ? 12500 : 1, 2]) })
  const { container } = renderIt()
  const svg = await screen.findByRole('img', { name: /Atividade em 30 dias/ })
  expect(within(svg as unknown as HTMLElement).getByText('12,5 mil')).toBeInTheDocument()
  expect(svg).toHaveAccessibleName(/12\.529 anúncios novos e 60 cadastros\. Maior valor em um dia: 12\.500\./)
  expect(screen.getByText(/Anúncios novos \(linha contínua, círculos\): 12\.529 no período/)).toBeInTheDocument()
  expect(container.innerHTML).not.toMatch(/NaN/)
})

test('atividade vazia (lista sem dias) mostra estado sem dados', async () => {
  serve(base)
  renderIt()
  expect(await screen.findByText('Sem dados de atividade ainda.')).toBeInTheDocument()
})

test('status mostra rótulos, número e percentual de cada fatia', async () => {
  serve(base)
  renderIt()
  const svg = await screen.findByRole('img', { name: /Status dos anúncios/ })
  expect(svg).toHaveAccessibleName(/Total 62/)
  expect(screen.getByText('Ativos: 40 (65%)')).toBeInTheDocument()
  expect(screen.getByText('Pausados: 7 (11%)')).toBeInTheDocument()
  expect(screen.getByText('Expirados: 3 (5%)')).toBeInTheDocument()
  expect(screen.getByText('Encerrados: 12 (19%)')).toBeInTheDocument()
  expect(screen.queryByText(/vendido/i)).not.toBeInTheDocument()
})

test('status com total zero mostra estado vazio sem barra', async () => {
  serve({ ...base, listings: { by_status: { active: 0, paused: 0, sold: 0, expired: 0 }, total: 0 } })
  renderIt()
  expect(await screen.findByText('Nenhum anúncio ainda.')).toBeInTheDocument()
  expect(screen.queryByRole('img', { name: /Status dos anúncios/ })).not.toBeInTheDocument()
  expect(screen.getByText('Encerrados: 0')).toBeInTheDocument()
})

test('status com fatia minúscula continua na legenda', async () => {
  serve({ ...base, listings: { by_status: { active: 100000, paused: 1, sold: 0, expired: 0 }, total: 100001 } })
  renderIt()
  expect(await screen.findByText('Pausados: 1 (0%)')).toBeInTheDocument()
})

test('ranking mostra cidade/UF, rótulo de cidade toda e Outros só quando há', async () => {
  serve({ ...base, top_neighborhoods: { items: [hood('1', 'Parque Cecap', 'bairro', 9), hood('2', 'Cunha', 'cidade', 4)], others: 6 } })
  renderIt()
  const list = (await screen.findByText('Bairros com mais anúncios')).closest('section') as HTMLElement
  expect(within(list).getByText('Parque Cecap')).toBeInTheDocument()
  expect(within(list).getByText('Cunha (cidade toda)')).toBeInTheDocument()
  expect(within(list).getAllByText(/· Guarulhos\/SP/)).toHaveLength(2)
  expect(within(list).getByText('Outros')).toBeInTheDocument()
  expect(within(list).getByText('6 anúncios ativos')).toBeInTheDocument()
})

test('ranking sem Outros e sem bairros', async () => {
  serve({ ...base, top_neighborhoods: { items: [hood('1', 'Vila Barros', 'bairro', 1)], others: 0 } })
  renderIt()
  expect(await screen.findByText('1 anúncio ativo')).toBeInTheDocument()
  expect(screen.queryByText('Outros')).not.toBeInTheDocument()
})

test('ranking vazio mostra estado sem dados', async () => {
  serve(base)
  renderIt()
  expect(await screen.findByText('Nenhum anúncio ativo em bairros ainda.')).toBeInTheDocument()
})

test('percentual de e-mails confirmados com vírgula decimal', async () => {
  serve({ ...base, users: { total: 38, confirmed: 23, suspended: 0, confirmed_percent: 60.5 } })
  renderIt()
  expect(await screen.findByText('60,5%')).toBeInTheDocument()
})

const statusOnly = (active: number, paused: number, expired: number, sold: number) =>
  serve({ ...base, listings: { by_status: { active, paused, sold, expired }, total: active + paused + sold + expired } })

test('status: percentuais inteiros somam 100 (1/1/1)', async () => {
  statusOnly(1, 1, 1, 0)
  renderIt()
  expect(await screen.findByText('Ativos: 1 (34%)')).toBeInTheDocument()
  expect(screen.getByText('Pausados: 1 (33%)')).toBeInTheDocument()
  expect(screen.getByText('Expirados: 1 (33%)')).toBeInTheDocument()
  expect(screen.getByText('Encerrados: 0 (0%)')).toBeInTheDocument()
  expect(screen.getByRole('img', { name: /Status dos anúncios/ })).toHaveAccessibleName(/Ativos: 1 \(34%\); Pausados: 1 \(33%\); Expirados: 1 \(33%\); Encerrados: 0 \(0%\)/)
})

test('status: maiores restos com 1/1/1/3, empate na ordem de STATUS', async () => {
  statusOnly(1, 1, 1, 3)
  renderIt()
  expect(await screen.findByText('Ativos: 1 (17%)')).toBeInTheDocument()
  expect(screen.getByText('Pausados: 1 (17%)')).toBeInTheDocument()
  expect(screen.getByText('Expirados: 1 (16%)')).toBeInTheDocument()
  expect(screen.getByText('Encerrados: 3 (50%)')).toBeInTheDocument()
  expect(screen.getByRole('img', { name: /Status dos anúncios/ })).toHaveAccessibleName(/Ativos: 1 \(17%\); Pausados: 1 \(17%\); Expirados: 1 \(16%\); Encerrados: 3 \(50%\)/)
})

test.each([
  [999, '999'], [1000, '1 mil'], [12500, '12,5 mil'], [999949, '999,9 mil'],
  [999950, '1 mi'], [999999, '1 mi'], [1000000, '1 mi'], [1500000, '1,5 mi'],
])('atividade: rótulo curto de %i é %s', async (max, label) => {
  serve({ ...base, activity_30_days: days(30, i => [i === 3 ? max : 1, 2]) })
  renderIt()
  const svg = await screen.findByRole('img', { name: /Atividade em 30 dias/ })
  expect(within(svg as unknown as HTMLElement).getByText(label)).toBeInTheDocument()
})
