import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import AccountPage from '../AccountPage'
import type { Me } from '../../api/types'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeListing, makeMe } from '../../test/fixtures'
import { useAuthStore } from '../../store/authStore'

const full = (o: Partial<Me> = {}): Me => makeMe({
  name: 'Ana Souza', cep: '07120000', street: 'Rua das Flores', number: '120',
  neighborhood_id: 'n1', neighborhood_name: 'Parque Cecap', neighborhood_kind: 'bairro',
  email_confirmed: true, created_at: '2026-08-01T12:00:00Z', ...o,
})

function login(me: Me, listings = 1) {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, me)
  server.use(http.get('*/api/me/listings', () => HttpResponse.json({
    items: Array.from({ length: listings }, () => makeListing()), has_more: false, page_size: 20,
  })))
  server.use(http.get('*/api/me', () => HttpResponse.json(useAuthStore.getState().user ?? me)))
}

const TAB_NAMES: Record<string, string> = { seguranca: 'Segurança' }

async function openPage(aba = 'dados') {
  renderAt(<AccountPage />, { route: '/account', path: '/account' })
  await waitFor(() => expect(screen.getByRole('button', { name: 'Salvar dados' })).toBeEnabled())
  if (aba !== 'dados') await userEvent.click(screen.getByRole('tab', { name: TAB_NAMES[aba] }))
}

const viacep = () => server.use(http.get('https://viacep.com.br/ws/01001000/json/', () =>
  HttpResponse.json({ cep: '01001-000', logradouro: 'Praça da Sé', bairro: 'Sé', localidade: 'São Paulo', uf: 'SP' })))

async function fillCep(password = 'senha123') {
  await userEvent.type(screen.getByLabelText('Novo CEP'), '01001000')
  await userEvent.clear(screen.getByLabelText('Rua'))
  await userEvent.type(screen.getByLabelText('Rua'), 'Praça da Sé')
  await userEvent.type(screen.getByLabelText('Número'), '10')
  await userEvent.type(screen.getByLabelText('Senha atual, para trocar o CEP'), password)
}
const submitCep = () => userEvent.click(screen.getByRole('button', { name: 'Trocar CEP' }))

function serveCep(respond: (body: Record<string, unknown>) => Response) {
  const bodies: Record<string, unknown>[] = []
  server.use(http.post('*/api/me/cep', async ({ request }) => {
    const body = (await request.json()) as Record<string, unknown>
    bodies.push(body)
    return respond(body)
  }))
  return bodies
}

// --- Trocar CEP ---

test('troca o CEP levando os anúncios: envia a escolha, atualiza a sessão e limpa o formulário', async () => {
  login(full())
  viacep()
  const bodies = serveCep(() => HttpResponse.json(full({
    cep: '01001000', neighborhood_id: 'n2', neighborhood_name: 'Sé', neighborhood_change_available_at: '2026-12-12T12:00:00Z',
  })))
  await openPage()

  await fillCep()
  await userEvent.click(await screen.findByLabelText('Levar meus anúncios para o novo bairro'))
  await submitCep()

  expect(await screen.findByText('CEP atualizado. Seu bairro agora é Sé.')).toBeInTheDocument()
  expect(bodies[0]).toEqual({ cep: '01001000', street: 'Praça da Sé', number: '10', current_password: 'senha123', move_listings: true })
  expect(useAuthStore.getState().user?.neighborhood_name).toBe('Sé')
  expect(screen.getByLabelText('Novo CEP')).toHaveValue('')
  expect(screen.getByLabelText('Senha atual, para trocar o CEP')).toHaveValue('')
  expect(screen.getByLabelText('Levar meus anúncios para o novo bairro')).not.toBeChecked()
  expect(screen.getByText(/próxima troca de bairro fica liberada em 12\/12\/2026/)).toBeInTheDocument()
})

test('sem marcar a caixa, a troca não envia move_listings', async () => {
  login(full())
  viacep()
  const bodies = serveCep(() => HttpResponse.json(full({ neighborhood_name: 'Sé' })))
  await openPage()

  await fillCep()
  expect(await screen.findByLabelText('Levar meus anúncios para o novo bairro')).not.toBeChecked()
  await submitCep()

  await screen.findByText(/CEP atualizado/)
  expect(bodies[0]).not.toHaveProperty('move_listings')
})

test('quem não tem anúncios não vê a caixa nem o aviso de público', async () => {
  login(full(), 0)
  viacep()
  const bodies = serveCep(() => HttpResponse.json(full({ neighborhood_name: 'Sé' })))
  await openPage()

  await fillCep()
  await submitCep()

  await screen.findByText(/CEP atualizado/)
  expect(screen.queryByLabelText('Levar meus anúncios para o novo bairro')).not.toBeInTheDocument()
  expect(screen.queryByText(/muda quem vê seus anúncios/)).not.toBeInTheDocument()
  expect(bodies[0]).not.toHaveProperty('move_listings')
})

test('o aviso de público cita o bairro antigo e o novo conforme a caixa', async () => {
  login(full())
  viacep()
  await openPage()

  await userEvent.type(screen.getByLabelText('Novo CEP'), '01001000')
  expect(await screen.findByText('Bairro deste CEP: Sé')).toBeInTheDocument()
  expect(screen.getByText(/continuam para quem é de Parque Cecap/)).toBeInTheDocument()

  await userEvent.click(screen.getByLabelText('Levar meus anúncios para o novo bairro'))
  expect(screen.getByText(/saem de Parque Cecap e passam a ser de Sé/)).toBeInTheDocument()
})

test('sem o ViaCEP o aviso cita só o bairro antigo', async () => {
  login(full())
  await openPage()

  expect(await screen.findByLabelText('Levar meus anúncios para o novo bairro')).not.toBeChecked()
  expect(screen.getByText(/continuam para quem é de Parque Cecap/)).toBeInTheDocument()
})

test('CEP desconhecido: o 400 aparece no campo do CEP', async () => {
  login(full())
  serveCep(() => HttpResponse.json({ error: 'CEP não encontrado', field: 'cep' }, { status: 400 }))
  await openPage()

  await fillCep()
  await submitCep()

  expect(await screen.findByRole('alert')).toHaveTextContent('CEP não encontrado')
  expect(screen.getByLabelText('Novo CEP')).toHaveAccessibleDescription('CEP não encontrado')
})

test('rua e número recusados (field address) aparecem junto da rua', async () => {
  login(full())
  serveCep(() => HttpResponse.json({ error: 'Informe a rua e o número', field: 'address' }, { status: 400 }))
  await openPage()

  await fillCep()
  await submitCep()

  expect(await screen.findByLabelText('Rua')).toHaveAccessibleDescription('Informe a rua e o número')
})

test('senha errada: o erro aparece no campo da senha e os dados digitados ficam', async () => {
  login(full())
  serveCep(() => HttpResponse.json({ error: 'senha atual incorreta', field: 'current_password' }, { status: 400 }))
  await openPage()

  await fillCep('errada')
  await submitCep()

  expect(await screen.findByLabelText('Senha atual, para trocar o CEP')).toHaveAccessibleDescription('senha atual incorreta')
  expect(screen.getByLabelText('Novo CEP')).toHaveValue('01001000')
})

test('ViaCEP fora (503) mostra a mensagem da API', async () => {
  login(full())
  serveCep(() => HttpResponse.json({ error: 'Não foi possível consultar o CEP agora. Tente em instantes.' }, { status: 503 }))
  await openPage()

  await fillCep()
  await submitCep()

  expect(await screen.findByRole('alert')).toHaveTextContent('Não foi possível consultar o CEP agora. Tente em instantes.')
})

test('troca recusada pelo prazo (409) mostra a mensagem com a data', async () => {
  login(full())
  const message = 'Você já trocou de bairro há pouco. A próxima troca fica liberada em 12/12/2026.'
  serveCep(() => HttpResponse.json({ error: message, available_at: '2026-12-12T12:00:00Z' }, { status: 409 }))
  await openPage()

  await fillCep()
  await submitCep()

  expect(await screen.findByRole('alert')).toHaveTextContent(message)
})

test('com prazo em curso, a conta mostra a data antes de qualquer envio', async () => {
  login(full({ neighborhood_change_available_at: '2999-01-15T12:00:00Z' }))
  await openPage()

  expect(screen.getByText(/próxima troca de bairro fica liberada em 15\/01\/2999/)).toBeInTheDocument()
})

test('sem prazo, nenhuma data é mostrada', async () => {
  login(full())
  await openPage()

  expect(screen.queryByText(/fica liberada em/)).not.toBeInTheDocument()
})

// --- Trocar e-mail ---

async function fillEmail(email = 'novo@example.com', password = 'senha123') {
  await userEvent.type(screen.getByLabelText('Novo e-mail'), email)
  await userEvent.type(screen.getByLabelText('Senha atual, para trocar o e-mail'), password)
  await userEvent.click(screen.getByRole('button', { name: 'Trocar e-mail' }))
}

test('pede a troca de e-mail e avisa que o link foi para o e-mail novo, sem mudar o atual', async () => {
  login(full())
  let body: unknown
  server.use(http.post('*/api/me/email', async ({ request }) => { body = await request.json(); return new HttpResponse(null, { status: 204 }) }))
  await openPage('seguranca')

  await fillEmail()

  expect(await screen.findByText(/Enviamos um link para novo@example.com/)).toBeInTheDocument()
  expect(body).toEqual({ new_email: 'novo@example.com', current_password: 'senha123' })
  expect(useAuthStore.getState().user?.email).toBe('ana@example.com')
  expect(screen.getByLabelText('Novo e-mail')).toHaveValue('')
})

test('e-mail em uso (409): o erro aparece no campo do e-mail', async () => {
  login(full())
  server.use(http.post('*/api/me/email', () =>
    HttpResponse.json({ error: 'Este e-mail já está em uso', field: 'email' }, { status: 409 })))
  await openPage('seguranca')

  await fillEmail('uso@example.com')

  expect(await screen.findByRole('alert')).toHaveTextContent('Este e-mail já está em uso')
  expect(screen.getByLabelText('Novo e-mail')).toHaveAccessibleDescription('Este e-mail já está em uso')
  expect(screen.queryByText(/Enviamos um link/)).not.toBeInTheDocument()
})

test('senha errada na troca de e-mail: o erro aparece no campo da senha', async () => {
  login(full())
  server.use(http.post('*/api/me/email', () =>
    HttpResponse.json({ error: 'senha atual incorreta', field: 'current_password' }, { status: 400 })))
  await openPage('seguranca')

  await fillEmail('novo@example.com', 'errada')

  expect(await screen.findByLabelText('Senha atual, para trocar o e-mail')).toHaveAccessibleDescription('senha atual incorreta')
})

test('e-mail inválido (400 email) e 429 aparecem onde cabem', async () => {
  login(full())
  server.use(http.post('*/api/me/email', () =>
    HttpResponse.json({ error: 'E-mail inválido', field: 'email' }, { status: 400 })))
  await openPage('seguranca')
  await fillEmail('xx')
  expect(await screen.findByLabelText('Novo e-mail')).toHaveAccessibleDescription('E-mail inválido')

  server.use(http.post('*/api/me/email', () =>
    HttpResponse.json({ error: 'Muitas tentativas. Tente de novo em 15 minutos.' }, { status: 429 })))
  await userEvent.click(screen.getByRole('button', { name: 'Trocar e-mail' }))
  expect(await screen.findByText('Muitas tentativas. Tente de novo em 15 minutos.')).toBeInTheDocument()
})

test('CEP do mesmo bairro: não mostra o aviso de público', async () => {
  login(full({ neighborhood_name: 'Sé' }))
  viacep()
  await openPage()

  await userEvent.type(screen.getByLabelText('Novo CEP'), '01001000')

  expect(await screen.findByText('Este CEP é do mesmo bairro: seus anúncios não mudam.')).toBeInTheDocument()
  expect(screen.queryByText(/muda quem vê seus anúncios/)).not.toBeInTheDocument()
})

test('com a consulta de anúncios falhando a caixa aparece e envia a escolha', async () => {
  login(full())
  server.use(http.get('*/api/me/listings', () => HttpResponse.json({ error: 'erro' }, { status: 500 })))
  viacep()
  const bodies = serveCep(() => HttpResponse.json(full({ neighborhood_name: 'Sé' })))
  await openPage()

  await userEvent.click(await screen.findByLabelText('Levar meus anúncios para o novo bairro'))
  await fillCep()
  await submitCep()

  await screen.findByText(/CEP atualizado/)
  expect(bodies[0]).toHaveProperty('move_listings', true)
})

test('CEP do mesmo bairro: sem caixa e sem move_listings, mesmo marcada antes', async () => {
  login(full({ neighborhood_name: 'Sé' }))
  viacep()
  const bodies = serveCep(() => HttpResponse.json(full({ neighborhood_name: 'Sé' })))
  await openPage()

  await userEvent.click(await screen.findByLabelText('Levar meus anúncios para o novo bairro'))
  await fillCep()
  expect(await screen.findByText('Este CEP é do mesmo bairro: seus anúncios não mudam.')).toBeInTheDocument()
  expect(screen.queryByLabelText('Levar meus anúncios para o novo bairro')).not.toBeInTheDocument()
  await submitCep()

  await screen.findByText(/CEP atualizado/)
  expect(bodies[0]).not.toHaveProperty('move_listings')
})

test('Endereço atual e Trocar CEP são títulos de nível 2, como Perfil', async () => {
  login(full())
  await openPage()
  for (const name of ['Perfil', 'Endereço atual', 'Trocar CEP'])
    expect(screen.getByRole('heading', { level: 2, name })).toBeInTheDocument()
})
