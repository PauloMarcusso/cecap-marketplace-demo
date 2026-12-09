import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { MemoryRouter } from 'react-router-dom'
import UserAdmin from '../UserAdmin'
import { server } from '../../../test/server'
import { makeMe } from '../../../test/fixtures'
import type { AdminUser, AdminUserDetail } from '../../../api/types'
import { useAuthStore } from '../../../store/authStore'

const makeUser = (o: Partial<AdminUser> = {}): AdminUser => ({
  id: 'u2', name: 'Bruno', email: 'bruno@example.com', email_confirmed: true, cep: '07190-000',
  neighborhood_id: 'n1', neighborhood_name: 'Parque Cecap', neighborhood_kind: 'bairro',
  is_admin: false, suspended_at: null, created_at: '2026-08-01T12:00:00Z',
  ...o,
})
const makeDetail = (o: Partial<AdminUserDetail> = {}): AdminUserDetail => ({
  ...makeUser(),
  suspension_reason: '',
  listings: { active: 3, paused: 1, sold: 2, expired: 0 },
  reports_made: 4, reports_received: 5, suspensions: [],
  ...o,
})
const page = (items: AdminUser[], has_more = false) => HttpResponse.json({ items, has_more, page_size: 20 })

// Guarda a query de cada GET /admin/users e responde com `respond`.
function serve(respond: (params: URLSearchParams) => Response | Promise<Response>) {
  const calls: URLSearchParams[] = []
  server.use(http.get('*/api/admin/users', ({ request }) => {
    const params = new URL(request.url).searchParams
    calls.push(params)
    return respond(params)
  }))
  return calls
}

// Detalhe de uma conta: `detail()` é lido a cada pedido, para refletir a ação feita.
function serveDetail(id: string, detail: () => AdminUserDetail | Response) {
  server.use(http.get(`*/api/admin/users/${id}`, () => {
    const d = detail()
    return d instanceof Response ? d : HttpResponse.json(d)
  }))
}

// Guarda os corpos de POST /admin/users/:id/<action> e responde com `respond`.
function serveAction(id: string, action: string, respond: () => Response) {
  const bodies: unknown[] = []
  server.use(http.post(`*/api/admin/users/${id}/${action}`, async ({ request }) => {
    bodies.push(await request.json().catch(() => null))
    return respond()
  }))
  return bodies
}

const ok = () => new HttpResponse(null, { status: 204 })
const refuse = (status: number, error: string) => () => HttpResponse.json({ error }, { status })

const renderIt = () => render(<MemoryRouter><UserAdmin /></MemoryRouter>)

// O admin logado é a conta u1.
beforeEach(() => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ id: 'u1', is_admin: true }))
})

const itemOf = async (name: string) => (await screen.findByText(name, { selector: '.font-semibold' })).closest<HTMLElement>('tbody, li')!

async function openDetail(name: string) {
  const item = await itemOf(name)
  await userEvent.click(within(item).getByRole('button', { name: 'Ver detalhes' }))
  await within(item).findByText('Denúncias feitas')
  return item
}

test('lista contas com e-mail, bairro, cadastro e situação, sem telefone nem WhatsApp', async () => {
  serve(() => page([
    makeUser(),
    makeUser({ id: 'u3', name: 'Caio', email: 'caio@example.com', email_confirmed: false, neighborhood_id: null,
      neighborhood_name: null, neighborhood_kind: null }),
    makeUser({ id: 'u4', name: 'Dora', email: 'dora@example.com', suspended_at: '2026-11-01T10:00:00Z' }),
    makeUser({ id: 'u5', name: 'Eva', email: 'eva@example.com', is_admin: true, neighborhood_name: 'Cunha',
      neighborhood_kind: 'cidade' }),
  ]))
  renderIt()

  const bruno = await itemOf('Bruno')
  expect(bruno).toHaveTextContent('bruno@example.com')
  expect(within(bruno).getByRole('button', { name: 'Parque Cecap' })).toBeInTheDocument()
  expect(bruno).toHaveTextContent('01/08/2026')
  expect(within(bruno).getByText('Ativa')).toBeInTheDocument()

  const caio = await itemOf('Caio')
  expect(within(caio).getByText('E-mail não confirmado')).toBeInTheDocument()
  expect(caio).toHaveTextContent('Sem bairro')
  expect(within(await itemOf('Dora')).getByText('Suspensa')).toBeInTheDocument()
  const eva = await itemOf('Eva')
  expect(within(eva).getByText('Admin')).toBeInTheDocument()
  expect(within(eva).getByRole('button', { name: 'Cunha (cidade toda)' })).toBeInTheDocument()
  expect(screen.queryByText(/telefone|whatsapp/i)).not.toBeInTheDocument()
})

test('filtro de situação e busca mandam os parâmetros', async () => {
  const calls = serve(() => page([makeUser()]))
  renderIt()
  await itemOf('Bruno')
  expect(calls[0].get('status')).toBeNull()
  expect(calls[0].get('page')).toBe('1')

  await userEvent.selectOptions(screen.getByLabelText('Situação'), 'suspenso')
  await vi.waitFor(() => expect(calls.at(-1)?.get('status')).toBe('suspenso'))

  await userEvent.type(screen.getByLabelText('Buscar'), 'b')
  await new Promise(r => setTimeout(r, 400))
  expect(calls.every(c => c.get('q') === null)).toBe(true)

  await userEvent.type(screen.getByLabelText('Buscar'), 'ru{Enter}')
  expect(calls.at(-1)?.get('q')).toBe('bru')
  expect(calls.at(-1)?.get('status')).toBe('suspenso')
})

test('busca longa demais avisa sem chamar a API', async () => {
  const calls = serve(() => page([makeUser()]))
  renderIt()
  await itemOf('Bruno')

  await userEvent.click(screen.getByLabelText('Buscar'))
  await userEvent.paste('a'.repeat(101))
  await userEvent.keyboard('{Enter}')

  expect(screen.getByText('A busca pode ter até 100 caracteres')).toBeInTheDocument()
  expect(calls.every(c => c.get('q') === null)).toBe(true)
})

test('recusa da API num filtro aparece junto dele', async () => {
  serve(params => params.get('q')
    ? HttpResponse.json({ error: 'a busca precisa de pelo menos 2 letras', field: 'q' }, { status: 400 })
    : page([makeUser()]))
  renderIt()
  await itemOf('Bruno')

  await userEvent.type(screen.getByLabelText('Buscar'), '!!{Enter}')
  expect(await screen.findByText('a busca precisa de pelo menos 2 letras')).toBeInTheDocument()
  expect(screen.getByLabelText('Buscar')).toHaveAttribute('aria-invalid', 'true')
})

test('clicar no bairro filtra por ele, com chip que tira o filtro', async () => {
  const calls = serve(() => page([makeUser({ neighborhood_id: 'n3' })]))
  renderIt()
  await itemOf('Bruno')

  await userEvent.click(screen.getByRole('button', { name: 'Parque Cecap' }))
  await vi.waitFor(() => expect(calls.at(-1)?.get('neighborhood_id')).toBe('n3'))
  expect(screen.getByText('Bairro: Parque Cecap')).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Tirar o filtro Bairro: Parque Cecap' }))
  await vi.waitFor(() => expect(calls.at(-1)?.get('neighborhood_id')).toBeNull())
})

test('lista vazia e falha ao carregar avisam', async () => {
  serve(() => page([]))
  const { unmount } = renderIt()
  expect(await screen.findByText('Nenhuma conta encontrada.')).toBeInTheDocument()
  unmount()

  serve(() => new HttpResponse(null, { status: 500 }))
  renderIt()
  expect(await screen.findByText('Não foi possível carregar as contas.')).toBeInTheDocument()
})

test('Carregar mais pede a página seguinte', async () => {
  const calls = serve(params => params.get('page') === '1'
    ? page([makeUser()], true)
    : page([makeUser({ id: 'u9', name: 'Zeca', email: 'zeca@example.com' })]))
  renderIt()
  await itemOf('Bruno')

  await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))
  expect(await itemOf('Zeca')).toBeInTheDocument()
  expect(calls.at(-1)?.get('page')).toBe('2')
})

test('detalhe mostra cadastro, anúncios por situação, denúncias e suspensões, sem telefone nem WhatsApp', async () => {
  serve(() => page([makeUser({ suspended_at: '2026-11-05T13:00:00Z' })]))
  serveDetail('u2', () => makeDetail({
    suspended_at: '2026-11-05T13:00:00Z',
    suspension_reason: 'Golpe do Pix',
    suspensions: [
      { at: '2026-11-05T13:00:00Z', reason: 'Golpe do Pix', admin_name: 'Ana' },
      { at: '2026-09-01T13:00:00Z', reason: 'Spam', admin_name: null },
    ],
  }))
  renderIt()

  const item = await openDetail('Bruno')
  const field = (label: string) => within(item).getByText(label).nextElementSibling
  expect(field('CEP')).toHaveTextContent('07190-000')
  expect(field('E-mail confirmado')).toHaveTextContent('Sim')
  expect(field('Cadastro')).toHaveTextContent('01/08/2026')
  expect(field('Ativos')).toHaveTextContent('3')
  expect(field('Pausados')).toHaveTextContent('1')
  expect(field('Encerrados')).toHaveTextContent('2')
  expect(field('Expirados')).toHaveTextContent('0')
  expect(field('Denúncias feitas')).toHaveTextContent('4')
  expect(field('Denúncias recebidas')).toHaveTextContent('5')
  expect(within(item).getByText(/Suspensa desde/)).toHaveTextContent('Golpe do Pix')
  const history = within(item).getByRole('list', { name: 'Suspensões' })
  const rows = within(history).getAllByRole('listitem')
  expect(rows[0]).toHaveTextContent('Golpe do Pix')
  expect(rows[0]).toHaveTextContent('Ana')
  expect(rows[1]).toHaveTextContent('Spam')
  expect(rows[1]).toHaveTextContent('Admin apagado')
  expect(item).not.toHaveTextContent(/telefone|whatsapp/i)
  expect(within(item).getByRole('button', { name: 'Ocultar detalhes' })).toHaveAttribute('aria-expanded', 'true')
})

test('detalhe que falha ao carregar avisa', async () => {
  serve(() => page([makeUser()]))
  serveDetail('u2', () => new HttpResponse(null, { status: 500 }))
  renderIt()

  const item = await itemOf('Bruno')
  await userEvent.click(within(item).getByRole('button', { name: 'Ver detalhes' }))
  expect(await within(item).findByText('Não foi possível carregar os detalhes da conta.')).toBeInTheDocument()
})

test('suspender exige motivo, manda o motivo e atualiza o detalhe e a lista', async () => {
  let suspended = false
  serve(() => page([makeUser({ suspended_at: suspended ? '2026-11-10T10:00:00Z' : null })]))
  serveDetail('u2', () => makeDetail(suspended
    ? { suspended_at: '2026-11-10T10:00:00Z', suspension_reason: 'Golpe do Pix' }
    : {}))
  const bodies = serveAction('u2', 'suspend', () => { suspended = true; return ok() })
  renderIt()

  const item = await openDetail('Bruno')
  await userEvent.click(within(item).getByRole('button', { name: 'Suspender' }))
  const reason = within(item).getByLabelText('Motivo da suspensão')
  expect(reason).toHaveFocus()
  const confirm = within(item).getByRole('button', { name: 'Confirmar suspensão' })
  expect(confirm).toBeDisabled()
  await userEvent.type(reason, '  Golpe do Pix ')
  await userEvent.click(confirm)

  expect(await within(item).findByText('Conta suspensa.')).toBeInTheDocument()
  expect(bodies).toEqual([{ reason: 'Golpe do Pix' }])
  expect(await within(item).findByText('Suspensa')).toBeInTheDocument()
  expect(await within(item).findByRole('button', { name: 'Reativar' })).toBeInTheDocument()
  expect(within(item).queryByRole('button', { name: 'Suspender' })).not.toBeInTheDocument()
})

test('cancelar fecha a confirmação sem chamar a API', async () => {
  serve(() => page([makeUser()]))
  serveDetail('u2', () => makeDetail())
  renderIt()

  const item = await openDetail('Bruno')
  await userEvent.click(within(item).getByRole('button', { name: 'Suspender' }))
  await userEvent.click(within(item).getByRole('button', { name: 'Cancelar' }))
  expect(within(item).queryByLabelText('Motivo da suspensão')).not.toBeInTheDocument()
  expect(within(item).getByRole('button', { name: 'Suspender' })).toHaveFocus()
})

test.each([
  ['Reativar', 'reactivate', 'Conta reativada.', { suspended_at: '2026-11-05T13:00:00Z', suspension_reason: 'Spam' }],
  ['Promover a admin', 'promote', 'Conta promovida a admin.', {}],
  ['Rebaixar', 'demote', 'Conta rebaixada.', { is_admin: true }],
  ['Reenviar confirmação', 'resend-confirmation', 'Link de confirmação reenviado.', { email_confirmed: false }],
] as const)('%s pede confirmação, com motivo opcional', async (button, action, done, state) => {
  serve(() => page([makeUser(state)]))
  serveDetail('u2', () => makeDetail(state))
  const bodies = serveAction('u2', action, ok)
  renderIt()

  const item = await openDetail('Bruno')
  await userEvent.click(within(item).getByRole('button', { name: button }))
  const note = within(item).getByLabelText('Motivo (opcional)')
  expect(note).toHaveFocus()
  await userEvent.click(within(item).getByRole('button', { name: 'Confirmar' }))

  expect(await within(item).findByText(done)).toBeInTheDocument()
  expect(bodies).toEqual([{}])
})

test('a ação que tira a conta do filtro deixa o aviso fora da lista, que sumiu com a linha', async () => {
  const suspended = { suspended_at: '2026-11-05T13:00:00Z', suspension_reason: 'Spam' }
  let done = false
  serve(params => page(params.get('status') === 'suspenso' && done ? [] : [makeUser(suspended)]))
  serveDetail('u2', () => makeDetail(suspended))
  serveAction('u2', 'reactivate', () => { done = true; return ok() })
  renderIt()

  await userEvent.selectOptions(await screen.findByLabelText('Situação'), 'suspenso')
  const item = await openDetail('Bruno')
  await userEvent.click(within(item).getByRole('button', { name: 'Reativar' }))
  await userEvent.click(within(item).getByRole('button', { name: 'Confirmar' }))

  expect(await screen.findByText('Nenhuma conta encontrada.')).toBeInTheDocument()
  expect(screen.getByRole('status')).toHaveTextContent('Bruno: Conta reativada.')
})

test('motivo opcional preenchido vai no corpo', async () => {
  serve(() => page([makeUser()]))
  serveDetail('u2', () => makeDetail())
  const bodies = serveAction('u2', 'promote', ok)
  renderIt()

  const item = await openDetail('Bruno')
  await userEvent.click(within(item).getByRole('button', { name: 'Promover a admin' }))
  await userEvent.type(within(item).getByLabelText('Motivo (opcional)'), 'Moderador do bairro')
  await userEvent.click(within(item).getByRole('button', { name: 'Confirmar' }))

  await within(item).findByText('Conta promovida a admin.')
  expect(bodies).toEqual([{ reason: 'Moderador do bairro' }])
})

test('esconde as ações que o servidor recusaria', async () => {
  serve(() => page([
    makeUser({ id: 'u1', name: 'Eu', email: 'eu@example.com', is_admin: true }),
    makeUser({ id: 'u3', name: 'Outra admin', email: 'outra@example.com', is_admin: true }),
    makeUser({ id: 'u4', name: 'Suspensa', email: 's@example.com', suspended_at: '2026-11-01T10:00:00Z', email_confirmed: false }),
  ]))
  serveDetail('u1', () => makeDetail({ id: 'u1', name: 'Eu', is_admin: true }))
  serveDetail('u3', () => makeDetail({ id: 'u3', name: 'Outra admin', is_admin: true }))
  serveDetail('u4', () => makeDetail({ id: 'u4', name: 'Suspensa', suspended_at: '2026-11-01T10:00:00Z',
    suspension_reason: 'Spam', email_confirmed: false }))
  renderIt()

  const actions = (item: HTMLElement) => within(within(item).getByRole('group', { name: 'Ações' }))
    .getAllByRole('button').map(b => b.textContent)

  const me = await openDetail('Eu')
  expect(within(me).queryByRole('group', { name: 'Ações' })).not.toBeInTheDocument()
  expect(me).toHaveTextContent('Esta é a sua conta')

  // Admin: só rebaixar (suspender um admin pede rebaixá-lo antes).
  expect(actions(await openDetail('Outra admin'))).toEqual(['Rebaixar'])
  // Suspensa: reativar e reenviar; promover só depois de reativar.
  expect(actions(await openDetail('Suspensa'))).toEqual(['Reativar', 'Reenviar confirmação'])
})

test('conta comum confirmada: suspender e promover, sem reenviar', async () => {
  serve(() => page([makeUser()]))
  serveDetail('u2', () => makeDetail())
  renderIt()

  const item = await openDetail('Bruno')
  expect(within(within(item).getByRole('group', { name: 'Ações' })).getAllByRole('button').map(b => b.textContent))
    .toEqual(['Suspender', 'Promover a admin'])
})

test.each([
  ['Suspender', 'suspend', 403, 'Para suspender um admin, rebaixe-o antes'],
  ['Suspender', 'suspend', 409, 'Esta conta já está suspensa'],
  ['Promover a admin', 'promote', 409, 'Reative a conta antes de promovê-la a admin'],
  ['Promover a admin', 'promote', 409, 'Esta conta já é admin'],
] as const)('%s recusado (%i) mostra a mensagem do servidor: %s', async (button, action, status, error) => {
  serve(() => page([makeUser()]))
  serveDetail('u2', () => makeDetail())
  serveAction('u2', action, refuse(status, error))
  renderIt()

  const item = await openDetail('Bruno')
  await userEvent.click(within(item).getByRole('button', { name: button }))
  if (action === 'suspend') await userEvent.type(within(item).getByLabelText('Motivo da suspensão'), 'Golpe')
  await userEvent.click(within(item).getByRole('button', { name: action === 'suspend' ? 'Confirmar suspensão' : 'Confirmar' }))

  expect(await within(item).findByRole('alert')).toHaveTextContent(error)
})

test.each([
  ['Reativar', 'reactivate', 409, 'Esta conta não está suspensa', { suspended_at: '2026-11-05T13:00:00Z' }],
  ['Rebaixar', 'demote', 409, 'Não dá para rebaixar o último admin', { is_admin: true }],
  ['Rebaixar', 'demote', 403, 'Você não pode rebaixar a sua própria conta', { is_admin: true }],
  ['Rebaixar', 'demote', 409, 'Esta conta não é admin', { is_admin: true }],
  ['Reenviar confirmação', 'resend-confirmation', 409, 'e-mail já confirmado', { email_confirmed: false }],
  ['Reenviar confirmação', 'resend-confirmation', 429, 'aguarde 1 minuto antes de pedir um novo link', { email_confirmed: false }],
] as const)('%s recusado (%i) mostra a mensagem do servidor: %s', async (button, action, status, error, state) => {
  serve(() => page([makeUser(state)]))
  serveDetail('u2', () => makeDetail(state))
  serveAction('u2', action, refuse(status, error))
  renderIt()

  const item = await openDetail('Bruno')
  await userEvent.click(within(item).getByRole('button', { name: button }))
  await userEvent.click(within(item).getByRole('button', { name: 'Confirmar' }))

  expect(await within(item).findByRole('alert')).toHaveTextContent(error)
  // A confirmação continua aberta para tentar de novo ou cancelar.
  expect(within(item).getByRole('button', { name: 'Cancelar' })).toBeInTheDocument()
})

test('conta que não existe mais avisa', async () => {
  serve(() => page([makeUser()]))
  let gone = false
  serveDetail('u2', () => gone ? HttpResponse.json({ error: 'não encontrado' }, { status: 404 }) : makeDetail())
  serveAction('u2', 'promote', () => { gone = true; return HttpResponse.json({ error: 'não encontrado' }, { status: 404 }) })
  renderIt()

  const item = await openDetail('Bruno')
  await userEvent.click(within(item).getByRole('button', { name: 'Promover a admin' }))
  await userEvent.click(within(item).getByRole('button', { name: 'Confirmar' }))

  expect(await within(item).findByRole('alert')).toHaveTextContent('não encontrado')
})

// --- Corrigir bairro ---

async function openFix() {
  serve(() => page([makeUser()]))
  serveDetail('u2', () => makeDetail())
  renderIt()
  const item = await openDetail('Bruno')
  await userEvent.click(within(item).getByRole('button', { name: 'Corrigir bairro' }))
  return item
}

test('corrige o bairro pelo CEP: envia CEP e motivo, avisa e recarrega o detalhe e a lista', async () => {
  let neighborhood = 'Parque Cecap'
  serve(() => page([makeUser({ neighborhood_name: neighborhood })]))
  serveDetail('u2', () => makeDetail({ neighborhood_name: neighborhood }))
  const bodies = serveAction('u2', 'neighborhood', () => { neighborhood = 'Sé'; return ok() })
  renderIt()
  const item = await openDetail('Bruno')

  await userEvent.click(within(item).getByRole('button', { name: 'Corrigir bairro' }))
  await userEvent.type(within(item).getByLabelText('CEP correto'), '01001000')
  await userEvent.type(within(item).getByLabelText('Motivo (opcional)'), 'Digitou o CEP errado')
  await userEvent.click(within(item).getByRole('button', { name: 'Corrigir' }))

  expect(await within(item).findByText('Bairro corrigido.')).toBeInTheDocument()
  expect(bodies).toEqual([{ cep: '01001000', reason: 'Digitou o CEP errado' }])
  expect(await within(item).findAllByText('Sé')).not.toHaveLength(0)
  expect(within(item).queryByLabelText('CEP correto')).not.toBeInTheDocument()
})

test('corrigir bairro sem motivo envia só o CEP', async () => {
  const item = await openFix()
  const bodies = serveAction('u2', 'neighborhood', ok)

  await userEvent.type(within(item).getByLabelText('CEP correto'), '01001000')
  await userEvent.click(within(item).getByRole('button', { name: 'Corrigir' }))

  expect(await within(item).findByText('Bairro corrigido.')).toBeInTheDocument()
  expect(bodies).toEqual([{ cep: '01001000' }])
})

test('CEP recusado (400 cep) aparece junto do campo; 503 e 404 vão para o aviso geral', async () => {
  const item = await openFix()
  server.use(http.post('*/api/admin/users/u2/neighborhood', () =>
    HttpResponse.json({ error: 'CEP não encontrado', field: 'cep' }, { status: 400 })))
  await userEvent.type(within(item).getByLabelText('CEP correto'), '00000000')
  await userEvent.click(within(item).getByRole('button', { name: 'Corrigir' }))
  expect(await within(item).findByRole('alert')).toHaveTextContent('CEP não encontrado')
  expect(within(item).getByLabelText('CEP correto')).toHaveAccessibleDescription('CEP não encontrado')

  server.use(http.post('*/api/admin/users/u2/neighborhood', () =>
    HttpResponse.json({ error: 'Não foi possível consultar o CEP agora.' }, { status: 503 })))
  await userEvent.click(within(item).getByRole('button', { name: 'Corrigir' }))
  expect(await within(item).findByText('Não foi possível consultar o CEP agora.')).toBeInTheDocument()

  server.use(http.post('*/api/admin/users/u2/neighborhood', () =>
    HttpResponse.json({ error: 'Conta não encontrada' }, { status: 404 })))
  await userEvent.click(within(item).getByRole('button', { name: 'Corrigir' }))
  expect(await within(item).findByText('Conta não encontrada')).toBeInTheDocument()
})

test('cancelar fecha o formulário sem chamar a API', async () => {
  const item = await openFix()
  await userEvent.click(within(item).getByRole('button', { name: 'Cancelar' }))

  expect(within(item).queryByLabelText('CEP correto')).not.toBeInTheDocument()
  expect(within(item).getByRole('button', { name: 'Corrigir bairro' })).toBeInTheDocument()
})

test('corrigir o bairro da própria conta recarrega o usuário da sessão', async () => {
  const self = makeUser({ id: 'u1', name: 'Admin', neighborhood_name: 'Parque Cecap' })
  serve(() => page([self]))
  serveDetail('u1', () => makeDetail({ ...self }))
  serveAction('u1', 'neighborhood', ok)
  server.use(http.get('*/api/me', () => HttpResponse.json(makeMe({ id: 'u1', is_admin: true, neighborhood_name: 'Sé' }))))
  renderIt()
  const item = await openDetail('Admin')

  await userEvent.click(within(item).getByRole('button', { name: 'Corrigir bairro' }))
  await userEvent.type(within(item).getByLabelText('CEP correto'), '01001000')
  await userEvent.click(within(item).getByRole('button', { name: 'Corrigir' }))

  await within(item).findByText('Bairro corrigido.')
  await vi.waitFor(() => expect(useAuthStore.getState().user?.neighborhood_name).toBe('Sé'))
})

describe('layout e acessibilidade', () => {
  afterEach(() => { Reflect.deleteProperty(window, 'matchMedia') })
  const mobile = () => {
    window.matchMedia = vi.fn().mockImplementation((query: string) => ({
      matches: false, media: query, addEventListener: vi.fn(), removeEventListener: vi.fn(),
    })) as unknown as typeof window.matchMedia
  }

  test('no computador é uma tabela com cabeçalhos, e o detalhe abre numa linha abaixo', async () => {
    serve(() => page([makeUser()]))
    serveDetail('u2', () => makeDetail())
    renderIt()

    const table = await screen.findByRole('table', { name: 'Contas' })
    for (const h of ['Nome', 'E-mail', 'Situação', 'Bairro', 'Cadastro em', 'Ações']) {
      expect(within(table).getByRole('columnheader', { name: h })).toBeInTheDocument()
    }
    const item = await openDetail('Bruno')
    expect(within(item).getByRole('button', { name: 'Suspender' })).toBeInTheDocument()
    expect(screen.queryByText(/telefone|whatsapp/i)).not.toBeInTheDocument()
  })

  test('no celular são cartões, sem tabela, com o detalhe e as ações', async () => {
    mobile()
    serve(() => page([makeUser()]))
    serveDetail('u2', () => makeDetail())
    renderIt()

    const card = await itemOf('Bruno')
    expect(card.tagName).toBe('LI')
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
    expect(within(card).getByText('bruno@example.com')).toBeInTheDocument()
    await openDetail('Bruno')
    expect(within(card).getByRole('button', { name: 'Promover a admin' })).toBeInTheDocument()
  })
})
