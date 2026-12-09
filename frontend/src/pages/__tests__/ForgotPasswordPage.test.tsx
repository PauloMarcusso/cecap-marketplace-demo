import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import ForgotPasswordPage from '../ForgotPasswordPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'

const renderPage = () => renderAt(<ForgotPasswordPage />, { route: '/forgot-password', path: '/forgot-password' })
const mensagem = 'Se este e-mail estiver cadastrado, você vai receber um link para redefinir a senha.'

test('envia o e-mail e mostra a mensagem de sempre', async () => {
  let body: unknown
  server.use(http.post('*/api/auth/forgot-password', async ({ request }) => {
    body = await request.json()
    return HttpResponse.json({ message: mensagem }, { status: 202 })
  }))
  renderPage()

  await userEvent.type(screen.getByLabelText('E-mail'), 'ana@example.com')
  await userEvent.click(screen.getByRole('button', { name: 'Enviar link' }))

  expect(await screen.findByRole('status')).toHaveTextContent(mensagem)
  expect(body).toEqual({ email: 'ana@example.com' })
  expect(screen.getByRole('link', { name: 'Voltar para o login' })).toHaveAttribute('href', '/login')
})

test('mostra o erro da API', async () => {
  server.use(http.post('*/api/auth/forgot-password', () =>
    HttpResponse.json({ error: 'e-mail inválido', field: 'email' }, { status: 400 })))
  renderPage()

  await userEvent.type(screen.getByLabelText('E-mail'), 'ana@example.com')
  await userEvent.click(screen.getByRole('button', { name: 'Enviar link' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('e-mail inválido')
  expect(screen.queryByRole('status')).not.toBeInTheDocument()
})

test('um novo envio limpa a mensagem de sucesso anterior', async () => {
  let calls = 0
  server.use(http.post('*/api/auth/forgot-password', () => {
    calls++
    return calls === 1
      ? HttpResponse.json({ message: mensagem }, { status: 202 })
      : HttpResponse.json({ error: 'e-mail inválido', field: 'email' }, { status: 400 })
  }))
  renderPage()

  await userEvent.type(screen.getByLabelText('E-mail'), 'ana@example.com')
  await userEvent.click(screen.getByRole('button', { name: 'Enviar link' }))
  expect(await screen.findByRole('status')).toHaveTextContent(mensagem)

  await userEvent.click(screen.getByRole('button', { name: 'Enviar link' }))
  expect(await screen.findByRole('alert')).toHaveTextContent('e-mail inválido')
  expect(screen.queryByRole('status')).not.toBeInTheDocument()
})

test('mostra a mensagem do 429 de muitas tentativas, sem o texto de sucesso', async () => {
  server.use(http.post('*/api/auth/forgot-password', () =>
    HttpResponse.json({ error: 'Muitas tentativas. Tente de novo em 5 minutos.' }, { status: 429 })))
  renderPage()

  await userEvent.type(screen.getByLabelText('E-mail'), 'ana@example.com')
  await userEvent.click(screen.getByRole('button', { name: 'Enviar link' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('Muitas tentativas. Tente de novo em 5 minutos.')
  expect(screen.queryByRole('status')).not.toBeInTheDocument()
})
