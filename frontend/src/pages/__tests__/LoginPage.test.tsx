import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import LoginPage from '../LoginPage'
import RequireAuth from '../../components/RequireAuth'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeMe } from '../../test/fixtures'
import { useAuthStore } from '../../store/authStore'

async function fillAndSubmit() {
  await userEvent.type(screen.getByLabelText('E-mail'), 'ana@example.com')
  await userEvent.type(screen.getByLabelText('Senha'), 'senha123')
  await userEvent.click(screen.getByRole('button', { name: 'Entrar' }))
}

test('mostra erro com credenciais inválidas', async () => {
  server.use(http.post('*/api/auth/login', () =>
    HttpResponse.json({ error: 'e-mail ou senha incorretos' }, { status: 401 })))
  renderAt(<LoginPage />, { route: '/login', path: '/login' })

  await fillAndSubmit()

  expect(await screen.findByText('e-mail ou senha incorretos')).toBeInTheDocument()
})

test('login bem-sucedido grava a sessão e volta para o next', async () => {
  server.use(
    http.post('*/api/auth/login', () => HttpResponse.json({ access_token: 'a', refresh_token: 'r' })),
    http.get('*/api/me', () => HttpResponse.json(makeMe())),
  )
  renderAt(<LoginPage />, { route: '/login?next=%2Fmy-listings', path: '/login' })

  await fillAndSubmit()

  expect(await screen.findByText('outra página: /my-listings')).toBeInTheDocument()
  expect(useAuthStore.getState().user?.email).toBe('ana@example.com')
})

test('se /me falha após o login, desfaz a sessão e mostra erro', async () => {
  server.use(
    http.post('*/api/auth/login', () => HttpResponse.json({ access_token: 'a', refresh_token: 'r' })),
    http.get('*/api/me', () => new HttpResponse(null, { status: 500 })),
  )
  renderAt(<LoginPage />, { route: '/login', path: '/login' })

  await fillAndSubmit()

  expect(await screen.findByText('Não foi possível entrar. Tente novamente.')).toBeInTheDocument()
  expect(useAuthStore.getState().tokens).toBeNull()
  expect(useAuthStore.getState().user).toBeNull()
})

test('tem o link "Esqueci minha senha"', () => {
  renderAt(<LoginPage />, { route: '/login', path: '/login' })
  expect(screen.getByRole('link', { name: 'Esqueci minha senha' })).toHaveAttribute('href', '/forgot-password')
})

test('mostra o aviso vindo de outra tela e o tira do histórico, mantendo o ?next=', async () => {
  function Probe() {
    const { state, search } = useLocation()
    return <pre data-testid="location">{JSON.stringify({ state, search })}</pre>
  }
  render(
    <MemoryRouter initialEntries={[{ pathname: '/login', search: '?next=/anunciar', state: { notice: 'Senha alterada. Entre com a nova senha' } }]}>
      <Routes>
        <Route path="/login" element={<><LoginPage /><Probe /></>} />
      </Routes>
    </MemoryRouter>,
  )

  expect(await screen.findByRole('status')).toHaveTextContent('Senha alterada. Entre com a nova senha')
  expect(JSON.parse(screen.getByTestId('location').textContent ?? '')).toEqual({ state: null, search: '?next=/anunciar' })
})

test('mostra a mensagem do 429 de muitas tentativas', async () => {
  server.use(http.post('*/api/auth/login', () =>
    HttpResponse.json({ error: 'Muitas tentativas. Tente de novo em 5 minutos.' }, { status: 429 })))
  renderAt(<LoginPage />, { route: '/login', path: '/login' })

  await fillAndSubmit()

  expect(await screen.findByRole('alert')).toHaveTextContent('Muitas tentativas. Tente de novo em 5 minutos.')
})

test('conta suspensa: mostra a mensagem do servidor no login', async () => {
  const msg = 'Conta suspensa. Fale com o suporte pelo e-mail suporte@example.com'
  server.use(http.post('*/api/auth/login', () => HttpResponse.json({ error: msg, code: 'account_suspended' }, { status: 403 })))
  renderAt(<LoginPage />, { route: '/login', path: '/login' })

  await fillAndSubmit()

  expect(await screen.findByRole('alert')).toHaveTextContent(msg)
  expect(useAuthStore.getState().tokens).toBeNull()
  expect(screen.getByRole('link', { name: 'Apagar minha conta' })).toHaveAttribute('href', '/apagar-conta')
})

test('sem conta suspensa não oferece apagar a conta', async () => {
  server.use(http.post('*/api/auth/login', () =>
    HttpResponse.json({ error: 'e-mail ou senha incorretos' }, { status: 401 })))
  renderAt(<LoginPage />, { route: '/login', path: '/login' })

  await fillAndSubmit()

  await screen.findByRole('alert')
  expect(screen.queryByRole('link', { name: 'Apagar minha conta' })).not.toBeInTheDocument()
})

test('sessão encerrada por suspensão: mostra o aviso uma vez e o tira do armazenamento', async () => {
  const msg = 'Conta suspensa. Fale com o suporte pelo e-mail suporte@example.com'
  useAuthStore.setState({ sessionNotice: msg })
  const { unmount } = renderAt(<LoginPage />, { route: '/login', path: '/login' })

  expect(screen.getByRole('alert')).toHaveTextContent(msg)
  await vi.waitFor(() => expect(useAuthStore.getState().sessionNotice).toBeNull())
  unmount()

  renderAt(<LoginPage />, { route: '/login', path: '/login' })
  expect(screen.queryByRole('alert')).not.toBeInTheDocument()
})

test.each([
  ['//evil.com', '%2F%2Fevil.com'],
  ['/\\t/evil.com', '%2F%09%2Fevil.com'],
])('next malicioso (%s) depois do login vai para a home, não para fora', async (_nome, next) => {
  server.use(
    http.post('*/api/auth/login', () => HttpResponse.json({ access_token: 'a', refresh_token: 'r' })),
    http.get('*/api/me', () => HttpResponse.json(makeMe())),
  )
  renderAt(<LoginPage />, { route: `/login?next=${next}`, path: '/login' })

  await fillAndSubmit()

  expect(await screen.findByText('outra página: /')).toBeInTheDocument()
})

test('visitante em /listings/new cai no login, entra e volta para /listings/new', async () => {
  server.use(
    http.post('*/api/auth/login', () => HttpResponse.json({ access_token: 'a', refresh_token: 'r' })),
    http.get('*/api/me', () => HttpResponse.json(makeMe())),
  )
  render(
    <MemoryRouter initialEntries={['/listings/new']}>
      <Routes>
        <Route path="/listings/new" element={<RequireAuth><p>formulário de anúncio</p></RequireAuth>} />
        <Route path="/login" element={<LoginPage />} />
      </Routes>
    </MemoryRouter>,
  )

  await fillAndSubmit()

  expect(await screen.findByText('formulário de anúncio')).toBeInTheDocument()
})

test('explica por que o CEP é pedido e o que a conta libera', () => {
  renderAt(<LoginPage />, { route: '/login', path: '/login' })

  expect(screen.getByRole('complementary', { name: 'Sobre a conta' })).toHaveTextContent('O que a conta libera')
  expect(screen.getByText(/Pedimos o CEP para descobrir o seu bairro/)).toBeInTheDocument()
})
