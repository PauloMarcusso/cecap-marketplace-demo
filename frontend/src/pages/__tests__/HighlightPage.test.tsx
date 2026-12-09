import { screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import HighlightPage from '../HighlightPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import type { HighlightPublic } from '../../api/types'

const base: HighlightPublic = {
  id: 'h1', kind: 'event', title: 'Show do Zeca', summary: '', location: 'Clube Recreativo', ticket_price: 'R$ 80',
  description: 'Noite de pagode', link_url: 'https://ingressos.example/zeca', starts_at: '2026-12-20T23:00:00Z', ends_at: null,
  neighborhood_id: 'n1', neighborhood_name: 'Parque Cecap', neighborhood_kind: 'bairro', banner_photo: 'http://x/banner.jpg',
  photos: ['http://x/cartaz.jpg', 'http://x/palco.jpg'], sponsored: true,
}
const show = () => renderAt(<HighlightPage />, { route: '/destaques/h1', path: '/destaques/:id' })

test('mostra Patrocinado, os detalhes do evento, as fotos e o botão que abre o link em outra aba', async () => {
  server.use(http.get('*/api/highlights/h1', () => HttpResponse.json(base)))
  show()
  expect(await screen.findByRole('heading', { name: 'Show do Zeca' })).toBeInTheDocument()
  expect(screen.getByText('Patrocinado')).toBeInTheDocument()
  expect(screen.getByText('Clube Recreativo')).toBeInTheDocument()
  expect(screen.getByText('R$ 80')).toBeInTheDocument()
  expect(screen.getByText('Noite de pagode')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Foto 2' })).toBeInTheDocument()
  expect(screen.getByAltText('Show do Zeca, foto 1 de 2')).toHaveAttribute('src', 'http://x/cartaz.jpg')
  const link = screen.getByRole('link', { name: /Saber mais ou comprar/ })
  expect(link).toHaveAttribute('href', 'https://ingressos.example/zeca')
  expect(link).toHaveAttribute('target', '_blank')
  expect(link).toHaveAttribute('rel', 'noopener noreferrer')
})

test('divulgação mostra o texto curto e a validade, não o local', async () => {
  server.use(http.get('*/api/highlights/h1', () => HttpResponse.json({
    ...base, kind: 'promo', summary: 'Pizza em dobro às terças', location: '', ticket_price: '', ends_at: '2026-12-31T23:00:00Z', photos: [],
  })))
  show()
  expect(await screen.findByText('Pizza em dobro às terças')).toBeInTheDocument()
  expect(screen.getByText('Descrição')).toBeInTheDocument()
  expect(screen.queryByText('Resumo')).toBeNull()
  expect(screen.getByText('Divulgação')).toBeInTheDocument()
  expect(screen.queryByText('Ingresso')).not.toBeInTheDocument()
  // Sem fotos da página, a do banner serve de foto.
  expect(screen.getByAltText('Show do Zeca, foto 1 de 1')).toHaveAttribute('src', 'http://x/banner.jpg')
})

test('destaque inexistente ou fora do ar (404) mostra a página de não encontrado', async () => {
  server.use(http.get('*/api/highlights/h1', () => HttpResponse.json({ error: 'não encontrado' }, { status: 404 })))
  show()
  expect(await screen.findByRole('heading', { name: 'Página não encontrada' })).toBeInTheDocument()
})

test('falha de rede oferece tentar de novo', async () => {
  server.use(http.get('*/api/highlights/h1', () => HttpResponse.json({ error: 'x' }, { status: 500 })))
  show()
  expect(await screen.findByRole('button', { name: 'Tentar de novo' })).toBeInTheDocument()
})

test('link que não é https não vira botão (defesa em profundidade)', async () => {
  server.use(http.get('*/api/highlights/h1', () => HttpResponse.json({ ...base, link_url: 'javascript:alert(1)' })))
  show()
  expect(await screen.findByRole('heading', { name: 'Show do Zeca' })).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: /Saber mais ou comprar/ })).not.toBeInTheDocument()
  expect(document.querySelector('a[href^="javascript"]')).toBeNull()
})
