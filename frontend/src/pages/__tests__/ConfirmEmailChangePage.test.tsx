import { screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import ConfirmEmailChangePage from '../ConfirmEmailChangePage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeMe } from '../../test/fixtures'
import { useAuthStore } from '../../store/authStore'

const renderPage = (route = '/confirm-email-change?token=abc123') =>
  renderAt(<ConfirmEmailChangePage />, { route, path: '/confirm-email-change' })

test('link válido conclui a troca, envia o token e recarrega o perfil de quem está logado', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe())
  let body: unknown
  server.use(
    http.post('*/api/auth/confirm-email-change', async ({ request }) => { body = await request.json(); return new HttpResponse(null, { status: 204 }) }),
    http.get('*/api/me', () => HttpResponse.json(makeMe({ email: 'novo@example.com' }))),
  )
  renderPage()

  expect(await screen.findByRole('status')).toHaveTextContent('E-mail alterado')
  expect(body).toEqual({ token: 'abc123' })
  await vi.waitFor(() => expect(useAuthStore.getState().user?.email).toBe('novo@example.com'))
})

test('link inválido, vencido ou usado mostra o erro da API', async () => {
  const message = 'link de troca inválido, expirado ou já usado; peça de novo'
  server.use(http.post('*/api/auth/confirm-email-change', () => HttpResponse.json({ error: message }, { status: 400 })))
  renderPage()

  expect(await screen.findByRole('alert')).toHaveTextContent(message)
  expect(screen.queryByText(/E-mail alterado/)).not.toBeInTheDocument()
})

test('e-mail que passou a ser de outra conta (409) mostra a mensagem da API', async () => {
  server.use(http.post('*/api/auth/confirm-email-change', () =>
    HttpResponse.json({ error: 'Este e-mail já está em uso', field: 'email' }, { status: 409 })))
  renderPage()

  expect(await screen.findByRole('alert')).toHaveTextContent('Este e-mail já está em uso')
})

test('sem token no link, avisa sem chamar a API', async () => {
  renderPage('/confirm-email-change')

  expect(await screen.findByRole('alert')).toHaveTextContent('Link de troca de e-mail inválido')
})
