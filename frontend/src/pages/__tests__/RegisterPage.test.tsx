import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import RegisterPage from '../RegisterPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeMe } from '../../test/fixtures'

beforeEach(() => {
  server.use(
    http.get('https://viacep.com.br/ws/07190000/json/', () =>
      HttpResponse.json({ cep: '07190-000', logradouro: 'Rua A', bairro: 'Cecap', localidade: 'Guarulhos', uf: 'SP' })),
  )
})

const ACCEPT_LABEL = /Li e aceito os Termos de uso e a Política de privacidade/
const AGE_LABEL = 'Tenho 18 anos ou mais'

async function fillForm() {
  await userEvent.type(screen.getByLabelText('Nome'), 'Ana')
  await userEvent.type(screen.getByLabelText('E-mail'), 'ana@example.com')
  await userEvent.type(screen.getByLabelText('Senha'), 'senha123')
  await userEvent.type(screen.getByLabelText('Confirmar senha'), 'senha123')
  await userEvent.type(screen.getByLabelText('Telefone'), '11999990000')
  await userEvent.type(screen.getByLabelText('CEP'), '07190000')
  expect(await screen.findByDisplayValue('Rua A')).toBeInTheDocument() // preenchido pelo ViaCEP
  await userEvent.type(screen.getByLabelText('Número'), '10')
  await userEvent.click(screen.getByLabelText(ACCEPT_LABEL))
  await userEvent.click(screen.getByLabelText(AGE_LABEL))
}

test('envia payload em snake_case e mostra 409 de e-mail duplicado', async () => {
  let payload: Record<string, unknown> = {}
  server.use(http.post('*/api/auth/register', async ({ request }) => {
    payload = (await request.json()) as Record<string, unknown>
    return HttpResponse.json({ error: 'e-mail já cadastrado' }, { status: 409 })
  }))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })

  await fillForm()
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(await screen.findByText('e-mail já cadastrado')).toBeInTheDocument()
  expect(payload).toMatchObject({ email: 'ana@example.com', cep: '07190000', city: 'Guarulhos', number: '10' })
  expect(payload).not.toHaveProperty('condominium_id')
})

test('o cadastro não tem condomínio, bloco nem apartamento; o complemento segue opcional', () => {
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  expect(screen.queryByLabelText(/Condomínio/)).not.toBeInTheDocument()
  expect(screen.queryByLabelText('Bloco')).not.toBeInTheDocument()
  expect(screen.queryByLabelText('Apartamento')).not.toBeInTheDocument()
  expect(screen.getByLabelText('Complemento')).not.toBeRequired()
})

test('o bairro é opcional: CEP sem bairro vale a cidade toda', () => {
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  expect(screen.getByLabelText('Bairro')).not.toBeRequired()
  expect(screen.getByText('CEP sem bairro? Deixe em branco: vale a cidade toda.')).toBeInTheDocument()
})

const tokens = { access_token: 'a', refresh_token: 'r' }

function mockRegisterOk() {
  server.use(
    http.post('*/api/auth/register', () => HttpResponse.json(tokens, { status: 201 })),
    http.get('*/api/me', () => HttpResponse.json(makeMe())),
  )
}

test('o cadastro não tem campo de boleto', () => {
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  expect(screen.queryByLabelText('Selecionar boleto')).not.toBeInTheDocument()
  expect(screen.queryByText(/boleto/i)).not.toBeInTheDocument()
})

test('cadastro cria a conta, vai para a home e não chama /me/verification', async () => {
  mockRegisterOk() // sem handler para /me/verification: onUnhandledFrame 'error' derrubaria o teste
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })

  await fillForm()
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(await screen.findByText('outra página: /')).toBeInTheDocument()
})

test('mostra a mensagem do 429 de muitas tentativas', async () => {
  server.use(http.post('*/api/auth/register', () =>
    HttpResponse.json({ error: 'Muitas tentativas. Tente de novo em 5 minutos.' }, { status: 429 })))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })

  await fillForm()
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(await screen.findByText('Muitas tentativas. Tente de novo em 5 minutos.')).toBeInTheDocument()
})

// --- Recusas da API junto do campo ---

const phoneMessage = 'informe o telefone com DDD (10 ou 11 dígitos)'

test.each([
  ['Nome', 'name', 'o nome precisa ter de 2 a 80 caracteres'],
  ['Telefone', 'phone', phoneMessage],
  ['WhatsApp (opcional)', 'whatsapp', phoneMessage],
  ['Complemento', 'complement', 'o complemento pode ter até 100 caracteres'],
])('recusa da API em %s aparece junto desse campo e só dele', async (label, field, message) => {
  server.use(http.post('*/api/auth/register', () => HttpResponse.json({ error: message, field }, { status: 400 })))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })

  await fillForm()
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(await screen.findByRole('alert')).toHaveTextContent(message)
  expect(screen.getAllByRole('alert')).toHaveLength(1)
  expect(screen.getByLabelText(label)).toHaveAccessibleDescription(message)
  expect(screen.getByLabelText(label)).toHaveAttribute('aria-invalid', 'true')
  expect(screen.getByLabelText('E-mail')).not.toHaveAttribute('aria-invalid', 'true')
  expect(screen.getByLabelText('Nome')).toHaveValue('Ana') // o que a pessoa digitou fica
  expect(screen.getByRole('button', { name: 'Criar conta' })).toBeEnabled()
})

test('recusa do CEP fica junto do campo', async () => {
  server.use(http.post('*/api/auth/register', () =>
    HttpResponse.json({ error: 'CEP não encontrado', field: 'cep' }, { status: 400 })))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })

  await fillForm()
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(await screen.findByLabelText('CEP')).toHaveAccessibleDescription('CEP não encontrado')
})

test('recusa sem campo (e-mail repetido, 429) fica na mensagem geral e não marca campo', async () => {
  server.use(http.post('*/api/auth/register', () => HttpResponse.json({ error: 'e-mail já cadastrado' }, { status: 409 })))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })

  await fillForm()
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('e-mail já cadastrado')
  expect(document.querySelector('[aria-invalid="true"]')).toBeNull()
})

test('a recusa de um campo some ao enviar de novo', async () => {
  let calls = 0
  server.use(http.post('*/api/auth/register', () => {
    calls++
    return calls === 1
      ? HttpResponse.json({ error: phoneMessage, field: 'phone' }, { status: 400 })
      : HttpResponse.json(tokens, { status: 201 })
  }), http.get('*/api/me', () => HttpResponse.json(makeMe())))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })

  await fillForm()
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))
  expect(await screen.findByLabelText('Telefone')).toHaveAccessibleDescription(phoneMessage)

  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(await screen.findByText('outra página: /')).toBeInTheDocument()
})

test('telefone sem DDD é avisado no app, sem gastar uma tentativa de cadastro', async () => {
  let calls = 0
  server.use(http.post('*/api/auth/register', () => { calls++; return HttpResponse.json(tokens, { status: 201 }) }))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })

  await fillForm()
  await userEvent.clear(screen.getByLabelText('Telefone'))
  await userEvent.type(screen.getByLabelText('Telefone'), '999990000')
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(screen.getByLabelText('Telefone')).toHaveAccessibleDescription('Informe o telefone com DDD (10 ou 11 dígitos).')
  expect(calls).toBe(0)
})

test('nome e complemento têm o limite do backend no campo', () => {
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  expect(screen.getByLabelText('Nome')).toHaveAttribute('maxLength', '80')
  expect(screen.getByLabelText('Complemento')).toHaveAttribute('maxLength', '100')
})

test('as duas caixas do aceite começam desmarcadas e o payload leva a versão e a idade', async () => {
  let payload: Record<string, unknown> = {}
  server.use(
    http.post('*/api/auth/register', async ({ request }) => {
      payload = (await request.json()) as Record<string, unknown>
      return HttpResponse.json(tokens, { status: 201 })
    }),
    http.get('*/api/me', () => HttpResponse.json(makeMe())),
  )
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  expect(screen.getByLabelText(ACCEPT_LABEL)).not.toBeChecked()
  expect(screen.getByLabelText(AGE_LABEL)).not.toBeChecked()

  await fillForm()
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(await screen.findByText('outra página: /')).toBeInTheDocument()
  expect(payload).toMatchObject({ terms_version: '2026-11-26', age_confirmed: true })
})

test.each([
  ['os termos', ACCEPT_LABEL, 'Aceite os Termos de uso e a Política de privacidade para criar a conta.'],
  ['a idade', AGE_LABEL, 'Confirme que você tem 18 anos ou mais.'],
])('sem marcar %s não envia e avisa junto da caixa', async (_n, label, message) => {
  let calls = 0
  server.use(http.post('*/api/auth/register', () => { calls++; return HttpResponse.json(tokens, { status: 201 }) }))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  await fillForm()
  await userEvent.click(screen.getByLabelText(label))
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(await screen.findByText(message)).toBeInTheDocument()
  expect(screen.getByLabelText(label)).toHaveAttribute('aria-invalid', 'true')
  expect(calls).toBe(0)
})

test.each([
  ['terms', ACCEPT_LABEL, 'os termos foram atualizados; recarregue a página e aceite de novo'],
  ['age', AGE_LABEL, 'é preciso ter 18 anos ou mais'],
])('o erro %s da API aparece junto da caixa', async (field, label, message) => {
  server.use(http.post('*/api/auth/register', () => HttpResponse.json({ error: message, field }, { status: 400 })))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  await fillForm()
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(await screen.findByText(message)).toBeInTheDocument()
  expect(screen.getByLabelText(label)).toHaveAttribute('aria-invalid', 'true')
  expect(screen.getAllByText(message)).toHaveLength(1) // não repete na mensagem geral
})

test('os links da caixa abrem os Termos e a Política em nova aba', () => {
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  const form = screen.getByLabelText(ACCEPT_LABEL).closest('div') as HTMLElement
  for (const [name, href] of [['Termos de uso', '/termos'], ['Política de privacidade', '/privacidade']]) {
    const link = within(form).getByRole('link', { name })
    expect(link).toHaveAttribute('href', href)
    expect(link).toHaveAttribute('target', '_blank')
    expect(link).toHaveAttribute('rel', expect.stringContaining('noopener'))
  }
})

test('explica por que o CEP é pedido e o que a conta libera, sem prometer segurança absoluta', () => {
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })

  expect(screen.getByRole('complementary', { name: 'Sobre a conta' })).toHaveTextContent('Por que pedimos o CEP')
  expect(screen.getByText(/Pedimos o CEP para descobrir o seu bairro/)).toBeInTheDocument()
  expect(document.body.textContent).not.toMatch(/100% seguro/i)
})

test('a regra da senha é orientação sem erro antes da interação e muda ao digitar', async () => {
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  const senha = screen.getByLabelText('Senha')
  expect(senha).toHaveAccessibleDescription(/Pelo menos 8 caracteres/)
  expect(senha).not.toHaveAttribute('aria-invalid')
  expect(screen.getByText('Pelo menos 8 caracteres').closest('li')).toHaveTextContent('Não atende')
  await userEvent.type(senha, 'senha123')
  expect(screen.getByText('Pelo menos 8 caracteres').closest('li')).toHaveTextContent('Atende')
  expect(senha).not.toHaveAttribute('aria-invalid')
})

test('senha de 7 caracteres ou confirmação diferente não envia e mostra o erro nos campos', async () => {
  let calls = 0
  server.use(http.post('*/api/auth/register', () => { calls++; return HttpResponse.json({}, { status: 201 }) }))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  await fillForm()
  await userEvent.clear(screen.getByLabelText('Senha'))
  await userEvent.type(screen.getByLabelText('Senha'), '1234567')
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(screen.getByLabelText('Senha')).toHaveAccessibleDescription(/A senha precisa ter ao menos 8 caracteres/)
  expect(screen.getByLabelText('Confirmar senha')).toHaveAccessibleDescription('As senhas não são iguais')
  expect(calls).toBe(0)
})

test.each([[8, true], [72, true], [73, false]])('senha de %i caracteres: envia = %s, sem mandar a confirmação', async (n, sends) => {
  let payload: Record<string, unknown> | undefined
  server.use(http.post('*/api/auth/register', async ({ request }) => {
    payload = (await request.json()) as Record<string, unknown>
    return HttpResponse.json({ error: 'e-mail já cadastrado' }, { status: 409 })
  }))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  await fillForm()
  const senha = 'a'.repeat(n)
  await userEvent.clear(screen.getByLabelText('Senha'))
  await userEvent.type(screen.getByLabelText('Senha'), senha)
  await userEvent.clear(screen.getByLabelText('Confirmar senha'))
  await userEvent.type(screen.getByLabelText('Confirmar senha'), senha)
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  if (sends) {
    expect(await screen.findByText('e-mail já cadastrado')).toBeInTheDocument()
    expect(payload?.password).toBe(senha)
    expect(payload).not.toHaveProperty('password_confirmation')
    expect(payload).not.toHaveProperty('confirm_password')
    expect(Object.values(payload ?? {}).filter(v => v === senha)).toHaveLength(1)
  } else {
    expect(screen.getByLabelText('Senha')).toHaveAccessibleDescription(/no máximo 72 caracteres/)
    expect(payload).toBeUndefined()
  }
})

test('recusa da API para a senha aparece no campo da senha', async () => {
  server.use(http.post('*/api/auth/register', () =>
    HttpResponse.json({ error: 'senha fraca', field: 'password' }, { status: 400 })))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  await fillForm()
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(await screen.findByText('senha fraca')).toBeInTheDocument()
  expect(screen.getByLabelText('Senha')).toHaveAccessibleDescription(/senha fraca/)
})

test('a recusa da API para a senha some ao editar a senha, sem esperar novo envio', async () => {
  server.use(http.post('*/api/auth/register', () =>
    HttpResponse.json({ error: 'senha fraca', field: 'password' }, { status: 400 })))
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  await fillForm()
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))
  expect(await screen.findByText('senha fraca')).toBeInTheDocument()

  await userEvent.type(screen.getByLabelText('Senha'), '9')

  expect(screen.queryByText('senha fraca')).toBeNull()
  expect(screen.getByLabelText('Senha')).not.toHaveAttribute('aria-invalid')
})

test('com a senha inválida ao enviar, o foco vai para o primeiro campo com erro', async () => {
  renderAt(<RegisterPage />, { route: '/register', path: '/register' })
  await fillForm()
  await userEvent.clear(screen.getByLabelText('Senha'))
  await userEvent.type(screen.getByLabelText('Senha'), '1234567')
  await userEvent.click(screen.getByRole('button', { name: 'Criar conta' }))

  expect(screen.getByLabelText('Senha')).toHaveFocus()
})
