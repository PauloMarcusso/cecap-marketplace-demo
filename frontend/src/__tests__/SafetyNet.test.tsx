import { render, screen, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import App from '../App'
import ErrorBoundary from '../components/ErrorBoundary'
import { makeListing } from '../test/fixtures'
import { server } from '../test/server'

afterEach(() => window.history.pushState({}, '', '/'))

test('rota inexistente mostra a 404 com link para os anúncios', async () => {
  window.history.pushState({}, '', '/nao-existe')
  render(<App />)
  expect(await screen.findByRole('heading', { name: 'Página não encontrada' })).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Ver os anúncios' })).toHaveAttribute('href', '/')
  expect(document.title).toBe('Página não encontrada · Cecap Marketplace')
})

test('um componente que lança erro mostra a página de erro com Recarregar', () => {
  const spy = vi.spyOn(console, 'error').mockImplementation(() => {})
  const Boom = () => { throw new Error('boom') }
  render(<ErrorBoundary><Boom /></ErrorBoundary>)
  expect(screen.getByRole('alert')).toHaveTextContent('Algo deu errado')
  expect(screen.getByRole('button', { name: 'Recarregar' })).toBeInTheDocument()
  spy.mockRestore()
})

test('tela fixa põe o nome dela no título da aba', async () => {
  window.history.pushState({}, '', '/login')
  render(<App />)
  await waitFor(() => expect(document.title).toBe('Entrar · Cecap Marketplace'))
})

test('o detalhe usa o título do anúncio no título da aba', async () => {
  server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing({ title: 'Bicicleta aro 29' }))))
  window.history.pushState({}, '', '/listings/l1')
  render(<App />)
  await waitFor(() => expect(document.title).toBe('Bicicleta aro 29 · Cecap Marketplace'))
})
