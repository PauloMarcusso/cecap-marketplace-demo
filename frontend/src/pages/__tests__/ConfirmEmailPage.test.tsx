import { StrictMode } from 'react'
import { render, screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import ConfirmEmailPage from '../ConfirmEmailPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeMe } from '../../test/fixtures'
import { useAuthStore } from '../../store/authStore'

const route = '/confirm-email?token=abc123'
const renderPage = (r = route) => renderAt(<ConfirmEmailPage />, { route: r, path: '/confirm-email' })

test('link válido mostra "E-mail confirmado" e envia o token', async () => {
  let body: unknown
  server.use(http.post('*/api/auth/confirm-email', async ({ request }) => { body = await request.json(); return new HttpResponse(null, { status: 204 }) }))
  renderPage()

  expect(await screen.findByText('E-mail confirmado')).toBeInTheDocument()
  expect(body).toEqual({ token: 'abc123' })
})

test('link inválido mostra o erro da API', async () => {
  const message = 'link de confirmação inválido, expirado ou já usado; peça um novo'
  server.use(http.post('*/api/auth/confirm-email', () => HttpResponse.json({ error: message }, { status: 400 })))
  renderPage()

  expect(await screen.findByRole('alert')).toHaveTextContent(message)
  expect(screen.queryByText('E-mail confirmado')).not.toBeInTheDocument()
})

test('link reaberto por quem já confirmou mostra "E-mail já confirmado"', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ email_confirmed: true }))
  server.use(
    http.post('*/api/auth/confirm-email', () => HttpResponse.json({ error: 'link de confirmação inválido, expirado ou já usado; peça um novo' }, { status: 400 })),
    http.get('*/api/me', () => HttpResponse.json(makeMe({ email_confirmed: true }))),
  )
  renderPage()

  expect(await screen.findByRole('status')).toHaveTextContent('E-mail já confirmado')
  expect(screen.queryByRole('alert')).not.toBeInTheDocument()
})

test('link inválido com sessão de conta não confirmada mantém o erro da API', async () => {
  const message = 'link de confirmação inválido, expirado ou já usado; peça um novo'
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ email_confirmed: false }))
  let meCalls = 0
  server.use(
    http.post('*/api/auth/confirm-email', () => HttpResponse.json({ error: message }, { status: 400 })),
    http.get('*/api/me', () => { meCalls++; return HttpResponse.json(makeMe({ email_confirmed: false })) }),
  )
  renderPage()

  expect(await screen.findByRole('alert')).toHaveTextContent(message)
  expect(meCalls).toBe(1)
  expect(screen.queryByRole('status')).not.toBeInTheDocument()
})

test('sem token na URL mostra erro sem chamar a API', async () => {
  renderPage('/confirm-email')
  expect(await screen.findByRole('alert')).toHaveTextContent('Link de confirmação inválido')
})

test('com sessão aberta, recarrega o perfil e o aviso some', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ email_confirmed: false, publish_refusal: 'Confirme seu e-mail para anunciar' }))
  server.use(
    http.post('*/api/auth/confirm-email', () => new HttpResponse(null, { status: 204 })),
    http.get('*/api/me', () => HttpResponse.json(makeMe({ email_confirmed: true }))),
  )
  renderPage()

  expect(await screen.findByText('E-mail confirmado')).toBeInTheDocument()
  expect(useAuthStore.getState().user?.email_confirmed).toBe(true)
  expect(screen.queryByRole('button', { name: 'Reenviar e-mail' })).not.toBeInTheDocument()
})

test('visitante confirma sem consultar o perfil', async () => {
  server.use(http.post('*/api/auth/confirm-email', () => new HttpResponse(null, { status: 204 }))) // sem /me: seria erro
  renderPage()
  expect(await screen.findByText('E-mail confirmado')).toBeInTheDocument()
})

test('no StrictMode o token (uso único) é enviado uma só vez', async () => {
  let calls = 0
  server.use(http.post('*/api/auth/confirm-email', () => { calls++; return new HttpResponse(null, { status: 204 }) }))
  render(
    <StrictMode>
      <MemoryRouter initialEntries={[route]}>
        <Routes><Route path="/confirm-email" element={<ConfirmEmailPage />} /></Routes>
      </MemoryRouter>
    </StrictMode>,
  )

  expect(await screen.findByText('E-mail confirmado')).toBeInTheDocument()
  expect(calls).toBe(1)
})
