import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import EditListingPage from '../EditListingPage'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeListing, makeMe } from '../../test/fixtures'
import { useAuthStore } from '../../store/authStore'

vi.mock('../../lib/imageCompressor', () => ({ compressImage: vi.fn(async (f: File) => f) }))
// O editor de verdade usa canvas; aqui ele mostra o arquivo recebido e aplica um arquivo fixo.
vi.mock('../../components/PhotoEditor', () => ({
  default: ({ file, onApply, onCancel }: { file: File; onApply: (f: File) => void; onCancel: () => void }) => (
    <div role="dialog" aria-label="Ajustar foto">
      <p>editando {file.type}</p>
      <button type="button" onClick={() => onApply(new File(['ajustada'], 'ajustada.jpg', { type: 'image/jpeg' }))}>Aplicar</button>
      <button type="button" onClick={onCancel}>Cancelar</button>
    </div>
  ),
}))

beforeEach(() => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe())
})

const render = () => renderAt(<EditListingPage />, { route: '/my-listings/l1/edit', path: '/my-listings/:id/edit' })
const loadListing = (o = {}) => server.use(http.get('*/api/listings/l1', () => HttpResponse.json(makeListing({ title: 'Bicicleta', ...o }))))

test('abre o formulário preenchido, salva o valor novo e vai para o detalhe', async () => {
  loadListing({ price: 300, contact_whatsapp: '11988887777' })
  let payload: Record<string, unknown> = {}
  server.use(http.patch('*/api/listings/l1', async ({ request }) => {
    payload = (await request.json()) as Record<string, unknown>
    return HttpResponse.json(makeListing({ title: 'Bike nova' }))
  }))
  render()

  const title = await screen.findByLabelText('Título')
  expect(title).toHaveValue('Bicicleta')
  expect(screen.getByLabelText(/Preço/)).toHaveValue('300,00')
  await userEvent.clear(title)
  await userEvent.type(title, 'Bike nova')
  await userEvent.click(screen.getByRole('button', { name: 'Salvar alterações' }))

  expect(await screen.findByText('outra página: /listings/l1')).toBeInTheDocument()
  expect(payload).toMatchObject({ title: 'Bike nova', price: 300, category: 'sale', contact_whatsapp: '11988887777' })
})

test('erro de validação aparece no campo e nada é enviado', async () => {
  loadListing()
  let patches = 0
  server.use(http.patch('*/api/listings/l1', () => { patches++; return HttpResponse.json(makeListing()) }))
  render()

  const price = await screen.findByLabelText(/Preço/)
  await userEvent.clear(price)
  await userEvent.click(screen.getByRole('button', { name: 'Salvar alterações' }))

  expect(await screen.findByText('Informe o preço da venda.')).toBeInTheDocument()
  expect(patches).toBe(0)
})

test('recusa 403 mostra a mensagem da API', async () => {
  loadListing()
  server.use(http.patch('*/api/listings/l1', () =>
    HttpResponse.json({ error: 'Confirme seu e-mail para anunciar' }, { status: 403 })))
  render()

  await userEvent.click(await screen.findByRole('button', { name: 'Salvar alterações' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('Confirme seu e-mail para anunciar')
})

test('remove uma foto mandando a url e atualiza a lista', async () => {
  loadListing({ photos: ['http://x/a.png', 'http://x/b.png'] })
  let url: string | null = null
  server.use(http.delete('*/api/listings/l1/photos/0', ({ request }) => {
    url = new URL(request.url).searchParams.get('url')
    return HttpResponse.json(makeListing({ photos: ['http://x/b.png'] }))
  }))
  render()

  await userEvent.click(await screen.findByRole('button', { name: 'Remover foto 1' }))

  await screen.findByAltText('Foto 1')
  expect(screen.queryByRole('button', { name: 'Remover foto 2' })).not.toBeInTheDocument()
  expect(screen.getAllByRole('img')).toHaveLength(1)
  expect(url).toBe('http://x/a.png')
})

test('com 6 fotos não dá para adicionar; depois de remover, volta a dar', async () => {
  const photos = [1, 2, 3, 4, 5, 6].map(n => `http://x/${n}.png`)
  loadListing({ photos })
  server.use(http.delete('*/api/listings/l1/photos/5', () => HttpResponse.json(makeListing({ photos: photos.slice(0, 5) }))))
  render()

  await screen.findByRole('button', { name: 'Remover foto 6' })
  expect(screen.queryByRole('button', { name: 'Adicionar' })).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Remover foto 6' }))
  expect(await screen.findByRole('button', { name: 'Adicionar' })).toBeInTheDocument()
})

test('foto já salva: Ajustar baixa a foto, abre o editor e troca no mesmo lugar', async () => {
  loadListing({ photos: ['http://x/a.png', 'http://x/b.png'] })
  let sent: { url: string | null; file: FormDataEntryValue | null } | null = null
  server.use(
    http.get('http://x/b.png', () => new HttpResponse('png-b', { headers: { 'Content-Type': 'image/png' } })),
    http.put('*/api/listings/l1/photos/1', async ({ request }) => {
      sent = { url: new URL(request.url).searchParams.get('url'), file: (await request.formData()).get('photo') }
      return HttpResponse.json(makeListing({ photos: ['http://x/a.png', 'http://x/b2.jpg'] }))
    }),
  )
  render()

  await userEvent.click(await screen.findByRole('button', { name: 'Ajustar foto salva 2' }))
  const dialog = await screen.findByRole('dialog', { name: 'Ajustar foto' })
  expect(dialog).toHaveTextContent('editando image/png')
  await userEvent.click(within(dialog).getByRole('button', { name: 'Aplicar' }))

  await waitFor(() => expect(screen.getByAltText('Foto 2')).toHaveAttribute('src', 'http://x/b2.jpg'))
  expect(screen.getByAltText('Foto 1')).toHaveAttribute('src', 'http://x/a.png')
  expect(sent!.url).toBe('http://x/b.png')
  expect((sent!.file as File).name).toBe('ajustada.jpg')
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  await waitFor(() => expect(screen.getByRole('button', { name: 'Ajustar foto salva 2' })).toHaveFocus())
})

test('foto já salva: cancelar o editor não envia nada', async () => {
  loadListing({ photos: ['http://x/a.png'] })
  server.use(http.get('http://x/a.png', () => new HttpResponse('a', { headers: { 'Content-Type': 'image/png' } })))
  render()

  await userEvent.click(await screen.findByRole('button', { name: 'Ajustar foto salva 1' }))
  await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Cancelar' }))

  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(screen.getByAltText('Foto 1')).toHaveAttribute('src', 'http://x/a.png')
})

test('foto já salva que não baixa: avisa e não abre o editor', async () => {
  loadListing({ photos: ['http://x/a.png'] })
  server.use(http.get('http://x/a.png', () => new HttpResponse(null, { status: 404 })))
  render()

  await userEvent.click(await screen.findByRole('button', { name: 'Ajustar foto salva 1' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('Não foi possível abrir a foto para ajustar.')
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('troca de foto com 409 recarrega as fotos e avisa', async () => {
  let loads = 0
  server.use(
    http.get('*/api/listings/l1', () => {
      loads++
      return HttpResponse.json(makeListing({ photos: loads === 1 ? ['http://x/a.png'] : ['http://x/c.png'] }))
    }),
    http.get('http://x/a.png', () => new HttpResponse('a', { headers: { 'Content-Type': 'image/png' } })),
    http.put('*/api/listings/l1/photos/0', () =>
      HttpResponse.json({ error: 'As fotos do anúncio mudaram; recarregue a página' }, { status: 409 })),
  )
  render()

  await userEvent.click(await screen.findByRole('button', { name: 'Ajustar foto salva 1' }))
  await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Aplicar' }))

  expect(await screen.findByText('As fotos do anúncio mudaram; recarregue a página')).toBeInTheDocument()
  await waitFor(() => expect(screen.getByAltText('Foto 1')).toHaveAttribute('src', 'http://x/c.png'))
  expect(loads).toBe(2)
})

test('fotos novas também têm Ajustar, com nome diferente das salvas', async () => {
  loadListing({ photos: ['http://x/a.png'] })
  render()
  await screen.findByRole('button', { name: 'Ajustar foto salva 1' })

  await userEvent.upload(screen.getByLabelText('Adicionar fotos'), new File(['x'], 'nova.png', { type: 'image/png' }))
  expect(await screen.findByRole('button', { name: 'Ajustar foto 1' })).toBeInTheDocument()
})

test('409 recarrega as fotos e avisa que mudaram', async () => {
  let loads = 0
  server.use(
    http.get('*/api/listings/l1', () => {
      loads++
      return HttpResponse.json(makeListing({ photos: loads === 1 ? ['http://x/a.png'] : [] }))
    }),
    http.delete('*/api/listings/l1/photos/0', () =>
      HttpResponse.json({ error: 'As fotos do anúncio mudaram; recarregue a página' }, { status: 409 })),
  )
  render()

  await userEvent.click(await screen.findByRole('button', { name: 'Remover foto 1' }))

  expect(await screen.findByText('As fotos do anúncio mudaram; recarregue a página')).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Remover foto 1' })).not.toBeInTheDocument()
  expect(loads).toBe(2)
})

test('fotos novas que não cabem mais depois de um 409 continuam visíveis e não são enviadas', async () => {
  const five = ['a', 'b', 'c', 'd', 'e'].map(n => `http://x/${n}.png`)
  let loads = 0
  let patches = 0
  server.use(
    http.get('*/api/listings/l1', () => {
      loads++
      return HttpResponse.json(makeListing({ photos: loads === 1 ? five : [...five, 'http://x/f.png'] }))
    }),
    http.delete('*/api/listings/l1/photos/0', () =>
      HttpResponse.json({ error: 'As fotos do anúncio mudaram; recarregue a página' }, { status: 409 })),
    http.patch('*/api/listings/l1', () => { patches++; return HttpResponse.json(makeListing()) }),
  )
  render()

  await userEvent.upload(await screen.findByLabelText('Adicionar fotos'), new File(['x'], 'n.png', { type: 'image/png' }))
  await userEvent.click(screen.getByRole('button', { name: 'Remover foto 1' }))
  expect(await screen.findByRole('button', { name: 'Remover foto 6' })).toBeInTheDocument()

  expect(screen.getByRole('button', { name: 'Remover foto' })).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Salvar alterações' }))
  expect(await screen.findByText(/O anúncio já tem 6 fotos/)).toBeInTheDocument()
  expect(patches).toBe(0)
})

test('envia fotos novas depois de salvar', async () => {
  loadListing({ photos: ['http://x/a.png'] })
  let uploads = 0
  server.use(
    http.patch('*/api/listings/l1', () => HttpResponse.json(makeListing())),
    http.post('*/api/listings/l1/photos', () => { uploads++; return HttpResponse.json(makeListing()) }),
  )
  render()

  await userEvent.upload(await screen.findByLabelText('Adicionar fotos'), new File(['x'], 'n.png', { type: 'image/png' }))
  await userEvent.click(screen.getByRole('button', { name: 'Salvar alterações' }))

  expect(await screen.findByText('outra página: /listings/l1')).toBeInTheDocument()
  expect(uploads).toBe(1)
})

test('anúncio que não carrega mostra erro', async () => {
  server.use(http.get('*/api/listings/l1', () => HttpResponse.json({ error: 'não encontrado' }, { status: 404 })))
  render()
  expect(await screen.findByText('não encontrado')).toBeInTheDocument()
})

test('anúncio de outra pessoa não monta formulário nem botões de remover', async () => {
  loadListing({ user_id: 'outro', photos: ['http://x/a.png'] })
  render()

  expect(await screen.findByText('Este anúncio não é seu.')).toBeInTheDocument()
  expect(within(screen.getByRole('main')).getByRole('link', { name: 'Meus anúncios' })).toHaveAttribute('href', '/my-listings')
  expect(screen.queryByLabelText('Título')).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Remover foto 1' })).not.toBeInTheDocument()
})

test('PATCH com 400 aparece como alerta', async () => {
  loadListing()
  server.use(http.patch('*/api/listings/l1', () =>
    HttpResponse.json({ error: 'título inválido', field: 'title' }, { status: 400 })))
  render()

  await userEvent.click(await screen.findByRole('button', { name: 'Salvar alterações' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('título inválido')
})

test('se o upload falha depois de salvar, avisa e a nova tentativa funciona', async () => {
  loadListing()
  let uploads = 0
  server.use(
    http.patch('*/api/listings/l1', () => HttpResponse.json(makeListing())),
    http.post('*/api/listings/l1/photos', () => {
      uploads++
      return uploads === 1
        ? HttpResponse.json({ error: 'formato de foto não suportado' }, { status: 400 })
        : HttpResponse.json(makeListing())
    }),
  )
  render()

  await userEvent.upload(await screen.findByLabelText('Adicionar fotos'), new File(['x'], 'n.png', { type: 'image/png' }))
  await userEvent.click(screen.getByRole('button', { name: 'Salvar alterações' }))
  expect(await screen.findByText(/Alterações salvas, mas as fotos novas não foram enviadas/)).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Salvar alterações' }))
  expect(await screen.findByText('outra página: /listings/l1')).toBeInTheDocument()
  expect(uploads).toBe(2)
})

test('remover uma foto mantém o que já foi digitado', async () => {
  loadListing({ photos: ['http://x/a.png'] })
  server.use(http.delete('*/api/listings/l1/photos/0', () => HttpResponse.json(makeListing({ photos: [] }))))
  render()

  const title = await screen.findByLabelText('Título')
  await userEvent.clear(title)
  await userEvent.type(title, 'Texto novo')
  await userEvent.click(screen.getByRole('button', { name: 'Remover foto 1' }))

  await waitFor(() => expect(screen.queryByRole('button', { name: 'Remover foto 1' })).not.toBeInTheDocument())
  expect(screen.getByLabelText('Título')).toHaveValue('Texto novo')
})

test.each([
  ['neighborhood_only', /Só do meu bairro/],
  ['registered', /Todos/],
] as const)('a edição mostra a visibilidade salva do anúncio (%s)', async (visibility, checked) => {
  loadListing({ contact_visibility: visibility })
  render()

  expect(await screen.findByRole('radio', { name: checked })).toBeChecked()
})

test('envia categoria, descrição, telefone e visibilidade alterados', async () => {
  loadListing()
  let payload: Record<string, unknown> = {}
  server.use(http.patch('*/api/listings/l1', async ({ request }) => {
    payload = (await request.json()) as Record<string, unknown>
    return HttpResponse.json(makeListing())
  }))
  render()

  await userEvent.selectOptions(await screen.findByLabelText('Categoria'), 'service')
  await userEvent.type(screen.getByLabelText('Descrição'), 'Detalhes')
  const phone = screen.getByLabelText('Telefone de contato')
  await userEvent.clear(phone)
  await userEvent.type(phone, '1133334444')
  await userEvent.click(screen.getByRole('radio', { name: /Só do meu bairro/ }))
  await userEvent.click(screen.getByRole('button', { name: 'Salvar alterações' }))

  expect(await screen.findByText('outra página: /listings/l1')).toBeInTheDocument()
  expect(payload).toMatchObject({
    category: 'service', description: 'Detalhes', contact_phone: '1133334444', contact_visibility: 'neighborhood_only',
  })
})

test('o preço carregado aparece com centavos e volta como número', async () => {
  loadListing({ price: 350 })
  let payload: Record<string, unknown> = {}
  server.use(http.patch('*/api/listings/l1', async ({ request }) => {
    payload = (await request.json()) as Record<string, unknown>
    return HttpResponse.json(makeListing())
  }))
  render()

  const price = await screen.findByLabelText(/Preço/)
  expect(price).toHaveValue('350,00')
  await userEvent.clear(price)
  await userEvent.type(price, '45,5')
  await userEvent.tab()
  expect(price).toHaveValue('45,50')
  await userEvent.click(screen.getByRole('button', { name: 'Salvar alterações' }))

  await vi.waitFor(() => expect(payload.price).toBe(45.5))
})

test('aluguel abre com o período salvo e o PATCH o reenvia', async () => {
  loadListing({ category: 'rent', price: 800, period: 'week' })
  let payload: Record<string, unknown> = {}
  server.use(http.patch('*/api/listings/l1', async ({ request }) => {
    payload = (await request.json()) as Record<string, unknown>
    return HttpResponse.json(makeListing({ category: 'rent', period: 'week' }))
  }))
  render()

  expect(await screen.findByLabelText('Período')).toHaveValue('week')
  await userEvent.click(screen.getByRole('button', { name: 'Salvar alterações' }))

  expect(await screen.findByText('outra página: /listings/l1')).toBeInTheDocument()
  expect(payload).toMatchObject({ category: 'rent', price: 800, period: 'week' })
})

const phoneMessage = 'informe o telefone com DDD (10 ou 11 dígitos)'

test.each([
  ['Telefone de contato', 'contact_phone'],
  ['WhatsApp de contato', 'contact_whatsapp'],
])('PATCH recusado em %s: a mensagem aparece junto do campo', async (label, field) => {
  loadListing({ contact_phone: '11999990000', contact_whatsapp: '11988887777' })
  server.use(http.patch('*/api/listings/l1', () => HttpResponse.json({ error: phoneMessage, field }, { status: 400 })))
  render()

  await userEvent.click(await screen.findByRole('button', { name: 'Salvar alterações' }))

  expect(await screen.findByRole('alert')).toHaveTextContent(phoneMessage)
  expect(screen.getAllByRole('alert')).toHaveLength(1)
  expect(screen.getByLabelText(label)).toHaveAccessibleDescription(phoneMessage)
  expect(screen.getByLabelText(label)).toHaveAttribute('aria-invalid', 'true')
})

test('telefone antigo fora da regra: o app avisa junto do campo e nada é enviado', async () => {
  loadListing({ contact_phone: '', contact_whatsapp: '9999-0000' })
  let patches = 0
  server.use(http.patch('*/api/listings/l1', () => { patches++; return HttpResponse.json(makeListing()) }))
  render()

  await userEvent.click(await screen.findByRole('button', { name: 'Salvar alterações' }))

  expect(screen.getByLabelText('WhatsApp de contato')).toHaveAccessibleDescription('Informe o telefone com DDD (10 ou 11 dígitos).')
  expect(patches).toBe(0)
})

// --- Mover para o bairro atual ---

const here = { neighborhood_name: 'Sé', neighborhood_kind: 'bairro' as const }
const login = (o = {}) => useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe(o))

test('anúncio em outro bairro: oferece mover, chama a API sem corpo e passa a mostrar o bairro novo', async () => {
  login(here)
  loadListing({ neighborhood_name: 'Parque Cecap', neighborhood_kind: 'bairro' })
  let body: string | null = 'x'
  server.use(http.post('*/api/listings/l1/move-to-my-neighborhood', async ({ request }) => {
    body = await request.text()
    return HttpResponse.json(makeListing({ ...here }))
  }))
  render()

  expect(await screen.findByText('Este anúncio está em Parque Cecap. Seu bairro atual é Sé.')).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Mover para meu bairro atual' }))

  expect(await screen.findByText('Anúncio movido para Sé.')).toBeInTheDocument()
  expect(body).toBe('')
  expect(screen.queryByRole('button', { name: 'Mover para meu bairro atual' })).not.toBeInTheDocument()
})

test('anúncio no bairro atual do dono: não oferece mover', async () => {
  login(here)
  loadListing({ ...here })
  render()

  await screen.findByLabelText('Título')
  expect(screen.queryByRole('button', { name: 'Mover para meu bairro atual' })).not.toBeInTheDocument()
})

test('mesmo nome com tipo diferente (cidade toda) conta como outro bairro', async () => {
  login({ neighborhood_name: 'Cunha', neighborhood_kind: 'cidade' })
  loadListing({ neighborhood_name: 'Cunha', neighborhood_kind: 'bairro' })
  render()

  expect(await screen.findByRole('button', { name: 'Mover para meu bairro atual' })).toBeInTheDocument()
})

test('mesmo nome em cidades diferentes: compara pelo id do bairro e oferece mover', async () => {
  login({ ...here, neighborhood_id: 'n-sp' })
  loadListing({ ...here, neighborhood_id: 'n-rj' })
  render()

  expect(await screen.findByRole('button', { name: 'Mover para meu bairro atual' })).toBeInTheDocument()
})

test('mesmo id de bairro: não oferece mover', async () => {
  login({ ...here, neighborhood_id: 'n-sp' })
  loadListing({ ...here, neighborhood_id: 'n-sp' })
  render()

  await screen.findByLabelText('Título')
  expect(screen.queryByRole('button', { name: 'Mover para meu bairro atual' })).not.toBeInTheDocument()
})

test('403 ao mover (cadastro incompleto) mostra a mensagem da API e mantém o bairro', async () => {
  login(here)
  loadListing({ neighborhood_name: 'Parque Cecap', neighborhood_kind: 'bairro' })
  server.use(http.post('*/api/listings/l1/move-to-my-neighborhood', () =>
    HttpResponse.json({ error: 'Confirme seu e-mail para anunciar' }, { status: 403 })))
  render()

  await userEvent.click(await screen.findByRole('button', { name: 'Mover para meu bairro atual' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('Confirme seu e-mail para anunciar')
  expect(screen.getByText(/Este anúncio está em Parque Cecap/)).toBeInTheDocument()
})

test('enquanto carrega mostra o esqueleto, não o texto solto "Carregando..."', () => {
  server.use(http.get('*/api/listings/l1', () => new Promise(() => {})))
  render()

  expect(screen.getByRole('status', { name: 'Carregando o anúncio' })).toBeInTheDocument()
  expect(screen.queryByText('Carregando...')).not.toBeInTheDocument()
})

test('as fotos vêm antes da categoria e a prévia mostra a primeira foto do anúncio', async () => {
  loadListing({ photos: ['http://x/a.png'], price: 300 })
  render()

  const category = await screen.findByLabelText('Categoria')
  const remove = screen.getByRole('button', { name: 'Remover foto 1' })
  expect(remove.compareDocumentPosition(category) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  const previa = screen.getByTestId('previa')
  expect(within(previa).getByText('Bicicleta')).toBeInTheDocument()
  expect(previa.querySelector('img')).toHaveAttribute('src', 'http://x/a.png')
})

test('a prévia mantém a primeira foto do anúncio ao escolher uma foto nova (as novas vão depois)', async () => {
  URL.createObjectURL = vi.fn(() => 'blob:nova')
  URL.revokeObjectURL = vi.fn()
  loadListing({ photos: ['http://x/a.png'], price: 300 })
  render()

  await userEvent.upload(await screen.findByLabelText('Adicionar fotos'), new File(['x'], 'n.png', { type: 'image/png' }))

  expect(screen.getByTestId('previa').querySelector('img')).toHaveAttribute('src', 'http://x/a.png')
})

test('sem foto no anúncio a prévia mostra a primeira foto nova', async () => {
  URL.createObjectURL = vi.fn(() => 'blob:nova')
  URL.revokeObjectURL = vi.fn()
  loadListing({ photos: [], price: 300 })
  render()

  await userEvent.upload(await screen.findByLabelText('Adicionar fotos'), new File(['x'], 'n.png', { type: 'image/png' }))

  await waitFor(() => expect(screen.getByTestId('previa').querySelector('img')).toHaveAttribute('src', 'blob:nova'))
})
