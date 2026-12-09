import { http, HttpResponse } from 'msw'
import { apiClient } from '../client'
import { useAuthStore } from '../../store/authStore'
import { server } from '../../test/server'
import { makeJwt, makeMe } from '../../test/fixtures'

test('renova o token após 401 e repete a requisição', async () => {
  useAuthStore.getState().setSession({ access_token: 'velho', refresh_token: 'r1' }, makeMe())
  let refreshCalls = 0
  server.use(
    http.get('*/api/me', ({ request }) =>
      request.headers.get('Authorization') === 'Bearer novo'
        ? HttpResponse.json(makeMe({ name: 'Renovado' }))
        : new HttpResponse(null, { status: 401 })),
    http.post('*/api/auth/refresh', () => {
      refreshCalls++
      return HttpResponse.json({ access_token: 'novo', refresh_token: 'r2' })
    }),
  )

  const [a, b] = await Promise.all([apiClient.get('/me'), apiClient.get('/me')])

  expect(a.data.name).toBe('Renovado')
  expect(b.data.name).toBe('Renovado')
  expect(refreshCalls).toBe(1)
  expect(useAuthStore.getState().tokens?.refresh_token).toBe('r2')
})

test('faz logout quando o refresh falha', async () => {
  useAuthStore.getState().setSession({ access_token: 'velho', refresh_token: 'expirado' }, makeMe())
  server.use(
    http.get('*/api/me', () => new HttpResponse(null, { status: 401 })),
    http.post('*/api/auth/refresh', () => new HttpResponse(null, { status: 401 })),
  )

  await expect(apiClient.get('/me')).rejects.toThrow()
  expect(useAuthStore.getState().tokens).toBeNull()
})

test('401 no login não tenta refresh', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r1' }, makeMe())
  let refreshCalls = 0
  server.use(
    http.post('*/api/auth/login', () => HttpResponse.json({ error: 'e-mail ou senha incorretos' }, { status: 401 })),
    http.post('*/api/auth/refresh', () => {
      refreshCalls++
      return HttpResponse.json({ access_token: 'novo', refresh_token: 'r2' })
    }),
  )

  await expect(apiClient.post('/auth/login', {})).rejects.toThrow()

  expect(refreshCalls).toBe(0)
  expect(useAuthStore.getState().tokens?.refresh_token).toBe('r1')
})

test('token expirado: renova antes de enviar e usa o novo token', async () => {
  const novo = makeJwt(900)
  useAuthStore.getState().setSession({ access_token: makeJwt(-60), refresh_token: 'r1' }, makeMe())
  let refreshCalls = 0
  server.use(
    http.get('*/api/me', ({ request }) =>
      request.headers.get('Authorization') === `Bearer ${novo}`
        ? HttpResponse.json(makeMe({ name: 'Renovado' }))
        : new HttpResponse(null, { status: 500 })),
    http.post('*/api/auth/refresh', () => {
      refreshCalls++
      return HttpResponse.json({ access_token: novo, refresh_token: 'r2' })
    }),
  )

  const [a, b] = await Promise.all([apiClient.get('/me'), apiClient.get('/me')])

  expect(a.data.name).toBe('Renovado')
  expect(b.data.name).toBe('Renovado')
  expect(refreshCalls).toBe(1)
})

test('token expirado e refresh falhando: envia sem Authorization e faz logout', async () => {
  useAuthStore.getState().setSession({ access_token: makeJwt(-60), refresh_token: 'ruim' }, makeMe())
  let authHeader: string | null = 'não chamou'
  server.use(
    http.post('*/api/auth/refresh', () => new HttpResponse(null, { status: 401 })),
    http.get('*/api/listings', ({ request }) => {
      authHeader = request.headers.get('Authorization')
      return HttpResponse.json({ items: [] })
    }),
  )

  const res = await apiClient.get('/listings')

  expect(res.status).toBe(200)
  expect(authHeader).toBeNull()
  expect(useAuthStore.getState().tokens).toBeNull()
})

test.each([
  ['erro 503', () => new HttpResponse(null, { status: 503 })],
  ['falha de rede', () => HttpResponse.error()],
])('token expirado e refresh com %s: envia sem Authorization e mantém a sessão', async (_, refreshReply) => {
  const tokens = { access_token: makeJwt(-60), refresh_token: 'r1' }
  useAuthStore.getState().setSession(tokens, makeMe())
  let authHeader: string | null = 'não chamou'
  server.use(
    http.post('*/api/auth/refresh', refreshReply),
    http.get('*/api/listings', ({ request }) => {
      authHeader = request.headers.get('Authorization')
      return HttpResponse.json({ items: [] })
    }),
  )

  const res = await apiClient.get('/listings')

  expect(res.status).toBe(200)
  expect(authHeader).toBeNull()
  expect(useAuthStore.getState().tokens).toEqual(tokens)
})

test('refresh com 400 após token expirado faz logout', async () => {
  useAuthStore.getState().setSession({ access_token: makeJwt(-60), refresh_token: 'r1' }, makeMe())
  server.use(
    http.post('*/api/auth/refresh', () => new HttpResponse(null, { status: 400 })),
    http.get('*/api/listings', () => HttpResponse.json({ items: [] })),
  )

  await apiClient.get('/listings')

  expect(useAuthStore.getState().tokens).toBeNull()
})

test('401 e refresh com erro 500: rejeita mas mantém a sessão', async () => {
  const tokens = { access_token: 'velho', refresh_token: 'r1' }
  useAuthStore.getState().setSession(tokens, makeMe())
  server.use(
    http.get('*/api/me', () => new HttpResponse(null, { status: 401 })),
    http.post('*/api/auth/refresh', () => new HttpResponse(null, { status: 500 })),
  )

  await expect(apiClient.get('/me')).rejects.toThrow()
  expect(useAuthStore.getState().tokens).toEqual(tokens)
})

// Troca de senha no meio de uma renovação: o refresh leva o token antigo, que a API passa a
// recusar. O resultado dele não pode deslogar nem sobrescrever os tokens novos.
test('refresh recusado depois de os tokens mudarem nesta aba: mantém os tokens novos', async () => {
  useAuthStore.getState().setSession({ access_token: 'velho', refresh_token: 'r1' }, makeMe())
  server.use(
    http.get('*/api/me', ({ request }) =>
      request.headers.get('Authorization') === 'Bearer trocado'
        ? HttpResponse.json(makeMe({ name: 'Depois da troca' }))
        : new HttpResponse(null, { status: 401 })),
    http.post('*/api/auth/refresh', () => {
      // a troca de senha respondeu enquanto este refresh estava no ar
      useAuthStore.getState().setTokens({ access_token: 'trocado', refresh_token: 'r-trocado' })
      return new HttpResponse(null, { status: 401 })
    }),
  )

  const res = await apiClient.get('/me')

  expect(res.data.name).toBe('Depois da troca')
  expect(useAuthStore.getState().tokens).toEqual({ access_token: 'trocado', refresh_token: 'r-trocado' })
})

test('refresh aceito depois de os tokens mudarem nesta aba: não sobrescreve os tokens novos', async () => {
  useAuthStore.getState().setSession({ access_token: 'velho', refresh_token: 'r1' }, makeMe())
  server.use(
    http.get('*/api/me', ({ request }) =>
      request.headers.get('Authorization') === 'Bearer trocado'
        ? HttpResponse.json(makeMe())
        : new HttpResponse(null, { status: 401 })),
    http.post('*/api/auth/refresh', () => {
      useAuthStore.getState().setTokens({ access_token: 'trocado', refresh_token: 'r-trocado' })
      return HttpResponse.json({ access_token: 'do-refresh-antigo', refresh_token: 'r-antigo-2' })
    }),
  )

  await apiClient.get('/me')

  expect(useAuthStore.getState().tokens).toEqual({ access_token: 'trocado', refresh_token: 'r-trocado' })
})

// Outra aba trocou a senha (ou renovou) e gravou os tokens novos no localStorage; esta aba
// ainda tem os antigos na memória. A recusa do refresh antigo não pode deslogar as duas.
test('refresh recusado com tokens novos de outra aba no armazenamento: adota os novos', async () => {
  useAuthStore.getState().setSession({ access_token: 'velho', refresh_token: 'r1' }, makeMe())
  const outraAba = { access_token: 'outra-aba', refresh_token: 'r-outra-aba' }
  localStorage.setItem('cecap-auth', JSON.stringify({ state: { tokens: outraAba, user: makeMe() }, version: 0 }))
  server.use(
    http.get('*/api/me', ({ request }) =>
      request.headers.get('Authorization') === 'Bearer outra-aba'
        ? HttpResponse.json(makeMe({ name: 'Sessão da outra aba' }))
        : new HttpResponse(null, { status: 401 })),
    http.post('*/api/auth/refresh', () => new HttpResponse(null, { status: 401 })),
  )

  const res = await apiClient.get('/me')

  expect(res.data.name).toBe('Sessão da outra aba')
  expect(useAuthStore.getState().tokens).toEqual(outraAba)
})

test('sair da conta com um refresh no ar: o refresh aceito não grava tokens de novo', async () => {
  useAuthStore.getState().setSession({ access_token: 'velho', refresh_token: 'r1' }, makeMe())
  server.use(
    http.get('*/api/me', () => new HttpResponse(null, { status: 401 })),
    http.post('*/api/auth/refresh', () => {
      useAuthStore.getState().logout() // a pessoa saiu enquanto a renovação estava no ar
      return HttpResponse.json({ access_token: 'novo', refresh_token: 'r2' })
    }),
  )

  await expect(apiClient.get('/me')).rejects.toThrow()
  expect(useAuthStore.getState().tokens).toBeNull()
})

test('tokens de outra aba com o access vencido: renova com o refresh deles antes de repetir', async () => {
  useAuthStore.getState().setSession({ access_token: 'velho', refresh_token: 'r1' }, makeMe())
  const outraAba = { access_token: makeJwt(-60), refresh_token: 'r-outra-aba' }
  localStorage.setItem('cecap-auth', JSON.stringify({ state: { tokens: outraAba, user: makeMe() }, version: 0 }))
  const usados: string[] = []
  server.use(
    http.get('*/api/me', ({ request }) =>
      request.headers.get('Authorization') === 'Bearer renovado'
        ? HttpResponse.json(makeMe({ name: 'Renovado com a outra aba' }))
        : new HttpResponse(null, { status: 401 })),
    http.post('*/api/auth/refresh', async ({ request }) => {
      const { refresh_token } = await request.json() as { refresh_token: string }
      usados.push(refresh_token)
      return refresh_token === 'r-outra-aba'
        ? HttpResponse.json({ access_token: 'renovado', refresh_token: 'r-renovado' })
        : new HttpResponse(null, { status: 401 })
    }),
  )

  const res = await apiClient.get('/me')

  expect(res.data.name).toBe('Renovado com a outra aba')
  expect(usados).toEqual(['r1', 'r-outra-aba'])
  expect(useAuthStore.getState().tokens).toEqual({ access_token: 'renovado', refresh_token: 'r-renovado' })
})

const SUSPENDED = 'Conta suspensa. Fale com o suporte pelo e-mail suporte@example.com'

test('403 de conta suspensa numa requisição autenticada encerra a sessão e guarda o aviso', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r1' }, makeMe())
  server.use(http.get('*/api/me', () => HttpResponse.json({ error: SUSPENDED, code: 'account_suspended' }, { status: 403 })))

  await expect(apiClient.get('/me')).rejects.toThrow()

  expect(useAuthStore.getState().tokens).toBeNull()
  expect(useAuthStore.getState().user).toBeNull()
  expect(useAuthStore.getState().sessionNotice).toBe(SUSPENDED)
})

test('403 de conta suspensa em /auth/resend-confirmation (rota autenticada) encerra a sessão com aviso', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r1' }, makeMe())
  server.use(http.post('*/api/auth/resend-confirmation', () => HttpResponse.json({ error: SUSPENDED, code: 'account_suspended' }, { status: 403 })))

  await expect(apiClient.post('/auth/resend-confirmation')).rejects.toThrow()

  expect(useAuthStore.getState().tokens).toBeNull()
  expect(useAuthStore.getState().sessionNotice).toBe(SUSPENDED)
})

test('403 de conta suspensa no /auth/login não encerra a sessão aberta: a tela de login mostra a recusa', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r1' }, makeMe())
  server.use(http.post('*/api/auth/login', () => HttpResponse.json({ error: SUSPENDED, code: 'account_suspended' }, { status: 403 })))

  await expect(apiClient.post('/auth/login', {})).rejects.toThrow()

  expect(useAuthStore.getState().tokens?.refresh_token).toBe('r1')
  expect(useAuthStore.getState().sessionNotice).toBeNull()
})

test('refresh recusado por conta suspensa encerra a sessão, guarda o aviso e não tenta de novo', async () => {
  useAuthStore.getState().setSession({ access_token: 'velho', refresh_token: 'r1' }, makeMe())
  let refreshCalls = 0
  server.use(
    http.get('*/api/me', () => new HttpResponse(null, { status: 401 })),
    http.post('*/api/auth/refresh', () => {
      refreshCalls++
      return HttpResponse.json({ error: SUSPENDED, code: 'account_suspended' }, { status: 403 })
    }),
  )

  await expect(apiClient.get('/me')).rejects.toThrow()
  await expect(apiClient.get('/me')).rejects.toThrow()

  expect(refreshCalls).toBe(1)
  expect(useAuthStore.getState().tokens).toBeNull()
  expect(useAuthStore.getState().sessionNotice).toBe(SUSPENDED)
})

test('token expirado e refresh recusado por conta suspensa: envia sem token e encerra a sessão', async () => {
  useAuthStore.getState().setSession({ access_token: makeJwt(-60), refresh_token: 'r1' }, makeMe())
  let auth: string | null = 'não chamou'
  server.use(
    http.post('*/api/auth/refresh', () => HttpResponse.json({ error: SUSPENDED, code: 'account_suspended' }, { status: 403 })),
    http.get('*/api/listings', ({ request }) => {
      auth = request.headers.get('Authorization')
      return HttpResponse.json({ items: [], has_more: false, page_size: 20 })
    }),
  )

  await apiClient.get('/listings')

  expect(auth).toBeNull()
  expect(useAuthStore.getState().tokens).toBeNull()
  expect(useAuthStore.getState().sessionNotice).toBe(SUSPENDED)
})

test('403 com texto diferente e code account_suspended encerra a sessão com aviso', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r1' }, makeMe())
  server.use(http.get('*/api/me', () =>
    HttpResponse.json({ error: 'Outro texto qualquer', code: 'account_suspended' }, { status: 403 })))

  await expect(apiClient.get('/me')).rejects.toThrow()

  expect(useAuthStore.getState().tokens).toBeNull()
  expect(useAuthStore.getState().sessionNotice).toBe('Outro texto qualquer')
})

test('403 com texto "Conta suspensa" e sem code não encerra a sessão', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r1' }, makeMe())
  server.use(http.get('*/api/me', () => HttpResponse.json({ error: SUSPENDED }, { status: 403 })))

  await expect(apiClient.get('/me')).rejects.toThrow()

  expect(useAuthStore.getState().tokens?.access_token).toBe('a')
  expect(useAuthStore.getState().sessionNotice).toBeNull()
})

test('o aviso de sessão encerrada não vai para o localStorage; logout() e setSession', () => {
  const st = useAuthStore.getState()
  st.setSession({ access_token: 'a', refresh_token: 'r' }, makeMe())
  st.logoutWithNotice(SUSPENDED)

  expect(localStorage.getItem('cecap-auth') ?? '').not.toContain('sessionNotice')
  expect(localStorage.getItem('cecap-auth') ?? '').not.toContain('Conta suspensa')
  useAuthStore.getState().logout()
  expect(useAuthStore.getState().sessionNotice).toBe(SUSPENDED)
  useAuthStore.getState().setSession({ access_token: 'b', refresh_token: 'r' }, makeMe())
  expect(useAuthStore.getState().sessionNotice).toBeNull()
})

test('reidratar um cecap-auth antigo com sessionNotice ignora o aviso e mantém user e tokens', async () => {
  const tokens = { access_token: 'a', refresh_token: 'r' }
  localStorage.setItem('cecap-auth', JSON.stringify({
    state: { tokens, user: makeMe(), sessionNotice: SUSPENDED }, version: 0,
  }))

  await useAuthStore.persist.rehydrate()

  expect(useAuthStore.getState().sessionNotice).toBeNull()
  expect(useAuthStore.getState().tokens).toEqual(tokens)
  expect(useAuthStore.getState().user).not.toBeNull()
})

test('outro 403 (cadastro incompleto) não encerra a sessão', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r1' }, makeMe())
  server.use(http.post('*/api/listings', () =>
    HttpResponse.json({ error: 'Confirme seu e-mail para anunciar' }, { status: 403 })))

  await expect(apiClient.post('/listings', {})).rejects.toThrow()

  expect(useAuthStore.getState().tokens?.access_token).toBe('a')
  expect(useAuthStore.getState().sessionNotice).toBeNull()
})
