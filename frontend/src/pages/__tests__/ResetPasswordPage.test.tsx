import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import ResetPasswordPage from '../ResetPasswordPage'
import LoginPage from '../LoginPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeMe } from '../../test/fixtures'
import { useAuthStore } from '../../store/authStore'

const renderPage = (route = '/reset-password?token=abc123') =>
  renderAt(<ResetPasswordPage />, { route, path: '/reset-password' })

async function submit(password: string, confirm = password) {
  await userEvent.type(screen.getByLabelText('Nova senha'), password)
  if (confirm) await userEvent.type(screen.getByLabelText('Confirmar senha'), confirm)
  await userEvent.click(screen.getByRole('button', { name: 'Alterar senha' }))
}

test('troca a senha com o token, encerra a sessão antiga e leva ao login com a mensagem', async () => {
  useAuthStore.setState({ tokens: { access_token: 'velho', refresh_token: 'velho' }, user: makeMe() })
  let body: unknown
  server.use(http.post('*/api/auth/reset-password', async ({ request }) => {
    body = await request.json()
    return new HttpResponse(null, { status: 204 })
  }))
  render(
    <MemoryRouter initialEntries={['/reset-password?token=abc123']}>
      <Routes>
        <Route path="/reset-password" element={<ResetPasswordPage />} />
        <Route path="/login" element={<LoginPage />} />
      </Routes>
    </MemoryRouter>,
  )

  await submit('novasenha123')

  expect(await screen.findByRole('status')).toHaveTextContent('Senha alterada. Entre com a nova senha')
  expect(body).toEqual({ token: 'abc123', password: 'novasenha123' })
  expect(screen.getByRole('heading', { name: 'Entrar' })).toBeInTheDocument()
  expect(useAuthStore.getState().tokens).toBeNull()
  expect(useAuthStore.getState().user).toBeNull()
})

test('link inválido mostra o erro da API e o caminho para pedir outro', async () => {
  const message = 'link de redefinição de senha inválido, expirado ou já usado; peça um novo'
  server.use(http.post('*/api/auth/reset-password', () => HttpResponse.json({ error: message }, { status: 400 })))
  renderPage()

  await submit('novasenha123')

  expect(await screen.findByRole('alert')).toHaveTextContent(message)
  expect(screen.getByRole('link', { name: 'Pedir um novo link' })).toHaveAttribute('href', '/forgot-password')
})

test('erro de senha da API é mostrado', async () => {
  server.use(http.post('*/api/auth/reset-password', () =>
    HttpResponse.json({ error: 'a senha pode ter no máximo 72 caracteres', field: 'password' }, { status: 400 })))
  renderPage()

  await submit('novasenha123')

  expect(await screen.findByRole('alert')).toHaveTextContent('a senha pode ter no máximo 72 caracteres')
  expect(screen.getByLabelText('Nova senha')).toHaveAccessibleDescription(/a senha pode ter no máximo 72 caracteres/)
  expect(screen.getByLabelText('Nova senha')).toHaveAttribute('aria-invalid', 'true')
})

test('sem token na URL mostra erro sem formulário', () => {
  renderPage('/reset-password')

  expect(screen.getByRole('alert')).toHaveTextContent('Link de redefinição inválido')
  expect(screen.queryByLabelText('Nova senha')).not.toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Pedir um novo link' })).toHaveAttribute('href', '/forgot-password')
})

test.each([[7, false], [8, true], [72, true], [73, false]])('senha de %i caracteres: envia = %s', async (n, sends) => {
  let body: unknown
  server.use(http.post('*/api/auth/reset-password', async ({ request }) => {
    body = await request.json()
    return new HttpResponse(null, { status: 204 })
  }))
  renderPage()
  await submit('a'.repeat(n))
  if (sends) {
    await vi.waitFor(() => expect(body).toEqual({ token: 'abc123', password: 'a'.repeat(n) }))
  } else {
    expect(screen.getByLabelText('Nova senha')).toHaveAttribute('aria-invalid', 'true')
    expect(body).toBeUndefined()
  }
})

test('72 caracteres com acento (73 bytes) são recusados na tela', async () => {
  renderPage()
  await submit('a'.repeat(71) + 'ç')
  expect(screen.getByLabelText('Nova senha')).toHaveAccessibleDescription(/no máximo 72 caracteres/)
})

test('orientação sem erro antes da interação; confirmação diferente impede o envio', async () => {
  let called = false
  server.use(http.post('*/api/auth/reset-password', () => { called = true; return new HttpResponse(null, { status: 204 }) }))
  renderPage()
  expect(screen.getByLabelText('Nova senha')).toHaveAccessibleDescription(/Pelo menos 8 caracteres/)
  expect(screen.getByLabelText('Nova senha')).not.toHaveAttribute('aria-invalid')
  expect(screen.getByLabelText('Confirmar senha')).not.toHaveAttribute('aria-invalid')
  await submit('novasenha123', 'novasenha124')
  expect(screen.getByLabelText('Confirmar senha')).toHaveAccessibleDescription('As senhas não são iguais')
  expect(called).toBe(false)
})

test('o alerta antigo da API some quando o envio seguinte falha na validação local', async () => {
  server.use(http.post('*/api/auth/reset-password', () => HttpResponse.json({ error: 'link expirado', }, { status: 400 })))
  renderPage()
  await submit('novasenha123')
  expect(await screen.findByRole('alert')).toHaveTextContent('link expirado')

  await userEvent.clear(screen.getByLabelText('Nova senha'))
  await userEvent.type(screen.getByLabelText('Nova senha'), '123')
  await userEvent.click(screen.getByRole('button', { name: 'Alterar senha' }))

  expect(screen.queryByText('link expirado')).toBeNull()
})

test('senha curta: o foco vai ao campo da nova senha; confirmação diferente: ao da confirmação', async () => {
  renderPage()

  await submit('curta')
  expect(screen.getByLabelText('Nova senha')).toHaveFocus()

  await userEvent.clear(screen.getByLabelText('Nova senha'))
  await userEvent.clear(screen.getByLabelText('Confirmar senha'))
  await submit('novasenha123', 'outrasenha123')
  expect(screen.getByLabelText('Confirmar senha')).toHaveFocus()
})
