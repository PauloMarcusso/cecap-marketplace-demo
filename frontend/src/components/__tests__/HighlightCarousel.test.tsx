import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import HighlightCarousel from '../HighlightCarousel'
import type { HighlightBanner } from '../../api/types'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'

const banner = (o: Partial<HighlightBanner> = {}): HighlightBanner => ({
  id: 'h1', kind: 'event', title: 'Festa do bairro', summary: '', location: 'Clube Recreativo', ticket_price: 'R$ 20',
  starts_at: '2026-12-20T23:00:00Z', ends_at: null, neighborhood_id: 'n1', neighborhood_name: 'Parque Cecap',
  neighborhood_kind: 'bairro', banner_photo: 'https://img.example/a.jpg', sponsored: true, ...o,
})
const serve = (items: HighlightBanner[]) => server.use(http.get('*/api/highlights/carousel', () => HttpResponse.json({ items })))
const show = () => renderAt(
  <Routes>
    <Route path="/" element={<HighlightCarousel />} />
    <Route path="/destaques/:id" element={<p>Página do destaque</p>} />
  </Routes>,
)

test('sem destaque não renderiza nada', async () => {
  serve([])
  const { container } = show()
  await new Promise(r => setTimeout(r, 30))
  expect(container).toBeEmptyDOMElement()
})

test('se a chamada falhar, não renderiza nada', async () => {
  server.use(http.get('*/api/highlights/carousel', () => HttpResponse.json({ error: 'x' }, { status: 500 })))
  const { container } = show()
  await new Promise(r => setTimeout(r, 30))
  expect(container).toBeEmptyDOMElement()
})

test('mostra Patrocinado, título, detalhe e Ver detalhes como texto, sem setas com um só', async () => {
  serve([banner()])
  show()
  expect(await screen.findByRole('heading', { name: 'Festa do bairro' })).toBeInTheDocument()
  expect(screen.getByText('Patrocinado')).toBeInTheDocument()
  expect(screen.getByText('Ver detalhes')).toBeInTheDocument()
  expect(screen.getByText(/Clube Recreativo · Ingresso R\$ 20/)).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Próximo destaque' })).toBeNull()
})

test('divulgação mostra o resumo e o prazo', async () => {
  serve([banner({ kind: 'promo', title: 'Bolos', summary: 'Bolo caseiro', ends_at: '2026-12-31T20:00:00Z' })])
  show()
  expect(await screen.findByText(/Bolo caseiro · Até /)).toBeInTheDocument()
})

test('clicar no banner abre a página do destaque', async () => {
  serve([banner({ id: 'abc' })])
  show()
  await userEvent.click(await screen.findByRole('link', { name: /Ver detalhes: Festa do bairro/ }))
  expect(screen.getByText(/\/destaques\/abc/)).toBeInTheDocument()
})

test('setas, pontos e teclado trocam o banner, em volta', async () => {
  serve([banner({ id: 'a', title: 'Um' }), banner({ id: 'b', title: 'Dois' }), banner({ id: 'c', title: 'Três' })])
  show()
  await screen.findByRole('heading', { name: 'Um' })
  await userEvent.click(screen.getByRole('button', { name: 'Próximo destaque' }))
  expect(screen.getByRole('heading', { name: 'Dois' })).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Destaque anterior' }))
  await userEvent.click(screen.getByRole('button', { name: 'Destaque anterior' }))
  expect(screen.getByRole('heading', { name: 'Três' })).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Destaque 2 de 3' }))
  expect(screen.getByRole('heading', { name: 'Dois' })).toBeInTheDocument()
  screen.getByRole('button', { name: 'Próximo destaque' }).focus()
  await userEvent.keyboard('{ArrowRight}')
  expect(screen.getByRole('heading', { name: 'Três' })).toBeInTheDocument()
  await userEvent.keyboard('{ArrowLeft}{ArrowLeft}')
  expect(screen.getByRole('heading', { name: 'Um' })).toBeInTheDocument()
})

test('deslizar troca o banner', async () => {
  serve([banner({ id: 'a', title: 'Um' }), banner({ id: 'b', title: 'Dois' })])
  show()
  const region = (await screen.findByRole('heading', { name: 'Um' })).closest('section')!
  const touch = (x: number) => ({ touches: [{ clientX: x, clientY: 10 }], changedTouches: [{ clientX: x, clientY: 10 }] })
  const { fireEvent } = await import('@testing-library/react')
  fireEvent.touchStart(region, touch(200))
  fireEvent.touchEnd(region, touch(80))
  expect(within(region).getByRole('heading', { name: 'Dois' })).toBeInTheDocument()
  fireEvent.touchStart(region, touch(80))
  fireEvent.touchEnd(region, touch(200))
  expect(within(region).getByRole('heading', { name: 'Um' })).toBeInTheDocument()
})

test('mantém a ordem que a API mandou', async () => {
  serve([banner({ id: 'z', title: 'Zeta' }), banner({ id: 'a', title: 'Alfa' })])
  show()
  expect(await screen.findByRole('heading', { name: 'Zeta' })).toBeInTheDocument()
})

test('ingresso é o texto livre do destaque, como na página pública, com o rótulo', async () => {
  serve([banner({ ticket_price: 'Grátis' })])
  show()
  expect(await screen.findByText(/Clube Recreativo · Ingresso Grátis/)).toBeInTheDocument()
})

test('sem ingresso a linha não traz o rótulo', async () => {
  serve([banner({ ticket_price: '' })])
  show()
  expect(await screen.findByText(/Clube Recreativo/)).toBeInTheDocument()
  expect(screen.queryByText(/Ingresso/)).toBeNull()
})

test('as setas ficam no meio vertical do banner e o texto tem recuo lateral para não ficar embaixo delas', async () => {
  serve([banner(), banner({ id: 'h2', title: 'Outro' })])
  show()
  const next = await screen.findByRole('button', { name: 'Próximo destaque' })
  expect(next.className).toMatch(/\btop-1\/2\b/)
  expect(next.className).toMatch(/-translate-y-1\/2/)
  expect(next.className).toMatch(/\bh-11\b/)
  expect(next.className).toMatch(/\bw-11\b/)
  const text = screen.getByRole('heading', { name: 'Festa do bairro' }).parentElement!
  expect(text.className).toMatch(/\bpx-14\b/)
  expect(text.className).toMatch(/\bsm:px-16\b/)
})

test('ao trocar de usuário, o banner antigo some enquanto a resposta nova não chega', async () => {
  serve([banner({ title: 'Do bairro antigo' })])
  const ui = (userId?: string) => <MemoryRouter><HighlightCarousel userId={userId} /></MemoryRouter>
  const { rerender } = render(ui('u1'))
  expect(await screen.findByRole('heading', { name: 'Do bairro antigo' })).toBeInTheDocument()
  server.use(http.get('*/api/highlights/carousel', () => new Promise(() => {}))) // resposta nova pendente
  rerender(ui('u2'))
  expect(screen.queryByRole('heading', { name: 'Do bairro antigo' })).toBeNull()
})

test('os pontos não cobrem a faixa de baixo do banner: só os botões recebem toque', async () => {
  serve([banner({ id: 'a', title: 'Um' }), banner({ id: 'b', title: 'Dois' })])
  show()
  const dot = await screen.findByRole('button', { name: 'Destaque 1 de 2' })
  expect(dot.parentElement).toHaveClass('pointer-events-none')
  expect(dot).toHaveClass('pointer-events-auto')
})
