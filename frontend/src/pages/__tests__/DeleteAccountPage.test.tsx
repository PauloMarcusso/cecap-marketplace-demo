import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import DeleteAccountPage from '../DeleteAccountPage'
import LoginPage from '../LoginPage'
import { server } from '../../test/server'
import { makeMe } from '../../test/fixtures'
import { useAuthStore } from '../../store/authStore'

function renderPage(state?: { email: string }) {
  render(
    <MemoryRouter initialEntries={[{ pathname: '/apagar-conta', state }]}>
      <Routes>
        <Route path="/apagar-conta" element={<DeleteAccountPage />} />
        <Route path="/login" element={<LoginPage />} />
      </Routes>
    </MemoryRouter>,
  )
}

test('traz o e-mail do login, apaga a conta e avisa na tela de login', async () => {
  let body: unknown
  server.use(http.post('*/api/auth/delete-account', async ({ request }) => {
    body = await request.json()
    return new HttpResponse(null, { status: 204 })
  }))
  renderPage({ email: 'ana@example.com' })

  expect(screen.getByLabelText('E-mail')).toHaveValue('ana@example.com')
  await userEvent.type(screen.getByLabelText('Sua senha'), 'senha123')
  await userEvent.type(screen.getByLabelText('Digite APAGAR para confirmar'), 'APAGAR')
  await userEvent.click(screen.getByRole('button', { name: 'Apagar minha conta' }))

  expect(await screen.findByRole('heading', { name: 'Entrar' })).toBeInTheDocument()
  expect(screen.getByRole('status')).toHaveTextContent('Sua conta foi apagada.')
  expect(body).toEqual({ email: 'ana@example.com', password: 'senha123', confirmation: 'APAGAR' })
})

test('senha errada (401) mostra a recusa e fica na página', async () => {
  server.use(http.post('*/api/auth/delete-account', () =>
    HttpResponse.json({ error: 'e-mail ou senha incorretos' }, { status: 401 })))
  renderPage()

  await userEvent.type(screen.getByLabelText('E-mail'), 'ana@example.com')
  await userEvent.type(screen.getByLabelText('Sua senha'), 'errada')
  await userEvent.type(screen.getByLabelText('Digite APAGAR para confirmar'), 'APAGAR')
  await userEvent.click(screen.getByRole('button', { name: 'Apagar minha conta' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('e-mail ou senha incorretos')
  expect(screen.queryByRole('heading', { name: 'Entrar' })).not.toBeInTheDocument()
})

test('apagar outra conta não encerra a sessão de quem está logado', async () => {
  server.use(http.post('*/api/auth/delete-account', () => new HttpResponse(null, { status: 204 })))
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ email: 'bia@example.com' }))
  renderPage({ email: 'velha@example.com' })

  await userEvent.type(screen.getByLabelText('Sua senha'), 'senha123')
  await userEvent.type(screen.getByLabelText('Digite APAGAR para confirmar'), 'APAGAR')
  await userEvent.click(screen.getByRole('button', { name: 'Apagar minha conta' }))

  expect(await screen.findByRole('status')).toHaveTextContent('Sua conta foi apagada.')
  expect(useAuthStore.getState().tokens).not.toBeNull()
  expect(useAuthStore.getState().user?.email).toBe('bia@example.com')
})

test('apagar a conta da própria sessão encerra a sessão', async () => {
  server.use(http.post('*/api/auth/delete-account', () => new HttpResponse(null, { status: 204 })))
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ email: 'bia@example.com' }))
  renderPage({ email: ' Bia@Example.com ' })

  await userEvent.type(screen.getByLabelText('Sua senha'), 'senha123')
  await userEvent.type(screen.getByLabelText('Digite APAGAR para confirmar'), 'APAGAR')
  await userEvent.click(screen.getByRole('button', { name: 'Apagar minha conta' }))

  expect(await screen.findByRole('status')).toHaveTextContent('Sua conta foi apagada.')
  expect(useAuthStore.getState().tokens).toBeNull()
})

test('a página pública tem o link Esqueci minha senha, que leva à recuperação', async () => {
  render(
    <MemoryRouter initialEntries={['/apagar-conta']}>
      <Routes>
        <Route path="/apagar-conta" element={<DeleteAccountPage />} />
        <Route path="/forgot-password" element={<p>página de recuperação</p>} />
      </Routes>
    </MemoryRouter>,
  )
  await userEvent.click(screen.getByRole('link', { name: 'Esqueci minha senha' }))
  expect(screen.getByText('página de recuperação')).toBeInTheDocument()
})
