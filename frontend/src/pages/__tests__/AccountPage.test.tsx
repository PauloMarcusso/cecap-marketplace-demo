import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { MemoryRouter, Route, Routes, useNavigate } from 'react-router-dom'
import AccountPage from '../AccountPage'
import LoginPage from '../LoginPage'
import RequireAuth from '../../components/RequireAuth'
import type { Me } from '../../api/types'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeListing, makeMe } from '../../test/fixtures'
import { refreshMe } from '../../api/auth'
import { useAuthStore } from '../../store/authStore'

const full = (o: Partial<Me> = {}): Me => makeMe({
  name: 'Ana Souza', phone: '11999990000', whatsapp: '11988887777',
  cep: '07120000', street: 'Rua das Flores', number: '120', complement: 'Bloco B',
  neighborhood_id: 'n1', neighborhood_name: 'Parque Cecap', neighborhood_kind: 'bairro',
  email_confirmed: true, created_at: '2026-08-01T12:00:00Z', ...o,
})

// login abre a sessão com `me` e responde o /me que a página recarrega ao abrir com o mesmo
// usuário (os testes que querem outro /me registram o seu depois).
function login(me: Me) {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, me)
  server.use(http.get('*/api/me', () => HttpResponse.json(me)))
  // Quem tem anúncios vê a caixa de levá-los na troca de CEP.
  server.use(http.get('*/api/me/listings', () => HttpResponse.json({ items: [makeListing()], has_more: false, page_size: 20 })))
}

const renderPage = () => renderAt(<AccountPage />, { route: '/account', path: '/account' })

const TAB_NAMES: Record<string, string> = {
  dados: 'Seus dados', seguranca: 'Segurança', privacidade: 'Privacidade',
}

// openPage abre a página e espera o /me desta visita (libera o formulário do perfil); depois vai à aba pedida.
async function openPage(aba = 'dados') {
  renderPage()
  await waitFor(() => expect(screen.getByRole('button', { name: 'Salvar dados' })).toBeEnabled())
  if (aba !== 'dados') await userEvent.click(screen.getByRole('tab', { name: TAB_NAMES[aba] }))
}

function address() {
  return within(screen.getByRole('group', { name: 'Endereço e bairro atuais' }))
}

// --- Os dados, cada um num lugar só ---

test('mostra telefone e CEP formatados, e nenhum dado aparece duas vezes', async () => {
  login(full())
  await openPage()

  // Telefone e WhatsApp só nos campos do Perfil, com máscara; sem bloco "Seus dados" repetindo.
  expect(screen.getByLabelText('Telefone')).toHaveValue('(11) 99999-0000')
  expect(screen.getByLabelText('WhatsApp')).toHaveValue('(11) 98888-7777')
  expect(screen.queryByText('11999990000')).not.toBeInTheDocument()
  expect(screen.queryByRole('region', { name: 'Seus dados' })).not.toBeInTheDocument()
  expect(screen.queryByText('Ana Souza')).not.toBeInTheDocument()
  expect(screen.queryByText('ana@example.com')).not.toBeInTheDocument()

  expect(screen.getByText('Conta criada em 01/08/2026.')).toBeInTheDocument()
    const a = address()
  expect(a.getByText('07120-000')).toBeInTheDocument()
  expect(a.getByText('Rua das Flores, 120')).toBeInTheDocument()
  expect(a.getByText('Parque Cecap')).toBeInTheDocument()
  // O bairro atual não se repete no texto de ajuda da troca de CEP (só no resumo e no aviso
  // de levar os anúncios, que explica a escolha).
  expect(screen.queryByText(/Seu bairro hoje/)).not.toBeInTheDocument()
  // CEP, bairro e e-mail só mudam nos formulários próprios, com senha.
  expect(screen.queryByLabelText('CEP')).not.toBeInTheDocument()
  expect(screen.queryByLabelText('E-mail')).not.toBeInTheDocument()
  expect(screen.queryByLabelText('Bairro')).not.toBeInTheDocument()

  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  expect(screen.getAllByText('ana@example.com')).toHaveLength(1)
})

test('abre em Seus dados, com as três abas', async () => {
  login(full())
  await openPage()

  const tabs = within(screen.getByRole('tablist', { name: 'Seções da conta' }))
  expect(tabs.getAllByRole('tab').map(t => t.textContent)).toEqual(['Seus dados', 'Segurança', 'Privacidade'])
  expect(tabs.getByRole('tab', { name: 'Seus dados' })).toHaveAttribute('aria-selected', 'true')
  expect(screen.getByRole('tabpanel')).toHaveAccessibleName('Seus dados')
  expect(screen.getByRole('button', { name: 'Salvar dados' })).toBeInTheDocument()
})

test.each([
  ['/account?aba=invalida'],
  ['/account?aba='],
  ['/account#nao-existe'],
])('endereço %s cai em Seus dados', async route => {
  login(full())
  renderAt(<AccountPage />, { route, path: '/account' })
  expect(await screen.findByRole('tab', { name: 'Seus dados', selected: true })).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Salvar dados' })).toBeInTheDocument()
})

test.each([
  ['/account?aba=endereco', 'Seus dados', 'Trocar CEP'],
  ['/account?aba=dados', 'Seus dados', 'Trocar CEP'],
  ['/account?aba=seguranca', 'Segurança', 'Trocar senha'],
  ['/account?aba=privacidade', 'Privacidade', 'Apagar minha conta'],
  // links antigos, de quando a página era uma só com âncoras
  ['/account#perfil', 'Seus dados', 'Salvar dados'],
  ['/account#endereco', 'Seus dados', 'Trocar CEP'],
  ['/account#email-senha', 'Segurança', 'Trocar senha'],
  ['/account#apagar', 'Privacidade', 'Apagar minha conta'],
])('o endereço %s abre a aba %s', async (route, tab, button) => {
  login(full())
  renderAt(<AccountPage />, { route, path: '/account' })
  expect(await screen.findByRole('tab', { name: tab, selected: true })).toBeInTheDocument()
  expect(await screen.findByRole('button', { name: button })).toBeInTheDocument()
  expect(screen.getAllByRole('tab', { selected: true })).toHaveLength(1)
})

test('cada função fica só na sua aba', async () => {
  login(full())
  await openPage()
  expect(screen.getByLabelText('Telefone')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Trocar CEP' })).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Trocar senha' })).not.toBeInTheDocument()
  expect(screen.queryByRole('form', { name: 'Apagar minha conta' })).not.toBeInTheDocument()

  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  expect(screen.getByRole('button', { name: 'Trocar senha' })).toBeInTheDocument()
  expect(screen.getByLabelText('Novo e-mail')).toBeInTheDocument()
  expect(screen.queryByLabelText('Telefone')).not.toBeInTheDocument()
})

test('a aba Privacidade tem os links legais e o apagar conta', async () => {
  login(full())
  await openPage('privacidade')
  const panel = within(screen.getByRole('tabpanel'))
  expect(panel.getByRole('link', { name: 'Política de privacidade' })).toHaveAttribute('href', '/privacidade')
  expect(panel.getByRole('link', { name: 'Termos de uso' })).toHaveAttribute('href', '/termos')
  expect(screen.getByRole('form', { name: 'Apagar minha conta' })).toBeInTheDocument()
})

test('a exclusão na aba Privacidade tem o link Esqueci minha senha para /forgot-password', async () => {
  login(full())
  await openPage('privacidade')
  expect(within(screen.getByRole('form', { name: 'Apagar minha conta' })).getByRole('link', { name: 'Esqueci minha senha' }))
    .toHaveAttribute('href', '/forgot-password')
})

function BackButton() {
  const navigate = useNavigate()
  return <button type="button" onClick={() => navigate(-1)}>voltar do navegador</button>
}

test('clicar numa aba entra no histórico: o voltar do navegador volta à aba anterior', async () => {
  login(full())
  render(
    <MemoryRouter initialEntries={['/account']}>
      <BackButton />
      <Routes><Route path="/account" element={<AccountPage />} /></Routes>
    </MemoryRouter>,
  )
  await userEvent.click(await screen.findByRole('tab', { name: 'Segurança' }))
  expect(screen.getByRole('tab', { name: 'Segurança', selected: true })).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'voltar do navegador' }))
  expect(await screen.findByRole('tab', { name: 'Seus dados', selected: true })).toBeInTheDocument()
})

test('teclado: roving tabindex, setas, Home e End trocam de aba e levam o foco', async () => {
  login(full())
  await openPage()
  const tab = (n: string) => screen.getByRole('tab', { name: n })
  expect(tab('Seus dados')).toHaveAttribute('tabindex', '0')
  expect(tab('Segurança')).toHaveAttribute('tabindex', '-1')
  expect(tab('Seus dados')).toHaveAttribute('aria-controls', 'painel-dados')

  tab('Seus dados').focus()
  await userEvent.keyboard('{ArrowRight}')
  expect(tab('Segurança')).toHaveAttribute('aria-selected', 'true')
  expect(tab('Segurança')).toHaveFocus()
  await userEvent.keyboard('{End}')
  expect(tab('Privacidade')).toHaveFocus()
  await userEvent.keyboard('{ArrowRight}')
  expect(tab('Seus dados')).toHaveFocus()
  await userEvent.keyboard('{ArrowLeft}')
  expect(tab('Privacidade')).toHaveAttribute('aria-selected', 'true')
  await userEvent.keyboard('{Home}')
  expect(tab('Seus dados')).toHaveAttribute('aria-selected', 'true')
})

test('bairro "cidade toda" aparece com o rótulo formatado', async () => {
  login(full({ neighborhood_name: 'Cunha', neighborhood_kind: 'cidade' }))
  await openPage()

  expect(address().getByText('Cunha (cidade toda)')).toBeInTheDocument()
})

test('e-mail não confirmado é dito na seção de e-mail', async () => {
  login(full({ email_confirmed: false, publish_refusal: 'Confirme seu e-mail para anunciar' }))
  await openPage('seguranca')

  expect(screen.getByText('E-mail não confirmado')).toBeInTheDocument()
})

test('e-mail confirmado diz que está confirmado', async () => {
  login(full())
  await openPage('seguranca')

  expect(screen.getByText('E-mail confirmado')).toBeInTheDocument()
})

// --- Anunciar: só aparece quando falta algo ---

test('cadastro completo não mostra bloco de anunciar nem reenvio', async () => {
  login(full())
  await openPage('seguranca')

  expect(screen.queryByText('Você pode anunciar.')).not.toBeInTheDocument()
  expect(screen.queryByRole('region', { name: 'Para anunciar' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Reenviar confirmação' })).not.toBeInTheDocument()
})

test('e-mail não confirmado mostra a recusa da API e reenvia a confirmação', async () => {
  login(full({ email_confirmed: false, publish_refusal: 'Confirme seu e-mail para anunciar' }))
  let resent = 0
  server.use(http.post('*/api/auth/resend-confirmation', () => { resent++; return new HttpResponse(null, { status: 204 }) }))
  await openPage()

  expect(within(screen.getByRole('region', { name: 'Para anunciar' })).getByText('Confirme seu e-mail para anunciar')).toBeInTheDocument()

  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  await userEvent.click(screen.getByRole('button', { name: 'Reenviar confirmação' }))

  expect(await screen.findByText('E-mail reenviado. Confira sua caixa de entrada.')).toBeInTheDocument()
  expect(resent).toBe(1)
})

test('sem e-mail confirmado, a página tem um botão de reenvio só (sem o aviso do topo)', async () => {
  login(full({ email_confirmed: false, publish_refusal: 'Confirme seu e-mail para anunciar' }))
  await openPage('seguranca')

  expect(screen.getAllByRole('button', { name: /Reenviar/ })).toHaveLength(1)
  expect(screen.queryByRole('button', { name: 'Reenviar e-mail' })).not.toBeInTheDocument()
})

test('o 429 do reenvio mostra a mensagem da API', async () => {
  login(full({ email_confirmed: false, publish_refusal: 'Confirme seu e-mail para anunciar' }))
  server.use(http.post('*/api/auth/resend-confirmation', () =>
    HttpResponse.json({ error: 'Muitas tentativas. Tente de novo em 5 minutos.' }, { status: 429 })))
  await openPage('seguranca')

  await userEvent.click(screen.getByRole('button', { name: 'Reenviar confirmação' }))

  expect(await screen.findByText('Muitas tentativas. Tente de novo em 5 minutos.')).toBeInTheDocument()
})

test('outra recusa mostra o texto da API sem o atalho de reenvio', async () => {
  login(full({ phone: '', whatsapp: '', publish_refusal: 'Informe um telefone ou WhatsApp para anunciar' }))
  await openPage()

  expect(within(screen.getByRole('region', { name: 'Para anunciar' })).getByText('Informe um telefone ou WhatsApp para anunciar')).toBeInTheDocument()
  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  expect(screen.queryByRole('button', { name: 'Reenviar confirmação' })).not.toBeInTheDocument()
})

// --- Critério 3: editar ---

test('o formulário vem preenchido, salva e atualiza o usuário da sessão e a tela', async () => {
  login(full({ email_confirmed: false, publish_refusal: 'Confirme seu e-mail para anunciar' }))
  let body: unknown
  server.use(http.patch('*/api/me', async ({ request }) => {
    body = await request.json()
    return HttpResponse.json(full({ name: 'Ana Maria', phone: '11977776666', whatsapp: '', complement: 'Casa 2',
      email_confirmed: false, publish_refusal: 'Confirme seu e-mail para anunciar' }))
  }))
  await openPage()

  expect(screen.getByLabelText('Nome')).toHaveValue('Ana Souza')
  expect(screen.getByLabelText('Telefone')).toHaveValue('(11) 99999-0000')
  expect(screen.getByLabelText('WhatsApp')).toHaveValue('(11) 98888-7777')
  expect(screen.getByLabelText('Complemento (opcional)')).toHaveValue('Bloco B')

  await userEvent.clear(screen.getByLabelText('Nome'))
  await userEvent.type(screen.getByLabelText('Nome'), 'Ana Maria')
  await userEvent.clear(screen.getByLabelText('Telefone'))
  await userEvent.type(screen.getByLabelText('Telefone'), '(11) 97777-6666')
  await userEvent.clear(screen.getByLabelText('WhatsApp'))
  await userEvent.clear(screen.getByLabelText('Complemento (opcional)'))
  await userEvent.type(screen.getByLabelText('Complemento (opcional)'), 'Casa 2')
  await userEvent.click(screen.getByRole('button', { name: 'Salvar dados' }))

  expect(await screen.findByText('Dados salvos.')).toBeInTheDocument()
  expect(body).toEqual({ name: 'Ana Maria', phone: '11977776666', whatsapp: '', complement: 'Casa 2' })
  expect(useAuthStore.getState().user?.name).toBe('Ana Maria')
  expect(useAuthStore.getState().user?.complement).toBe('Casa 2')
  // Depois de salvar, o formulário volta a seguir o usuário devolvido pela API, já com máscara.
  expect(screen.getByLabelText('Nome')).toHaveValue('Ana Maria')
  expect(screen.getByLabelText('Telefone')).toHaveValue('(11) 97777-6666')
})

test('os campos ficam travados enquanto salva, para nada digitado se perder', async () => {
  login(full())
  let responder: (() => void) | null = null
  server.use(http.patch('*/api/me', () => new Promise<Response>(resolve => {
    responder = () => resolve(HttpResponse.json(full({ name: 'Ana Maria' })))
  })))
  await openPage()

  await userEvent.clear(screen.getByLabelText('Nome'))
  await userEvent.type(screen.getByLabelText('Nome'), 'Ana Maria')
  await userEvent.click(screen.getByRole('button', { name: 'Salvar dados' }))

  await waitFor(() => expect(screen.getByLabelText('Nome')).toBeDisabled())
  expect(screen.getByLabelText('Complemento (opcional)')).toBeDisabled()
  responder!()
  expect(await screen.findByText('Dados salvos.')).toBeInTheDocument()
  expect(screen.getByLabelText('Nome')).toBeEnabled()
  expect(screen.getByLabelText('Nome')).toHaveValue('Ana Maria')
})

test('avisa que mudar telefone ou WhatsApp não altera anúncios já publicados', async () => {
  login(full())
  await openPage()

  expect(screen.getByText(/não altera os anúncios já publicados/)).toBeInTheDocument()
})

test('deixa claro que basta telefone ou WhatsApp', async () => {
  login(full())
  await openPage()

  expect(screen.getByText('Informe ao menos um: telefone ou WhatsApp.')).toBeInTheDocument()
  expect(screen.queryByLabelText('WhatsApp (opcional)')).not.toBeInTheDocument()
})

test('perfil salvo antigo: o formulário espera o /me desta visita e o PATCH envia os valores dele', async () => {
  login(full({ name: 'Ana Velha', complement: undefined }))
  let body: unknown
  let responder: (() => void) | null = null
  server.use(
    http.get('*/api/me', () => new Promise<Response>(resolve => {
      responder = () => resolve(HttpResponse.json(full({ name: 'Ana Nova', complement: 'Bloco B' })))
    })),
    http.patch('*/api/me', async ({ request }) => { body = await request.json(); return HttpResponse.json(full()) }),
  )
  renderPage()

  // Antes do /me, nada a salvar: com o perfil antigo, o complemento iria vazio.
  expect(screen.getByLabelText('Complemento (opcional)')).toBeDisabled()
  expect(screen.getByRole('button', { name: 'Salvar dados' })).toBeDisabled()

  await waitFor(() => expect(responder).not.toBeNull())
  await act(async () => { responder!() })
  await waitFor(() => expect(screen.getByRole('button', { name: 'Salvar dados' })).toBeEnabled())
  expect(screen.getByLabelText('Nome')).toHaveValue('Ana Nova')
  expect(screen.getByLabelText('Complemento (opcional)')).toHaveValue('Bloco B')
  await userEvent.click(screen.getByRole('button', { name: 'Salvar dados' }))
  await screen.findByText('Dados salvos.')
  expect(body).toEqual({ name: 'Ana Nova', phone: '11999990000', whatsapp: '11988887777', complement: 'Bloco B' })
})

test('o /me recarregado depois não descarta o que a pessoa está digitando', async () => {
  login(full({ name: 'Ana Velha' }))
  await openPage()
  server.use(http.get('*/api/me', () => HttpResponse.json(full({ name: 'Ana Nova', complement: 'Bloco C' }))))

  await userEvent.clear(screen.getByLabelText('Nome'))
  await userEvent.type(screen.getByLabelText('Nome'), 'Ana Digitada')
  await act(async () => { await refreshMe() })

  expect(screen.getByLabelText('Nome')).toHaveValue('Ana Digitada')
  expect(screen.getByLabelText('Complemento (opcional)')).toHaveValue('Bloco C')
})

test('perfil salvo antigo sem publish_refusal: não afirma nada antes do /me e depois mostra a recusa', async () => {
  login(full({ email_confirmed: false, publish_refusal: undefined }))
  let responder: (() => void) | null = null
  server.use(http.get('*/api/me', () => new Promise<Response>(resolve => {
    responder = () => resolve(HttpResponse.json(full({ email_confirmed: false, publish_refusal: 'Confirme seu e-mail para anunciar' })))
  })))
  renderPage()

  expect(screen.queryByRole('region', { name: 'Para anunciar' })).not.toBeInTheDocument()
  expect(screen.queryByText('Você pode anunciar.')).not.toBeInTheDocument()

  await waitFor(() => expect(responder).not.toBeNull())
  await act(async () => { responder!() })
  expect(await screen.findByText('Confirme seu e-mail para anunciar')).toBeInTheDocument()
  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  expect(screen.getByRole('button', { name: 'Reenviar confirmação' })).toBeInTheDocument()
})

test('sem usuário na sessão: esqueleto com role=status, sem "Carregando..." solto', () => {
  server.use(http.get('*/api/me', () => HttpResponse.json(full())))
  useAuthStore.getState().logout()
  renderPage()

  expect(screen.getByRole('status', { name: 'Carregando sua conta' })).toBeInTheDocument()
  expect(screen.queryByText('Carregando...')).not.toBeInTheDocument()
})

test('/me falhou: avisa, não deixa salvar e tenta de novo', async () => {
  login(full())
  server.use(http.get('*/api/me', () => HttpResponse.error()))
  renderPage()

  expect(await screen.findByText('Não foi possível carregar seus dados agora.')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Salvar dados' })).toBeDisabled()

  server.use(http.get('*/api/me', () => HttpResponse.json(full())))
  await userEvent.click(screen.getByRole('button', { name: 'Tentar de novo' }))
  await waitFor(() => expect(screen.getByRole('button', { name: 'Salvar dados' })).toBeEnabled())
  expect(screen.queryByText('Não foi possível carregar seus dados agora.')).not.toBeInTheDocument()
})

// --- Critério 4: erros do perfil ---

test('nome vazio: o erro da API aparece no campo do nome', async () => {
  login(full())
  server.use(http.patch('*/api/me', () =>
    HttpResponse.json({ error: 'informe seu nome', field: 'name' }, { status: 400 })))
  await openPage()

  await userEvent.clear(screen.getByLabelText('Nome'))
  await userEvent.click(screen.getByRole('button', { name: 'Salvar dados' }))

  const field = screen.getByLabelText('Nome')
  expect(await screen.findByRole('alert')).toHaveTextContent('informe seu nome')
  expect(field).toHaveAccessibleDescription('informe seu nome')
  expect(field).toHaveAttribute('aria-invalid', 'true')
  expect(useAuthStore.getState().user?.name).toBe('Ana Souza')
})

test('sem telefone nem WhatsApp: o erro da API aparece no campo do telefone', async () => {
  login(full())
  server.use(http.patch('*/api/me', () =>
    HttpResponse.json({ error: 'informe um telefone ou WhatsApp', field: 'phone' }, { status: 400 })))
  await openPage()

  await userEvent.clear(screen.getByLabelText('Telefone'))
  await userEvent.clear(screen.getByLabelText('WhatsApp'))
  await userEvent.click(screen.getByRole('button', { name: 'Salvar dados' }))

  expect(await screen.findByText('informe um telefone ou WhatsApp')).toBeInTheDocument()
  expect(screen.getByLabelText('Telefone')).toHaveAccessibleDescription('informe um telefone ou WhatsApp')
  expect(screen.getByLabelText('Nome')).not.toHaveAttribute('aria-invalid', 'true')
})

test.each([
  ['Nome', 'name', 'o nome precisa ter de 2 a 80 caracteres'],
  ['Telefone', 'phone', 'informe o telefone com DDD (10 ou 11 dígitos)'],
  ['WhatsApp', 'whatsapp', 'informe o telefone com DDD (10 ou 11 dígitos)'],
  ['Complemento (opcional)', 'complement', 'o complemento pode ter até 100 caracteres'],
])('recusa da API em %s aparece junto desse campo e só dele', async (label, field, message) => {
  login(full())
  server.use(http.patch('*/api/me', () => HttpResponse.json({ error: message, field }, { status: 400 })))
  await openPage()

  await userEvent.click(screen.getByRole('button', { name: 'Salvar dados' }))

  expect(await screen.findByRole('alert')).toHaveTextContent(message)
  expect(screen.getAllByRole('alert')).toHaveLength(1)
  expect(screen.getByLabelText(label)).toHaveAccessibleDescription(message)
  expect(screen.getByLabelText(label)).toHaveAttribute('aria-invalid', 'true')
  for (const other of ['Nome', 'Telefone', 'WhatsApp', 'Complemento (opcional)'].filter(l => l !== label)) {
    expect(screen.getByLabelText(other)).not.toHaveAttribute('aria-invalid', 'true')
  }
  expect(screen.getByLabelText(label)).toHaveValue(label === 'Nome' ? 'Ana Souza' : label === 'Telefone' ? '(11) 99999-0000'
    : label === 'WhatsApp' ? '(11) 98888-7777' : 'Bloco B') // o que a pessoa digitou fica
})

test('recusa de um campo que a tela não tem vai para o aviso geral do formulário', async () => {
  login(full())
  server.use(http.patch('*/api/me', () => HttpResponse.json({ error: 'endereço incompleto', field: 'address' }, { status: 400 })))
  await openPage()

  await userEvent.click(screen.getByRole('button', { name: 'Salvar dados' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('endereço incompleto')
  expect(screen.getByLabelText('Nome')).not.toHaveAttribute('aria-invalid', 'true')
})

// --- Critério 6: trocar a senha ---

async function changePassword(current: string, next: string, confirm = next) {
  await userEvent.type(screen.getByLabelText('Senha atual'), current)
  await userEvent.type(screen.getByLabelText('Nova senha'), next)
  if (confirm) await userEvent.type(screen.getByLabelText('Confirmar senha'), confirm)
  await userEvent.click(screen.getByRole('button', { name: 'Trocar senha' }))
}

test('troca a senha, grava os tokens novos na sessão e limpa o formulário', async () => {
  login(full())
  let body: unknown
  server.use(http.post('*/api/me/password', async ({ request }) => {
    body = await request.json()
    return HttpResponse.json({ access_token: 'novo-a', refresh_token: 'novo-r' })
  }))
  await openPage('seguranca')

  await changePassword('senhaantiga1', 'senhanova123')

  expect(await screen.findByText('Senha alterada. Os outros aparelhos saem da conta em até 15 minutos.')).toBeInTheDocument()
  expect(body).toEqual({ current_password: 'senhaantiga1', password: 'senhanova123' })
  expect(useAuthStore.getState().tokens).toEqual({ access_token: 'novo-a', refresh_token: 'novo-r' })
  expect(useAuthStore.getState().user?.name).toBe('Ana Souza')
  expect(screen.getByLabelText('Senha atual')).toHaveValue('')
  expect(screen.getByLabelText('Nova senha')).toHaveValue('')
  expect(screen.getByLabelText('Confirmar senha')).toHaveValue('')
})

test('senha nova curta: o foco vai ao campo da nova senha; confirmação diferente: ao da confirmação', async () => {
  login(full())
  await openPage('seguranca')

  await changePassword('senhaantiga1', 'curta')
  expect(screen.getByLabelText('Nova senha')).toHaveFocus()

  await userEvent.clear(screen.getByLabelText('Nova senha'))
  await userEvent.clear(screen.getByLabelText('Confirmar senha'))
  await userEvent.type(screen.getByLabelText('Nova senha'), 'senhanova123')
  await userEvent.type(screen.getByLabelText('Confirmar senha'), 'outrasenha123')
  await userEvent.click(screen.getByRole('button', { name: 'Trocar senha' }))
  expect(screen.getByLabelText('Confirmar senha')).toHaveFocus()
})

test('senha atual errada: o erro aparece no campo da senha atual', async () => {
  login(full())
  server.use(http.post('*/api/me/password', () =>
    HttpResponse.json({ error: 'senha atual incorreta', field: 'current_password' }, { status: 400 })))
  await openPage('seguranca')

  await changePassword('errada', 'senhanova123')

  expect(await screen.findByRole('alert')).toHaveTextContent('senha atual incorreta')
  expect(screen.getByLabelText('Senha atual')).toHaveAccessibleDescription('senha atual incorreta')
  expect(screen.getByLabelText('Nova senha')).not.toHaveAttribute('aria-invalid', 'true')
  expect(useAuthStore.getState().tokens).toEqual({ access_token: 'a', refresh_token: 'r' })
})

test('recusa da API para a senha nova aparece no campo da senha nova', async () => {
  login(full())
  server.use(http.post('*/api/me/password', () =>
    HttpResponse.json({ error: 'a senha é muito comum', field: 'password' }, { status: 400 })))
  await openPage('seguranca')

  await changePassword('senhaantiga1', 'senhanova123')

  expect(await screen.findByText('a senha é muito comum')).toBeInTheDocument()
  expect(screen.getByLabelText('Nova senha')).toHaveAccessibleDescription(/a senha é muito comum/)
  expect(screen.getByLabelText('Senha atual')).toHaveValue('senhaantiga1')
})

test('senha nova curta ou confirmação diferente não envia e mostra o erro junto ao campo', async () => {
  login(full())
  let calls = 0
  server.use(http.post('*/api/me/password', () => { calls++; return HttpResponse.json({ access_token: 'x', refresh_token: 'y' }) }))
  await openPage('seguranca')

  // Sem interação ainda: orientação visível, nenhum erro.
  expect(screen.getByLabelText('Nova senha')).toHaveAccessibleDescription(/Pelo menos 8 caracteres/)
  expect(screen.getByLabelText('Nova senha')).not.toHaveAttribute('aria-invalid')

  await changePassword('senhaantiga1', '1234567', 'outra')
  expect(screen.getByLabelText('Nova senha')).toHaveAccessibleDescription(/A senha precisa ter ao menos 8 caracteres/)
  expect(screen.getByLabelText('Confirmar senha')).toHaveAccessibleDescription('As senhas não são iguais')
  expect(calls).toBe(0)
})

test('72 caracteres com acento (73 bytes) não envia, como a API', async () => {
  login(full())
  let calls = 0
  server.use(http.post('*/api/me/password', () => { calls++; return HttpResponse.json({ access_token: 'x', refresh_token: 'y' }) }))
  await openPage('seguranca')

  await changePassword('senhaantiga1', 'a'.repeat(71) + 'ç')
  expect(screen.getByLabelText('Nova senha')).toHaveAccessibleDescription(/no máximo 72 caracteres/)
  expect(calls).toBe(0)
})

test('o 429 da troca de senha mostra a mensagem da API', async () => {
  login(full())
  server.use(http.post('*/api/me/password', () =>
    HttpResponse.json({ error: 'Muitas tentativas. Tente de novo em 15 minutos.' }, { status: 429 })))
  await openPage('seguranca')

  await changePassword('errada', 'senhanova123')

  expect(await screen.findByText('Muitas tentativas. Tente de novo em 15 minutos.')).toBeInTheDocument()
})

// --- Acesso ---

test('/account pede login', async () => {
  render(
    <MemoryRouter initialEntries={['/account']}>
      <Routes>
        <Route path="/account" element={<RequireAuth><AccountPage /></RequireAuth>} />
        <Route path="/login" element={<p>tela de login</p>} />
      </Routes>
    </MemoryRouter>,
  )

  expect(screen.getByText('tela de login')).toBeInTheDocument()
})

test('os campos de senha ficam travados enquanto envia', async () => {
  login(full())
  let responder: (() => void) | null = null
  server.use(http.post('*/api/me/password', () => new Promise<Response>(resolve => {
    responder = () => resolve(HttpResponse.json({ access_token: 'novo-a', refresh_token: 'novo-r' }))
  })))
  await openPage('seguranca')

  await changePassword('senhaantiga1', 'senhanova123')

  await waitFor(() => expect(screen.getByLabelText('Senha atual')).toBeDisabled())
  expect(screen.getByLabelText('Nova senha')).toBeDisabled()
  responder!()
  expect(await screen.findByRole('status')).toHaveTextContent('Senha alterada.')
  expect(screen.getByLabelText('Senha atual')).toBeEnabled()
})

// --- Apagar a conta ---

function renderWithLogin() {
  render(
    <MemoryRouter initialEntries={['/account']}>
      <Routes>
        <Route path="/account" element={<RequireAuth><AccountPage /></RequireAuth>} />
        <Route path="/login" element={<LoginPage />} />
      </Routes>
    </MemoryRouter>,
  )
}

const deleteForm = () => within(screen.getByRole('form', { name: 'Apagar minha conta' }))

async function fillDelete(password: string, confirmation: string) {
  const f = deleteForm()
  await userEvent.type(f.getByLabelText('Sua senha'), password)
  await userEvent.type(f.getByLabelText('Digite APAGAR para confirmar'), confirmation)
  await userEvent.click(f.getByRole('button', { name: 'Apagar minha conta' }))
}

async function openWithLogin() {
  login(full())
  renderWithLogin()
  await waitFor(() => expect(screen.getByRole('button', { name: 'Salvar dados' })).toBeEnabled())
  await userEvent.click(screen.getByRole('tab', { name: 'Privacidade' }))
  await screen.findByRole('form', { name: 'Apagar minha conta' })
}

test('apagar a conta: envia e-mail, senha e APAGAR, encerra a sessão e avisa no login', async () => {
  let body: unknown
  server.use(http.post('*/api/auth/delete-account', async ({ request }) => {
    body = await request.json()
    return new HttpResponse(null, { status: 204 })
  }))
  await openWithLogin()

  await fillDelete('senha123', 'APAGAR')

  expect(await screen.findByRole('heading', { name: 'Entrar' })).toBeInTheDocument()
  expect(screen.getByRole('status')).toHaveTextContent('Sua conta foi apagada.')
  expect(body).toEqual({ email: 'ana@example.com', password: 'senha123', confirmation: 'APAGAR' })
  expect(useAuthStore.getState().tokens).toBeNull()
  expect(useAuthStore.getState().user).toBeNull()
})

test('apagar a conta: senha errada (401) mostra a recusa e mantém a sessão', async () => {
  server.use(http.post('*/api/auth/delete-account', () =>
    HttpResponse.json({ error: 'e-mail ou senha incorretos' }, { status: 401 })))
  await openWithLogin()

  await fillDelete('errada', 'APAGAR')

  expect(await deleteForm().findByRole('alert')).toHaveTextContent('e-mail ou senha incorretos')
  expect(useAuthStore.getState().tokens).not.toBeNull()
  expect(screen.queryByRole('heading', { name: 'Entrar' })).not.toBeInTheDocument()
})

test('apagar a conta: confirmação errada não chama a API', async () => {
  await openWithLogin()

  await fillDelete('senha123', 'apagar tudo')

  expect(await deleteForm().findByRole('alert')).toHaveTextContent('Digite APAGAR para confirmar')
  expect(useAuthStore.getState().tokens).not.toBeNull()
})

test('apagar a conta: o 400 do servidor aparece junto do campo', async () => {
  server.use(http.post('*/api/auth/delete-account', () =>
    HttpResponse.json({ error: 'Digite APAGAR para confirmar', field: 'confirmation' }, { status: 400 })))
  await openWithLogin()

  await fillDelete('senha123', 'APAGAR')

  expect(await deleteForm().findByRole('alert')).toHaveTextContent('Digite APAGAR para confirmar')
  expect(useAuthStore.getState().tokens).not.toBeNull()
})

test('apagar a conta: último admin (409) mostra a mensagem do servidor', async () => {
  const msg = 'Não dá para apagar a conta do último admin. Promova outra conta antes.'
  server.use(http.post('*/api/auth/delete-account', () => HttpResponse.json({ error: msg }, { status: 409 })))
  await openWithLogin()

  await fillDelete('senha123', 'APAGAR')

  expect(await deleteForm().findByRole('alert')).toHaveTextContent(msg)
  expect(useAuthStore.getState().tokens).not.toBeNull()
})

test('apagar a conta: o botão fica desabilitado enquanto envia', async () => {
  let release: () => void = () => {}
  const gate = new Promise<void>(r => { release = r })
  server.use(http.post('*/api/auth/delete-account', async () => {
    await gate
    return new HttpResponse(null, { status: 204 })
  }))
  await openWithLogin()

  await fillDelete('senha123', 'APAGAR')

  expect(await deleteForm().findByRole('button', { name: 'Apagando...' })).toBeDisabled()
  release()
  expect(await screen.findByRole('heading', { name: 'Entrar' })).toBeInTheDocument()
})

test('telefone antigo fora da regra aparece intacto e, sem edição, é enviado intacto', async () => {
  login(full({ phone: '119999900001', whatsapp: '' }))
  let body: unknown
  server.use(http.patch('*/api/me', async ({ request }) => { body = await request.json(); return HttpResponse.json(full()) }))
  renderPage()
  await waitFor(() => expect(screen.getByRole('button', { name: 'Salvar dados' })).toBeEnabled())
  expect(screen.getByLabelText('Telefone')).toHaveValue('119999900001')
  await userEvent.click(screen.getByRole('button', { name: 'Salvar dados' }))
  await screen.findByText('Dados salvos.')
  expect(body).toMatchObject({ phone: '119999900001', whatsapp: '' })
})

test('depois de trocar a senha, os campos limpos não mostram erro nem ficam em texto claro', async () => {
  login(full())
  server.use(http.post('*/api/me/password', () => HttpResponse.json({ access_token: 'novo-a', refresh_token: 'novo-r' })))
  await openPage('seguranca')
  await userEvent.click(within(screen.getByRole('form', { name: 'Trocar senha' })).getByRole('button', { name: 'Mostrar senha: Nova senha' }))
  expect(screen.getByLabelText('Nova senha')).toHaveAttribute('type', 'text')
  await changePassword('senhaantiga1', 'senhanova123')
  expect(await screen.findByText(/Senha alterada/)).toBeInTheDocument()

  expect(screen.getByLabelText('Nova senha')).not.toHaveAttribute('aria-invalid')
  expect(screen.getByLabelText('Confirmar senha')).not.toHaveAttribute('aria-invalid')
  expect(screen.getByLabelText('Nova senha')).toHaveAttribute('type', 'password')
  expect(screen.queryAllByRole('button', { name: /^Mostrar senha/, pressed: true })).toHaveLength(0)
})

test('os campos de senha da página não repetem ids', async () => {
  login(full())
  await openPage('seguranca')
  const ids = [...document.querySelectorAll('[id]')].map(e => e.id)
  expect(ids.filter((id, i) => ids.indexOf(id) !== i)).toEqual([])
})

// --- Alterações não salvas ao trocar de aba ---

test('sem alterações, trocar de aba é direto, sem diálogo', async () => {
  login(full())
  await openPage()
  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  expect(screen.getByRole('tab', { name: 'Segurança' })).toHaveAttribute('aria-selected', 'true')
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('campo alterado e voltado ao valor salvo não conta como alteração', async () => {
  login(full())
  await openPage()
  const name = screen.getByLabelText('Nome')
  await userEvent.type(name, 'x')
  await userEvent.type(name, '{backspace}')
  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('com formulário alterado, cancelar mantém a aba e o que foi digitado', async () => {
  login(full())
  await openPage()
  await userEvent.type(screen.getByLabelText('Nome'), ' Maria')
  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  expect(screen.getByRole('dialog', { name: 'Descartar alterações?' })).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Cancelar' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(screen.getByRole('tab', { name: 'Seus dados' })).toHaveAttribute('aria-selected', 'true')
  expect(screen.getByLabelText('Nome')).toHaveValue('Ana Souza Maria')
})

test('descartar troca de aba e perde as alterações', async () => {
  login(full())
  await openPage()
  await userEvent.type(screen.getByLabelText('Nome'), ' Maria')
  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  await userEvent.click(screen.getByRole('button', { name: 'Descartar e trocar' }))
  expect(screen.getByRole('tab', { name: 'Segurança' })).toHaveAttribute('aria-selected', 'true')
  await userEvent.click(screen.getByRole('tab', { name: 'Seus dados' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(screen.getByLabelText('Nome')).toHaveValue('Ana Souza')
})

test('descartar leva o foco à aba nova; cancelar deixa na aba ativa', async () => {
  login(full())
  await openPage()
  await userEvent.type(screen.getByLabelText('Nome'), ' Maria')
  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  await userEvent.click(screen.getByRole('button', { name: 'Cancelar' }))
  expect(screen.getByRole('tab', { name: 'Seus dados' })).toHaveFocus()
  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  await userEvent.click(screen.getByRole('button', { name: 'Descartar e trocar' }))
  expect(screen.getByRole('tab', { name: 'Segurança' })).toHaveFocus()
})

test('senha digitada pede confirmação e não volta ao retornar à aba', async () => {
  login(full())
  await openPage('seguranca')
  await userEvent.type(screen.getByLabelText('Senha atual'), 'segredo123')
  await userEvent.click(screen.getByRole('tab', { name: 'Privacidade' }))
  expect(screen.getByRole('dialog')).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Descartar e trocar' }))
  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(screen.getByLabelText('Senha atual')).toHaveValue('')
})

test('depois de salvar, trocar de aba é direto', async () => {
  login(full())
  server.use(http.patch('*/api/me', async ({ request }) => HttpResponse.json(full({ ...(await request.json() as object) }))))
  await openPage()
  await userEvent.type(screen.getByLabelText('Nome'), ' Maria')
  await userEvent.click(screen.getByRole('button', { name: 'Salvar dados' }))
  await screen.findByText('Dados salvos.')
  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('formulário de endereço e de e-mail alterados também pedem confirmação', async () => {
  login(full())
  await openPage()
  await userEvent.type(screen.getByLabelText('Número'), '9')
  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  expect(screen.getByRole('dialog')).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Descartar e trocar' }))
  await userEvent.type(screen.getByLabelText('Novo e-mail'), 'a@b.com')
  await userEvent.click(screen.getByRole('tab', { name: 'Privacidade' }))
  expect(screen.getByRole('dialog')).toBeInTheDocument()
})

// --- Achados da revisão ---

test('?aba= inválido cai na âncora antiga, como diz o comentário', async () => {
  login(full())
  renderAt(<AccountPage />, { route: '/account?aba=foo#apagar', path: '/account' })
  expect(await screen.findByRole('tab', { name: 'Privacidade', selected: true })).toBeInTheDocument()
})

test('com formulário alterado, recarregar ou fechar a página pede confirmação do navegador', async () => {
  login(full())
  await openPage()
  const limpo = new Event('beforeunload', { cancelable: true })
  window.dispatchEvent(limpo)
  expect(limpo.defaultPrevented).toBe(false)

  await userEvent.type(screen.getByLabelText('Nome'), ' Maria')
  const sujo = new Event('beforeunload', { cancelable: true })
  window.dispatchEvent(sujo)
  expect(sujo.defaultPrevented).toBe(true)
})

test('o diálogo fecha quando a aba muda por outro caminho (voltar do navegador)', async () => {
  login(full())
  render(
    <MemoryRouter initialEntries={['/account?aba=seguranca', '/account']} initialIndex={1}>
      <BackButton />
      <Routes><Route path="/account" element={<AccountPage />} /></Routes>
    </MemoryRouter>,
  )
  await waitFor(() => expect(screen.getByRole('button', { name: 'Salvar dados' })).toBeEnabled())
  await userEvent.type(screen.getByLabelText('Nome'), ' Maria')
  await userEvent.click(screen.getByRole('tab', { name: 'Privacidade' }))
  expect(screen.getByRole('dialog')).toBeInTheDocument()
  act(() => { screen.getByRole('button', { name: 'voltar do navegador' }).click() })
  expect(await screen.findByRole('tab', { name: 'Segurança', selected: true })).toBeInTheDocument()
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('o diálogo não reabre ao voltar à aba de origem (voltar e avançar no histórico)', async () => {
  login(full())
  function Nav() {
    const navigate = useNavigate()
    return <>
      <button type="button" onClick={() => navigate(-1)}>voltar do navegador</button>
      <button type="button" onClick={() => navigate(1)}>avançar do navegador</button>
    </>
  }
  render(
    <MemoryRouter initialEntries={['/account?aba=seguranca', '/account']} initialIndex={1}>
      <Nav />
      <Routes><Route path="/account" element={<AccountPage />} /></Routes>
    </MemoryRouter>,
  )
  await waitFor(() => expect(screen.getByRole('button', { name: 'Salvar dados' })).toBeEnabled())
  await userEvent.type(screen.getByLabelText('Nome'), ' Maria')
  await userEvent.click(screen.getByRole('tab', { name: 'Privacidade' }))
  expect(screen.getByRole('dialog')).toBeInTheDocument()
  act(() => { screen.getByRole('button', { name: 'voltar do navegador' }).click() })
  expect(await screen.findByRole('tab', { name: 'Segurança', selected: true })).toBeInTheDocument()
  act(() => { screen.getByRole('button', { name: 'avançar do navegador' }).click() })
  expect(await screen.findByRole('tab', { name: 'Seus dados', selected: true })).toBeInTheDocument()
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('seta com formulário alterado não move o foco para a aba de destino; cancelar devolve o foco à aba ativa', async () => {
  login(full())
  await openPage()
  await userEvent.type(screen.getByLabelText('Nome'), ' Maria')
  const tab = (n: string) => screen.getByRole('tab', { name: n })
  tab('Seus dados').focus()
  await userEvent.keyboard('{ArrowRight}')
  expect(screen.getByRole('dialog')).toBeInTheDocument()
  expect(tab('Segurança')).not.toHaveFocus()
  await userEvent.click(screen.getByRole('button', { name: 'Cancelar' }))
  expect(tab('Seus dados')).toHaveFocus()
})

test('o registro de alterações vale já no clique seguinte, sem esperar', async () => {
  login(full())
  await openPage()
  fireEvent.change(screen.getByLabelText('Nome'), { target: { value: 'Outro nome' } })
  fireEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  expect(screen.getByRole('dialog')).toBeInTheDocument()
})

test('a rua editada conta como alteração mesmo depois de apagar o CEP', async () => {
  login(full())
  await openPage()
  await userEvent.type(screen.getByLabelText('Rua'), 'Rua Nova')
  await userEvent.click(screen.getByRole('tab', { name: 'Segurança' }))
  expect(screen.getByRole('dialog')).toBeInTheDocument()
})
