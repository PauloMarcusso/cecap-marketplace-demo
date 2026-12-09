import { screen } from '@testing-library/react'
import RequireAuth from '../RequireAuth'
import { renderAt } from '../../test/render'
import { useAuthStore } from '../../store/authStore'
import { makeMe } from '../../test/fixtures'

test('visitante é mandado para o login com next', () => {
  renderAt(<RequireAuth><p>privado</p></RequireAuth>, { route: '/my-listings', path: '/my-listings' })
  expect(screen.getByText('outra página: /login?next=%2Fmy-listings')).toBeInTheDocument()
})

test('usuário comum não entra em rota de admin', () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe())
  renderAt(<RequireAuth admin><p>admin</p></RequireAuth>, { route: '/admin', path: '/admin' })
  expect(screen.queryByText('admin')).not.toBeInTheDocument()
})

test('usuário logado vê o conteúdo', () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe())
  renderAt(<RequireAuth><p>privado</p></RequireAuth>, { route: '/x', path: '/x' })
  expect(screen.getByText('privado')).toBeInTheDocument()
})

test('o next guarda a query string', () => {
  renderAt(<RequireAuth><p>privado</p></RequireAuth>, { route: '/my-listings?a=1', path: '/my-listings' })
  expect(screen.getByText('outra página: /login?next=%2Fmy-listings%3Fa%3D1')).toBeInTheDocument()
})

test('o next guarda o hash', () => {
  renderAt(<RequireAuth><p>privado</p></RequireAuth>, { route: '/my-listings?a=1#topo', path: '/my-listings' })
  expect(screen.getByText('outra página: /login?next=%2Fmy-listings%3Fa%3D1%23topo')).toBeInTheDocument()
})
