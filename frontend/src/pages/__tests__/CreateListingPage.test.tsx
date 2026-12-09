import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import CreateListingPage from '../CreateListingPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeListing, makeMe } from '../../test/fixtures'
import { useAuthStore } from '../../store/authStore'

function loginAs(publish_refusal?: string) {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ publish_refusal }))
}

beforeEach(() => loginAs())

vi.mock('../../lib/imageCompressor', () => ({ compressImage: vi.fn(async (f: File) => f) }))

async function fillAndPublish() {
  await userEvent.type(screen.getByLabelText('Título'), 'Bicicleta')
  await userEvent.type(screen.getByLabelText(/Preço/), '300')
  await userEvent.type(screen.getByLabelText('WhatsApp de contato'), '11988887777')
  await userEvent.upload(screen.getByLabelText('Adicionar fotos'), new File(['x'], 'a.png', { type: 'image/png' }))
  await userEvent.click(screen.getByRole('button', { name: 'Publicar anúncio' }))
}

test('se só o upload falha, o novo envio repete o upload sem criar o anúncio de novo', async () => {
  let creates = 0
  let uploads = 0
  server.use(
    http.post('*/api/listings', () => {
      creates++
      return HttpResponse.json(makeListing({ id: 'novo' }), { status: 201 })
    }),
    http.post('*/api/listings/novo/photos', () => {
      uploads++
      return uploads === 1
        ? HttpResponse.json({ error: 'formato de foto não suportado' }, { status: 400 })
        : HttpResponse.json(makeListing({ id: 'novo', photos: ['http://x/a.png'] }))
    }),
  )
  renderAt(<CreateListingPage />, { route: '/new', path: '/new' })

  await fillAndPublish()
  expect(await screen.findByText(/Anúncio publicado, mas as fotos não foram enviadas/)).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Publicar anúncio' }))

  expect(await screen.findByText('outra página: /listings/novo')).toBeInTheDocument()
  expect(creates).toBe(1)
  expect(uploads).toBe(2)
})

test('o contato começa como "Todos" e vai assim para a API', async () => {
  let payload: Record<string, unknown> = {}
  server.use(http.post('*/api/listings', async ({ request }) => {
    payload = (await request.json()) as Record<string, unknown>
    return HttpResponse.json(makeListing({ id: 'novo' }), { status: 201 })
  }))
  renderAt(<CreateListingPage />, { route: '/new', path: '/new' })

  expect(screen.getByRole('radio', { name: /Todos/ })).toBeChecked()
  expect(screen.getByRole('radio', { name: /Só do meu bairro/ })).not.toBeChecked()
  await userEvent.type(screen.getByLabelText('Título'), 'Bicicleta')
  await userEvent.type(screen.getByLabelText(/Preço/), '300')
  await userEvent.type(screen.getByLabelText('WhatsApp de contato'), '11988887777')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar anúncio' }))

  expect(await screen.findByText('outra página: /listings/novo')).toBeInTheDocument()
  expect(payload).toMatchObject({ contact_visibility: 'registered' })
})

test.each([['45', 45], ['45,5', 45.5], ['45.5', 45.5]])('preço "%s" sai formatado e chega à API como %s', async (typed, sent) => {
  let payload: Record<string, unknown> = {}
  server.use(http.post('*/api/listings', async ({ request }) => {
    payload = (await request.json()) as Record<string, unknown>
    return HttpResponse.json(makeListing({ id: 'novo' }), { status: 201 })
  }))
  renderAt(<CreateListingPage />, { route: '/new', path: '/new' })

  await userEvent.type(screen.getByLabelText('Título'), 'Bicicleta')
  await userEvent.type(screen.getByLabelText(/Preço/), typed)
  await userEvent.type(screen.getByLabelText('WhatsApp de contato'), '11988887777')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar anúncio' }))

  expect(await screen.findByText('outra página: /listings/novo')).toBeInTheDocument()
  expect(payload.price).toBe(sent)
})

test('se a API recusar a publicação (403), mostra a mensagem dela', async () => {
  const message = 'Confirme seu e-mail para anunciar'
  server.use(http.post('*/api/listings', () => HttpResponse.json({ error: message }, { status: 403 })))
  renderAt(<CreateListingPage />, { route: '/new', path: '/new' })

  await userEvent.type(screen.getByLabelText('Título'), 'Bicicleta')
  await userEvent.type(screen.getByLabelText(/Preço/), '300')
  await userEvent.type(screen.getByLabelText('WhatsApp de contato'), '11988887777')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar anúncio' }))

  expect(await screen.findByRole('alert')).toHaveTextContent(message)
  expect(screen.queryByText(/outra página/)).not.toBeInTheDocument()
})

test('cadastro completo (sem recusa no /me) vê o formulário', () => {
  renderAt(<CreateListingPage />, { route: '/new', path: '/new' })
  expect(screen.getByLabelText('Título')).toBeInTheDocument()
})

test.each([
  'Confirme seu e-mail para anunciar',
  'Informe um telefone ou WhatsApp para anunciar',
])('cadastro incompleto vê a recusa do /me ("%s") e não vê o formulário', refusal => {
  loginAs(refusal)
  renderAt(<CreateListingPage />, { route: '/new', path: '/new' })
  expect(screen.getByText(refusal)).toBeInTheDocument()
  expect(screen.queryByLabelText('Título')).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Publicar anúncio' })).not.toBeInTheDocument()
})

test('sem fotos, publica e vai para o detalhe sem chamar o upload', async () => {
  server.use(http.post('*/api/listings', () => HttpResponse.json(makeListing({ id: 'novo' }), { status: 201 })))
  renderAt(<CreateListingPage />, { route: '/new', path: '/new' })

  await userEvent.type(screen.getByLabelText('Título'), 'Bicicleta')
  await userEvent.type(screen.getByLabelText(/Preço/), '300')
  await userEvent.type(screen.getByLabelText('WhatsApp de contato'), '11988887777')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar anúncio' }))

  expect(await screen.findByText('outra página: /listings/novo')).toBeInTheDocument()
})

test('mostra a mensagem do 429 de muitas tentativas e fica na página', async () => {
  server.use(http.post('*/api/listings', () =>
    HttpResponse.json({ error: 'Muitas tentativas. Tente de novo em 5 minutos.' }, { status: 429 })))
  renderAt(<CreateListingPage />, { route: '/new', path: '/new' })

  await userEvent.type(screen.getByLabelText('Título'), 'Bicicleta')
  await userEvent.type(screen.getByLabelText(/Preço/), '300')
  await userEvent.type(screen.getByLabelText('WhatsApp de contato'), '11988887777')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar anúncio' }))

  expect(await screen.findByText('Muitas tentativas. Tente de novo em 5 minutos.')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Publicar anúncio' })).toBeEnabled()
})

const phoneMessage = 'informe o telefone com DDD (10 ou 11 dígitos)'

test.each([
  ['Telefone de contato', 'contact_phone'],
  ['WhatsApp de contato', 'contact_whatsapp'],
])('recusa da API em %s aparece junto do campo, com o que foi digitado mantido', async (label, field) => {
  server.use(http.post('*/api/listings', () => HttpResponse.json({ error: phoneMessage, field }, { status: 400 })))
  renderAt(<CreateListingPage />, { route: '/new', path: '/new' })

  await userEvent.type(screen.getByLabelText('Título'), 'Bicicleta')
  await userEvent.type(screen.getByLabelText(/Preço/), '300')
  await userEvent.type(screen.getByLabelText('WhatsApp de contato'), '11988887777')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar anúncio' }))

  expect(await screen.findByRole('alert')).toHaveTextContent(phoneMessage)
  expect(screen.getAllByRole('alert')).toHaveLength(1)
  expect(screen.getByLabelText(label)).toHaveAccessibleDescription(phoneMessage)
  expect(screen.getByLabelText(label)).toHaveAttribute('aria-invalid', 'true')
  expect(screen.getByLabelText('Título')).toHaveValue('Bicicleta')
})

test('telefone sem DDD não chega à API: o app avisa junto do campo', async () => {
  let posts = 0
  server.use(http.post('*/api/listings', () => { posts++; return HttpResponse.json(makeListing({ id: 'novo' }), { status: 201 }) }))
  renderAt(<CreateListingPage />, { route: '/new', path: '/new' })

  await userEvent.type(screen.getByLabelText('Título'), 'Bicicleta')
  await userEvent.type(screen.getByLabelText(/Preço/), '300')
  await userEvent.clear(screen.getByLabelText('Telefone de contato'))
  await userEvent.type(screen.getByLabelText('Telefone de contato'), '99999-0000')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar anúncio' }))

  expect(screen.getByLabelText('Telefone de contato')).toHaveAccessibleDescription('Informe o telefone com DDD (10 ou 11 dígitos).')
  expect(posts).toBe(0)
})
