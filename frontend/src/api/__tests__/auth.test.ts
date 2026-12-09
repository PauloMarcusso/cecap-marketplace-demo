import { http, HttpResponse } from 'msw'
import { refreshMe } from '../auth'
import { useAuthStore } from '../../store/authStore'
import { server } from '../../test/server'
import { makeMe } from '../../test/fixtures'

// Um GET /me que saiu antes de outra gravação do usuário (o PATCH de Minha conta) e volta
// depois dela não pode pôr o perfil antigo de volta.
test('refreshMe não sobrescreve um usuário gravado enquanto o /me estava no ar', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ name: 'Ana' }))
  let responder: (() => void) | null = null
  server.use(http.get('*/api/me', () => new Promise<Response>(resolve => {
    responder = () => resolve(HttpResponse.json(makeMe({ name: 'Ana' })))
  })))

  const pending = refreshMe()
  await vi.waitFor(() => expect(responder).not.toBeNull())
  useAuthStore.getState().setUser(makeMe({ name: 'Ana Salva' })) // o PATCH respondeu antes
  responder!()

  expect((await pending)?.name).toBe('Ana Salva')
  expect(useAuthStore.getState().user?.name).toBe('Ana Salva')
})
