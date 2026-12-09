import { render, screen, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import App from '../App'
import type { Me } from '../api/types'
import { useAuthStore } from '../store/authStore'
import { makeMe } from '../test/fixtures'
import { server } from '../test/server'

const emptyFeed = () => HttpResponse.json({ items: [], has_more: false, page_size: 20 })

// Sessão gravada antes de confirmar o e-mail: o Me persistido ainda traz a recusa.
function loginWithStaleMe() {
  const stale: Me = makeMe({ email_confirmed: false, publish_refusal: 'Confirme seu e-mail para anunciar' })
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, stale)
}

test('ao abrir o app com sessão antiga, recarrega o perfil e mostra "+ Anunciar"', async () => {
  loginWithStaleMe()
  server.use(
    http.get('*/api/listings', emptyFeed),
    http.get('*/api/me', () => HttpResponse.json(makeMe({ email_confirmed: true }))),
  )
  render(<App />)

  expect(await screen.findByRole('link', { name: '+ Anunciar' })).toBeInTheDocument()
  expect(useAuthStore.getState().user?.publish_refusal).toBeUndefined()
})

test('se o perfil não carregar, a sessão continua como estava', async () => {
  loginWithStaleMe()
  let meCalls = 0
  server.use(
    http.get('*/api/listings', emptyFeed),
    http.get('*/api/me', () => { meCalls++; return new HttpResponse(null, { status: 500 }) }),
  )
  render(<App />)

  expect(await screen.findByText('Ainda não há anúncios.')).toBeInTheDocument()
  expect(meCalls).toBe(1)
  expect(useAuthStore.getState().tokens).not.toBeNull()
})

test('com sessão de conta suspensa, o /me encerra a sessão e deixa o aviso para o login', async () => {
  loginWithStaleMe()
  server.use(
    http.get('*/api/listings', emptyFeed),
    http.get('*/api/me', () => HttpResponse.json(
      { error: 'Conta suspensa. Fale com o suporte.', code: 'account_suspended' }, { status: 403 })),
  )
  render(<App />)

  expect(await screen.findByText('Ainda não há anúncios.')).toBeInTheDocument()
  await waitFor(() => expect(useAuthStore.getState().tokens).toBeNull())
  expect(useAuthStore.getState().user).toBeNull()
  expect(useAuthStore.getState().sessionNotice).toBe('Conta suspensa. Fale com o suporte.')
})

test('se o /me falhar por rede, a sessão fica e não há aviso', async () => {
  loginWithStaleMe()
  server.use(
    http.get('*/api/listings', emptyFeed),
    http.get('*/api/me', () => HttpResponse.error()),
  )
  render(<App />)

  expect(await screen.findByText('Ainda não há anúncios.')).toBeInTheDocument()
  await new Promise(r => setTimeout(r, 50))
  expect(useAuthStore.getState().tokens).not.toBeNull()
  expect(useAuthStore.getState().user).not.toBeNull()
  expect(useAuthStore.getState().sessionNotice).toBeNull()
})

test('visitante não consulta o perfil', async () => {
  server.use(http.get('*/api/listings', emptyFeed)) // sem handler para /me: onUnhandledFrame 'error' derrubaria o teste
  render(<App />)

  expect(await screen.findByText('Ainda não há anúncios.')).toBeInTheDocument()
  expect(useAuthStore.getState().tokens).toBeNull()
})

test('a rota /confirm-email confirma o link e mostra o resultado', async () => {
  window.history.pushState({}, '', '/confirm-email?token=abc')
  server.use(http.post('*/api/auth/confirm-email', () => new HttpResponse(null, { status: 204 })))
  render(<App />)

  expect(await screen.findByText('E-mail confirmado')).toBeInTheDocument()
  window.history.pushState({}, '', '/')
})

test('a rota /account abre Minha conta para quem tem sessão', async () => {
  window.history.pushState({}, '', '/account')
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ email_confirmed: true }))
  server.use(http.get('*/api/me', () => HttpResponse.json(makeMe({ name: 'Ana Souza', email_confirmed: true }))))
  render(<App />)

  expect(await screen.findByRole('heading', { name: 'Minha conta' })).toBeInTheDocument()
  expect(await screen.findByDisplayValue('Ana Souza')).toHaveAccessibleName('Nome')
  window.history.pushState({}, '', '/')
})
