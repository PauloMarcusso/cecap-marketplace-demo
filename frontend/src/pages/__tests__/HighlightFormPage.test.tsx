import { fireEvent, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import HighlightFormPage from '../HighlightFormPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeHighlight, makeMe } from '../../test/fixtures'
import { useAuthStore } from '../../store/authStore'
import { render } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import HighlightAdmin from '../../components/admin/HighlightAdmin'

vi.mock('../../lib/imageCompressor', () => ({
  compressImage: vi.fn(async (f: File) => f), paintAdjusted: vi.fn(), renderAdjustedImage: vi.fn(),
}))

function loginAs(publish_refusal?: string) {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ publish_refusal, neighborhood_name: 'Parque Cecap', neighborhood_kind: 'bairro' }))
}

const NOTICE = { mode: 'negotiable', text: 'Valor a combinar com o dono do app.' }
const png = () => new File(['x'], 'a.png', { type: 'image/png' })

beforeEach(() => {
  loginAs()
  vi.stubGlobal('createImageBitmap', vi.fn(async () => ({ width: 1600, height: 1200, close: vi.fn() })))
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({} as CanvasRenderingContext2D)
  server.use(http.get('*/api/highlights/price-notice', () => HttpResponse.json(NOTICE)))
})
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks() })

const open = () => renderAt(<HighlightFormPage />, { route: '/destaques/novo', path: '/destaques/novo' })

async function fillEvent() {
  await userEvent.type(screen.getByLabelText('Título'), 'Show do Zeca')
  await userEvent.type(screen.getByLabelText('Local'), 'Clube Recreativo')
  fireEvent.change(screen.getByLabelText('Data e hora de início'), { target: { value: '2026-12-20T20:00' } })
  await userEvent.type(screen.getByLabelText('Link'), 'https://ingressos.example/zeca')
  await userEvent.upload(screen.getByLabelText('Adicionar foto de fundo'), png())
}

test('quem não pode anunciar vê o motivo, como no Anunciar, e não o formulário', async () => {
  loginAs('Confirme seu e-mail para anunciar')
  open()
  expect(await screen.findByRole('alert')).toHaveTextContent('Confirme seu e-mail para anunciar')
  expect(screen.queryByLabelText('Título')).not.toBeInTheDocument()
})

test('os campos mudam com o tipo', async () => {
  open()
  expect(await screen.findByLabelText('Local')).toBeInTheDocument()
  expect(screen.getByLabelText('Preço do ingresso (opcional)')).toBeInTheDocument()
  expect(screen.queryByLabelText('Texto curto')).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('radio', { name: /Divulgação/ }))
  expect(screen.getByLabelText('Texto curto')).toBeInTheDocument()
  expect(screen.getByLabelText('Fim da divulgação')).toBeInTheDocument()
  expect(screen.queryByLabelText('Local')).not.toBeInTheDocument()
  expect(screen.queryByLabelText('Preço do ingresso (opcional)')).not.toBeInTheDocument()
})

test('mostra o aviso de preço que o servidor mandou', async () => {
  open()
  expect(await screen.findByText('Valor a combinar com o dono do app.')).toBeInTheDocument()
})

test('sem o aceite o botão de envio explica o que falta e nada é enviado', async () => {
  let posts = 0
  server.use(http.post('*/api/me/highlights', () => { posts++; return HttpResponse.json(makeHighlight(), { status: 201 }) }))
  open()
  await fillEvent()
  const send = screen.getByRole('button', { name: 'Enviar para aprovação' })
  expect(send).toHaveAttribute('aria-disabled', 'true')
  expect(send).toHaveAccessibleDescription(/marque "Li e aceito as regras de conteúdo patrocinado"/)
  await userEvent.click(send)
  expect(await screen.findByText('Marque que leu e aceita as regras de conteúdo patrocinado')).toBeInTheDocument()
  expect(posts).toBe(0)
  expect(screen.getByRole('checkbox')).toHaveFocus()
})

test('com tudo preenchido cria, envia a foto de fundo, manda para aprovação e volta para Meus destaques', async () => {
  const calls: string[] = []
  let body: Record<string, unknown> = {}
  let submit: unknown
  server.use(
    http.post('*/api/me/highlights', async ({ request }) => {
      body = (await request.json()) as Record<string, unknown>
      calls.push('create')
      return HttpResponse.json(makeHighlight({ id: 'novo' }), { status: 201 })
    }),
    http.post('*/api/me/highlights/novo/banner', () => { calls.push('banner'); return HttpResponse.json(makeHighlight({ id: 'novo', banner_photo: 'http://x/b.jpg' })) }),
    http.post('*/api/me/highlights/novo/submit', async ({ request }) => {
      submit = await request.json(); calls.push('submit')
      return HttpResponse.json(makeHighlight({ id: 'novo', status: 'pending' }))
    }),
  )
  open()
  await fillEvent()
  await userEvent.click(screen.getByRole('checkbox', { name: /Li e aceito/ }))
  await userEvent.click(screen.getByRole('button', { name: 'Enviar para aprovação' }))

  expect(await screen.findByText('outra página: /my-listings?secao=destaques')).toBeInTheDocument()
  expect(calls).toEqual(['create', 'banner', 'submit'])
  expect(submit).toEqual({ accept_rules: true })
  expect(body).toMatchObject({ kind: 'event', title: 'Show do Zeca', location: 'Clube Recreativo', starts_at: '2026-12-20T23:00:00.000Z' })
  expect(body).not.toHaveProperty('neighborhood_id')
})

test('erro do servidor aparece no campo certo', async () => {
  server.use(http.post('*/api/me/highlights', () => HttpResponse.json({ error: 'O link precisa começar com https://', field: 'link_url' }, { status: 400 })))
  open()
  await fillEvent()
  await userEvent.click(screen.getByRole('button', { name: 'Salvar rascunho' }))
  const field = screen.getByLabelText('Link')
  await waitFor(() => expect(field).toHaveAttribute('aria-invalid', 'true'))
  expect(field).toHaveAccessibleDescription(/O link precisa começar com https:\/\//)
})

test('o aviso de perfil incompleto (403) aparece no aviso geral', async () => {
  server.use(http.post('*/api/me/highlights', () => HttpResponse.json({ error: 'Confirme seu e-mail para anunciar' }, { status: 403 })))
  open()
  await fillEvent()
  await userEvent.click(screen.getByRole('button', { name: 'Salvar rascunho' }))
  expect(await screen.findByRole('alert')).toHaveTextContent('Confirme seu e-mail para anunciar')
})

test('envio sem foto de fundo recusa no campo da foto, sem chamar a API', async () => {
  let posts = 0
  server.use(http.post('*/api/me/highlights', () => { posts++; return HttpResponse.json(makeHighlight(), { status: 201 }) }))
  open()
  await userEvent.type(await screen.findByLabelText('Título'), 'Show')
  await userEvent.type(screen.getByLabelText('Local'), 'Clube')
  fireEvent.change(screen.getByLabelText('Data e hora de início'), { target: { value: '2026-12-20T20:00' } })
  await userEvent.type(screen.getByLabelText('Link'), 'https://x.example')
  await userEvent.click(screen.getByRole('checkbox', { name: /Li e aceito/ }))
  await userEvent.click(screen.getByRole('button', { name: 'Enviar para aprovação' }))
  expect(await screen.findByText('Envie a foto de fundo do banner')).toBeInTheDocument()
  expect(posts).toBe(0)
})

test('o Ajustar da foto de fundo usa a faixa do banner (5:2) e o das fotos da página, 4:3', async () => {
  open()
  await screen.findByLabelText('Título')
  await userEvent.upload(screen.getByLabelText('Adicionar foto de fundo'), png())
  await userEvent.click(await screen.findByRole('button', { name: 'Ajustar foto 1' }))
  const banner = await screen.findByLabelText('Enquadramento da foto')
  expect((banner as HTMLElement).style.aspectRatio.replace(/\s/g, '')).toBe('5/2')
  await userEvent.click(screen.getByRole('button', { name: 'Cancelar' }))

  await userEvent.upload(screen.getByLabelText('Adicionar fotos da página'), png())
  const adjust = await screen.findAllByRole('button', { name: 'Ajustar foto 1' })
  await userEvent.click(adjust[adjust.length - 1])
  const page = await screen.findByLabelText('Enquadramento da foto')
  expect((page as HTMLElement).style.aspectRatio.replace(/\s/g, '')).toBe('4/3')
})

test('editar um aprovado manda accept_rules, mostra o aviso da versão aprovada e usa o id da revisão nas fotos', async () => {
  const approved = makeHighlight({ id: 'ap', status: 'approved', banner_photo: 'http://x/b.jpg', photos: ['http://x/p1.jpg'], approved_at: '2026-11-25T12:00:00Z' })
  let patch: Record<string, unknown> = {}
  const calls: string[] = []
  server.use(
    http.get('*/api/me/highlights/ap', () => HttpResponse.json(approved)),
    http.patch('*/api/me/highlights/ap', async ({ request }) => {
      patch = (await request.json()) as Record<string, unknown>
      calls.push('patch')
      return HttpResponse.json(makeHighlight({ id: 'rev', revision_of: 'ap', status: 'pending', banner_photo: 'http://x/b.jpg', photos: ['http://x/p1.jpg'] }))
    }),
    http.delete('*/api/me/highlights/rev/photos/0', ({ request }) => {
      calls.push(`remove ${new URL(request.url).searchParams.get('url')}`)
      return HttpResponse.json(makeHighlight({ id: 'rev', revision_of: 'ap', status: 'pending', banner_photo: 'http://x/b.jpg' }))
    }),
  )
  renderAt(<HighlightFormPage />, { route: '/destaques/ap/editar', path: '/destaques/:id/editar' })
  expect(await screen.findByText(/a versão aprovada continua valendo/)).toBeInTheDocument()
  expect(screen.getByLabelText('Título')).toHaveValue('Show do Zeca')
  expect(screen.queryByRole('radio')).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Remover foto da página 1' }))
  await userEvent.click(screen.getByRole('checkbox', { name: /Li e aceito/ }))
  await userEvent.click(screen.getByRole('button', { name: 'Enviar alterações para aprovação' }))
  expect(await screen.findByText('outra página: /my-listings?secao=destaques')).toBeInTheDocument()
  expect(patch).toMatchObject({ accept_rules: true, title: 'Show do Zeca' })
  expect(calls).toEqual(['patch', 'remove http://x/p1.jpg'])
})

test('editar um pendente só salva: não reenvia (sem rascunho, sem aceite) e avisa que o pedido segue aguardando', async () => {
  const pending = makeHighlight({ id: 'pe', status: 'pending', banner_photo: 'http://x/b.jpg' })
  let submitted = false
  let patch: Record<string, unknown> = {}
  server.use(
    http.get('*/api/me/highlights/pe', () => HttpResponse.json(pending)),
    http.patch('*/api/me/highlights/pe', async ({ request }) => {
      patch = (await request.json()) as Record<string, unknown>
      return HttpResponse.json(pending)
    }),
    http.post('*/api/me/highlights/pe/submit', () => { submitted = true; return HttpResponse.json({ error: 'x' }, { status: 409 }) }),
  )
  renderAt(<HighlightFormPage />, { route: '/destaques/pe/editar', path: '/destaques/:id/editar' })
  await screen.findByLabelText('Título')
  expect(screen.queryByRole('button', { name: 'Salvar rascunho' })).not.toBeInTheDocument()
  expect(screen.queryByRole('checkbox', { name: /Li e aceito/ })).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Salvar alterações' }))
  expect(await screen.findByText('outra página: /my-listings?secao=destaques')).toBeInTheDocument()
  expect(patch).toMatchObject({ title: 'Show do Zeca' })
  expect(patch).not.toHaveProperty('accept_rules')
  expect(submitted).toBe(false)
})

test('o aviso salvo no painel (modo e texto) é o que o formulário mostra depois', async () => {
  let notice = { mode: 'free', text: 'Gratuito por enquanto.' }
  server.use(
    http.get('*/api/highlights/price-notice', () => HttpResponse.json(notice)),
    http.get('*/api/admin/highlights', () => HttpResponse.json({ items: [] })),
    http.post('*/api/admin/highlights/price-notice', async ({ request }) => {
      notice = (await request.json()) as typeof notice
      return HttpResponse.json(notice)
    }),
  )
  const admin = render(<MemoryRouter initialEntries={['/admin?aba=destaques&secao=aviso']}><HighlightAdmin /></MemoryRouter>)
  const text = await screen.findByLabelText('Texto do aviso')
  await waitFor(() => expect(text).toHaveValue('Gratuito por enquanto.'))
  await userEvent.click(screen.getByRole('radio', { name: 'Valor a combinar comigo' }))
  await userEvent.clear(text)
  await userEvent.type(text, 'Combine o valor pelo WhatsApp do app.')
  await userEvent.click(screen.getByRole('button', { name: 'Salvar aviso' }))
  await screen.findByText(/Aviso salvo/)
  admin.unmount()
  open()
  expect(await screen.findByText('Combine o valor pelo WhatsApp do app.')).toBeInTheDocument()
  expect(screen.queryByText('Gratuito por enquanto.')).not.toBeInTheDocument()
})
