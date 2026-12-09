import { fireEvent, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import ListingDetailPage from '../ListingDetailPage'
import { server } from '../../test/server'
import { makeJwt, makeListing, makeMe } from '../../test/fixtures'
import { renderAt } from '../../test/render'
import { useAuthStore } from '../../store/authStore'

const renderDetail = () =>
  renderAt(<ListingDetailPage />, { route: '/listings/l1', path: '/listings/:id' })

test.each([
  ['registered', 'Entre ou crie uma conta para ver o contato'],
  ['neighborhood_only', 'Contato só para moradores de Vila Barros com conta.'],
] as const)('visitante vê convite para entrar ou criar conta num anúncio %s (resposta redigida)', async (visibility, texto) => {
  server.use(http.get('*/api/listings/:id', () =>
    HttpResponse.json(makeListing({
      contact_visibility: visibility, contact_phone: undefined, contact_whatsapp: undefined,
      contact_hidden_reason: 'login_required', neighborhood_name: 'Vila Barros', neighborhood_kind: 'bairro',
    }))))
  renderDetail()
  // O cabeçalho também tem "Entrar": os links do convite são procurados dentro da caixa do contato.
  const box = (await screen.findByText(texto)).parentElement!
  expect(within(box).getByRole('link', { name: 'Entrar' })).toHaveAttribute('href', '/login')
  expect(within(box).getByRole('link', { name: 'Criar conta' })).toHaveAttribute('href', '/register')
})

test('usuário logado vê o telefone de um anúncio para todos', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe())
  server.use(http.get('*/api/listings/:id', () =>
    HttpResponse.json(makeListing({ contact_visibility: 'registered', contact_phone: '11999990000' }))))
  renderDetail()
  expect(await screen.findByRole('link', { name: /ligar/i })).toHaveAttribute('href', 'tel:11999990000')
})

test('token de acesso expirado é renovado antes de buscar o anúncio para todos', async () => {
  const novo = makeJwt(900)
  useAuthStore.getState().setSession({ access_token: makeJwt(-60), refresh_token: 'r' }, makeMe())
  server.use(
    http.post('*/api/auth/refresh', () => HttpResponse.json({ access_token: novo, refresh_token: 'r2' })),
    http.get('*/api/listings/:id', ({ request }) => {
      const logado = request.headers.get('Authorization') === `Bearer ${novo}`
      return HttpResponse.json(makeListing({
        contact_visibility: 'registered', contact_phone: logado ? '11999990000' : undefined,
      }))
    }),
  )
  renderDetail()
  expect(await screen.findByRole('link', { name: /ligar/i })).toHaveAttribute('href', 'tel:11999990000')
})

test('404 mostra anúncio não encontrado', async () => {
  server.use(http.get('*/api/listings/:id', () => new HttpResponse(null, { status: 404 })))
  renderDetail()
  expect(await screen.findByText('Anúncio não encontrado.')).toBeInTheDocument()
})

test('erro do servidor mostra falha de carregamento, não "não encontrado"', async () => {
  server.use(http.get('*/api/listings/:id', () => new HttpResponse(null, { status: 500 })))
  renderDetail()
  expect(await screen.findByText('Não foi possível carregar o anúncio.')).toBeInTheDocument()
  expect(screen.queryByText('Anúncio não encontrado.')).not.toBeInTheDocument()
})

test('mostra o bairro do anúncio no detalhe', async () => {
  server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing({ neighborhood_name: 'Vila Fátima' }))))
  renderDetail()
  expect(await screen.findByText('Vila Fátima')).toBeInTheDocument()
})

test('bairro "cidade toda" aparece como "<cidade> (cidade toda)" no detalhe', async () => {
  server.use(http.get('*/api/listings/:id', () =>
    HttpResponse.json(makeListing({ neighborhood_name: 'Cunha', neighborhood_kind: 'cidade' }))))
  renderDetail()
  expect(await screen.findByText('Cunha (cidade toda)')).toBeInTheDocument()
})

test('logado de outro bairro vê o aviso que cita o bairro do anúncio', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe())
  server.use(http.get('*/api/listings/:id', () =>
    HttpResponse.json(makeListing({
      contact_visibility: 'neighborhood_only', contact_phone: undefined, contact_hidden_reason: 'neighborhood_only',
      neighborhood_name: 'Vila Barros', neighborhood_kind: 'bairro',
    }))))
  renderDetail()
  expect(await screen.findByText('Contato disponível só para moradores de Vila Barros')).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: /criar conta/i })).not.toBeInTheDocument()
})

test('logado de outro bairro num anúncio "cidade toda" vê o rótulo da cidade toda na mensagem', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe())
  server.use(http.get('*/api/listings/:id', () =>
    HttpResponse.json(makeListing({
      contact_visibility: 'neighborhood_only', contact_phone: undefined, contact_hidden_reason: 'neighborhood_only',
      neighborhood_name: 'Cunha', neighborhood_kind: 'cidade',
    }))))
  renderDetail()
  expect(await screen.findByText('Contato disponível só para moradores de Cunha (cidade toda)')).toBeInTheDocument()
})

test('logado sem e-mail confirmado vê o pedido de confirmar o e-mail', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' },
    makeMe({ email_confirmed: false, publish_refusal: 'Confirme seu e-mail para anunciar' }))
  server.use(http.get('*/api/listings/:id', () =>
    HttpResponse.json(makeListing({
      contact_visibility: 'neighborhood_only', contact_phone: undefined, contact_hidden_reason: 'email_unconfirmed',
      neighborhood_name: 'Vila Barros', neighborhood_kind: 'bairro',
    }))))
  renderDetail()
  expect(await screen.findByText('Confirme seu e-mail para ver o contato')).toBeInTheDocument()
})

describe('botão Compartilhar', () => {
  // O jsdom não tem navigator.share; os testes que o definem são desfeitos aqui, mesmo se falharem.
  afterEach(() => { delete (navigator as unknown as Record<string, unknown>).share })

  const withListing = (o: Parameters<typeof makeListing>[0]) =>
    server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing(o))))

  test('aparece para visitante num anúncio ativo', async () => {
    withListing({ status: 'active', contact_hidden_reason: 'login_required', contact_phone: undefined })
    renderDetail()
    expect(await screen.findByRole('button', { name: 'Compartilhar' })).toBeInTheDocument()
  })

  test.each([['usuário logado', 'outro'], ['dono', 'u1']])('aparece para %s', async (_, ownerId) => {
    useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ id: 'u1' }))
    withListing({ status: 'active', user_id: ownerId })
    renderDetail()
    expect(await screen.findByRole('button', { name: 'Compartilhar' })).toBeInTheDocument()
  })

  test.each(['paused', 'sold', 'expired'] as const)('não aparece num anúncio %s, com ou sem compartilhamento nativo', async status => {
    Object.defineProperty(navigator, 'share', { value: vi.fn(), configurable: true, writable: true })
    withListing({ status })
    renderDetail()
    await screen.findByText('TV 50"')
    expect(screen.queryByRole('button', { name: 'Compartilhar' })).not.toBeInTheDocument()
  })

  test('com compartilhamento nativo, o anúncio ativo mostra Compartilhar', async () => {
    Object.defineProperty(navigator, 'share', { value: vi.fn(), configurable: true, writable: true })
    withListing({ status: 'active' })
    renderDetail()
    expect(await screen.findByRole('button', { name: 'Compartilhar' })).toBeInTheDocument()
  })
})

describe('fotos do anúncio', () => {
  const fotos = (n: number) => Array.from({ length: n }, (_, i) => `https://img.test/${i + 1}.jpg`)
  const comFotos = (n: number) =>
    server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing({ photos: fotos(n) }))))
  const fotoAtual = () => screen.getByRole('img').getAttribute('src')

  test('com três fotos abre na primeira, com contador 1/3 e setas', async () => {
    comFotos(3)
    renderDetail()
    expect(await screen.findByText('1/3')).toBeInTheDocument()
    expect(fotoAtual()).toBe('https://img.test/1.jpg')
    expect(screen.getByRole('button', { name: 'Próxima foto' })).toHaveAttribute('aria-disabled', 'false')
  })

  test('a moldura da foto é 4:3 e a foto fica inteira nela, também ao trocar de foto', async () => {
    comFotos(2)
    renderDetail()
    await screen.findByText('1/2')
    const moldura = screen.getByRole('img').parentElement!
    expect(moldura).toHaveClass('aspect-[4/3]')
    expect(screen.getByRole('img')).toHaveClass('object-contain', 'h-full', 'w-full')
    expect(screen.getByRole('img').className).not.toMatch(/h-auto|max-h-/)
    await userEvent.click(screen.getByRole('button', { name: 'Próxima foto' }))
    expect(screen.getByRole('img').parentElement).toBe(moldura)
    expect(moldura).toHaveClass('aspect-[4/3]')
  })

  test('as setas avançam e voltam, sem passar do início nem do fim', async () => {
    comFotos(3)
    renderDetail()
    await screen.findByText('1/3')
    const anterior = screen.getByRole('button', { name: 'Foto anterior' })
    const proxima = screen.getByRole('button', { name: 'Próxima foto' })
    expect(anterior).toHaveAttribute('aria-disabled', 'true')
    await userEvent.click(proxima)
    await userEvent.click(proxima)
    expect(screen.getByText('3/3')).toBeInTheDocument()
    expect(fotoAtual()).toBe('https://img.test/3.jpg')
    expect(proxima).toHaveAttribute('aria-disabled', 'true')
    await userEvent.click(proxima)
    expect(screen.getByText('3/3')).toBeInTheDocument()
    await userEvent.click(anterior)
    expect(screen.getByText('2/3')).toBeInTheDocument()
  })

  test('deslizar troca a foto, e um toque curto não', async () => {
    comFotos(3)
    renderDetail()
    await screen.findByText('1/3')
    const carrossel = screen.getByRole('group', { name: 'Fotos do anúncio' })
    fireEvent.touchStart(carrossel, { touches: [{ clientX: 200, clientY: 0 }] })
    fireEvent.touchEnd(carrossel, { changedTouches: [{ clientX: 190, clientY: 0 }] })
    expect(screen.getByText('1/3')).toBeInTheDocument()
    fireEvent.touchStart(carrossel, { touches: [{ clientX: 200, clientY: 0 }] })
    fireEvent.touchEnd(carrossel, { changedTouches: [{ clientX: 150, clientY: 200 }] })
    expect(screen.getByText('1/3')).toBeInTheDocument()
    fireEvent.touchStart(carrossel, { touches: [{ clientX: 200, clientY: 0 }] })
    fireEvent.touchEnd(carrossel, { changedTouches: [{ clientX: 100, clientY: 0 }] })
    expect(screen.getByText('2/3')).toBeInTheDocument()
    fireEvent.touchStart(carrossel, { touches: [{ clientX: 100, clientY: 0 }] })
    fireEvent.touchEnd(carrossel, { changedTouches: [{ clientX: 200, clientY: 0 }] })
    expect(screen.getByText('1/3')).toBeInTheDocument()
  })

  test('pinça e gesto cancelado não trocam a foto', async () => {
    comFotos(3)
    renderDetail()
    await screen.findByText('1/3')
    const carrossel = screen.getByRole('group', { name: 'Fotos do anúncio' })
    fireEvent.touchStart(carrossel, { touches: [{ clientX: 300, clientY: 0 }, { clientX: 100, clientY: 0 }] })
    fireEvent.touchEnd(carrossel, { changedTouches: [{ clientX: 100, clientY: 0 }] })
    fireEvent.touchStart(carrossel, { touches: [{ clientX: 200, clientY: 0 }] })
    fireEvent.touchCancel(carrossel)
    fireEvent.touchEnd(carrossel, { changedTouches: [{ clientX: 50, clientY: 0 }] })
    expect(screen.getByText('1/3')).toBeInTheDocument()
  })

  test('as setas do teclado funcionam com o carrossel em foco', async () => {
    comFotos(3)
    renderDetail()
    await screen.findByText('1/3')
    screen.getByRole('group', { name: 'Fotos do anúncio' }).focus()
    await userEvent.keyboard('{ArrowRight}')
    expect(screen.getByText('2/3')).toBeInTheDocument()
    await userEvent.keyboard('{ArrowLeft}{ArrowLeft}')
    expect(screen.getByText('1/3')).toBeInTheDocument()
  })

  test('os pontinhos têm área de toque de 44 px e trocam a foto', async () => {
    comFotos(3)
    renderDetail()
    await screen.findByText('1/3')
    const ponto = screen.getByRole('button', { name: 'Foto 3' })
    expect(ponto).toHaveClass('w-11', 'h-11')
    await userEvent.click(ponto)
    expect(screen.getByText('3/3')).toBeInTheDocument()
  })

  test('com uma foto não há setas nem contador; sem foto não há carrossel', async () => {
    comFotos(1)
    const { unmount } = renderDetail()
    await screen.findByRole('img')
    expect(screen.queryByRole('button', { name: 'Próxima foto' })).not.toBeInTheDocument()
    expect(screen.queryByText('1/1')).not.toBeInTheDocument()
    expect(screen.queryByRole('group', { name: 'Fotos do anúncio' })).not.toBeInTheDocument()
    unmount()
    comFotos(0)
    renderDetail()
    await screen.findByRole('heading', { level: 1 })
    expect(screen.queryByRole('img')).not.toBeInTheDocument()
  })
})

test('aluguel mostra o preço com o período no detalhe', async () => {
  server.use(http.get('*/api/listings/:id', () =>
    HttpResponse.json(makeListing({ category: 'rent', price: 800, period: 'month' }))))
  renderDetail()
  expect(await screen.findByText(/R\$\s*800,00\/mês/)).toBeInTheDocument()
  expect(screen.getByText('Aluguel')).toBeInTheDocument()
})

describe('foto ampliada', () => {
  const fotos = (n: number) => Array.from({ length: n }, (_, i) => `https://img.test/${i + 1}.jpg`)
  const comFotos = (n: number) =>
    server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing({ photos: fotos(n) }))))
  const ampliada = () => within(screen.getByRole('dialog'))

  test('clicar na foto abre a ampliação na mesma foto, com nome acessível e fundo sem rolagem', async () => {
    comFotos(3)
    renderDetail()
    await screen.findByText('1/3')
    await userEvent.click(screen.getByRole('button', { name: 'Próxima foto' }))
    await userEvent.click(screen.getByRole('button', { name: 'Ampliar foto' }))
    const dialogo = screen.getByRole('dialog', { name: /Foto ampliada/ })
    expect(dialogo).toHaveAttribute('aria-modal', 'true')
    expect(ampliada().getByRole('img')).toHaveAttribute('src', 'https://img.test/2.jpg')
    expect(ampliada().getByText('2 de 3')).toBeInTheDocument()
    expect(document.body.style.overflow).toBe('hidden')
    expect(ampliada().getByRole('button', { name: 'Fechar' })).toHaveFocus()
  })

  test('Enter na foto abre a ampliação (também com uma foto só)', async () => {
    comFotos(1)
    renderDetail()
    const botao = await screen.findByRole('button', { name: 'Ampliar foto' })
    botao.focus()
    await userEvent.keyboard('{Enter}')
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  test('setas, botões, pontas e deslizar trocam de foto na ampliação', async () => {
    comFotos(3)
    renderDetail()
    await userEvent.click(await screen.findByRole('button', { name: 'Ampliar foto' }))
    await userEvent.keyboard('{ArrowRight}')
    expect(ampliada().getByRole('img')).toHaveAttribute('src', 'https://img.test/2.jpg')
    await userEvent.keyboard('{ArrowRight}{ArrowRight}')
    expect(ampliada().getByText('3 de 3')).toBeInTheDocument()
    await userEvent.keyboard('{ArrowLeft}')
    expect(ampliada().getByText('2 de 3')).toBeInTheDocument()
    await userEvent.click(ampliada().getByRole('button', { name: 'Foto anterior' }))
    expect(ampliada().getByText('1 de 3')).toBeInTheDocument()
    const img = ampliada().getByRole('img')
    fireEvent.touchStart(img, { touches: [{ clientX: 200, clientY: 0 }] })
    fireEvent.touchEnd(img, { touches: [], changedTouches: [{ clientX: 100, clientY: 5 }] })
    expect(ampliada().getByText('2 de 3')).toBeInTheDocument()
  })

  test('pinça amplia e, ampliada, deslizar não troca de foto', async () => {
    comFotos(3)
    renderDetail()
    await userEvent.click(await screen.findByRole('button', { name: 'Ampliar foto' }))
    const img = ampliada().getByRole('img')
    fireEvent.touchStart(img, { touches: [{ clientX: 100, clientY: 0 }, { clientX: 200, clientY: 0 }] })
    fireEvent.touchMove(img, { touches: [{ clientX: 50, clientY: 0 }, { clientX: 250, clientY: 0 }] })
    expect(img.style.transform).toBe('translate(0px, 0px) scale(2)')
    fireEvent.touchEnd(img, { touches: [], changedTouches: [{ clientX: 50, clientY: 0 }] })
    fireEvent.touchStart(img, { touches: [{ clientX: 200, clientY: 0 }] })
    fireEvent.touchEnd(img, { touches: [], changedTouches: [{ clientX: 100, clientY: 0 }] })
    expect(ampliada().getByText('1 de 3')).toBeInTheDocument()
  })

  test('ampliada, um dedo arrasta a foto dentro do limite e trocar de foto zera', async () => {
    comFotos(3)
    renderDetail()
    await userEvent.click(await screen.findByRole('button', { name: 'Ampliar foto' }))
    const img = ampliada().getByRole('img')
    fireEvent.touchStart(img, { touches: [{ clientX: 100, clientY: 0 }, { clientX: 200, clientY: 0 }] })
    fireEvent.touchMove(img, { touches: [{ clientX: 50, clientY: 0 }, { clientX: 250, clientY: 0 }] })
    fireEvent.touchEnd(img, { touches: [], changedTouches: [{ clientX: 50, clientY: 0 }] })
    fireEvent.touchStart(img, { touches: [{ clientX: 200, clientY: 100 }] })
    fireEvent.touchMove(img, { touches: [{ clientX: 170, clientY: 80 }] })
    expect(img.style.transform).toBe('translate(-30px, -20px) scale(2)')
    fireEvent.touchMove(img, { touches: [{ clientX: -5000, clientY: 5000 }] })
    expect(img.style.transform).toBe(`translate(-${window.innerWidth / 2}px, ${window.innerHeight / 2}px) scale(2)`)
    fireEvent.touchEnd(img, { touches: [], changedTouches: [{ clientX: 0, clientY: 0 }] })
    await userEvent.keyboard('{ArrowRight}')
    expect(ampliada().getByRole('img').style.transform).toBe('translate(0px, 0px) scale(1)')
  })

  test('clicar na foto tira o foco do botão, mas Esc ainda fecha', async () => {
    comFotos(2)
    renderDetail()
    await userEvent.click(await screen.findByRole('button', { name: 'Ampliar foto' }))
    await userEvent.click(ampliada().getByRole('img'))
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  test('com o foco no próprio diálogo, Shift+Tab vai ao último botão e Tab ao primeiro', async () => {
    comFotos(3)
    renderDetail()
    await userEvent.click(await screen.findByRole('button', { name: 'Ampliar foto' }))
    await userEvent.click(ampliada().getByRole('img'))
    expect(screen.getByRole('dialog')).toHaveFocus()
    await userEvent.tab({ shift: true })
    expect(ampliada().getByRole('button', { name: 'Próxima foto' })).toHaveFocus()
    screen.getByRole('dialog').focus()
    await userEvent.tab()
    expect(ampliada().getByRole('button', { name: 'Fechar' })).toHaveFocus()
  })

  test('Esc com o alvo em document.body fecha, e sem listener sobrando depois', async () => {
    comFotos(2)
    renderDetail()
    const abrir = async () => userEvent.click(await screen.findByRole('button', { name: 'Ampliar foto' }))
    await abrir()
    fireEvent.keyDown(document.body, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    fireEvent.keyDown(document, { key: 'Escape' })
    fireEvent.keyDown(document.body, { key: 'ArrowRight' })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    await abrir()
    expect(ampliada().getByText('1 de 2')).toBeInTheDocument()
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  test('nas pontas, anterior e próxima ficam desabilitadas e fora do Tab', async () => {
    comFotos(2)
    renderDetail()
    await userEvent.click(await screen.findByRole('button', { name: 'Ampliar foto' }))
    expect(ampliada().getByRole('button', { name: 'Foto anterior' })).toBeDisabled()
    await userEvent.tab()
    expect(ampliada().getByRole('button', { name: 'Próxima foto' })).toHaveFocus()
    await userEvent.tab()
    expect(ampliada().getByRole('button', { name: 'Fechar' })).toHaveFocus()
    await userEvent.click(ampliada().getByRole('button', { name: 'Próxima foto' }))
    expect(ampliada().getByRole('button', { name: 'Próxima foto' })).toBeDisabled()
    await userEvent.tab()
    expect(screen.getByRole('dialog')).toContainElement(document.activeElement as HTMLElement)
  })

  test.each(['Esc', 'Fechar'])('%s fecha, devolve o foco à galeria e libera a rolagem', async (como) => {
    comFotos(2)
    renderDetail()
    await userEvent.click(await screen.findByRole('button', { name: 'Ampliar foto' }))
    if (como === 'Esc') await userEvent.keyboard('{Escape}')
    else await userEvent.click(ampliada().getByRole('button', { name: 'Fechar' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Ampliar foto' })).toHaveFocus()
    expect(document.body.style.overflow).not.toBe('hidden')
  })

  test('Tab fica preso dentro da ampliação', async () => {
    comFotos(2)
    renderDetail()
    await userEvent.click(await screen.findByRole('button', { name: 'Ampliar foto' }))
    for (let i = 0; i < 6; i++) {
      await userEvent.tab()
      expect(screen.getByRole('dialog')).toContainElement(document.activeElement as HTMLElement)
    }
  })
})

describe('denunciar o anúncio', () => {
  const withListing = (o: Parameters<typeof makeListing>[0] = {}) =>
    server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing({ user_id: 'dono', ...o }))))
  const login = (o: Parameters<typeof makeMe>[0] = {}) =>
    useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ email_confirmed: true, ...o }))
  // Guarda o corpo de cada denúncia enviada e responde com `respond`.
  function serveReport(respond: () => Response) {
    const bodies: unknown[] = []
    server.use(http.post('*/api/listings/:id/reports', async ({ request }) => {
      bodies.push(await request.json())
      return respond()
    }))
    return bodies
  }
  const openForm = async () => userEvent.click(await screen.findByRole('button', { name: 'Denunciar anúncio' }))
  const region = () => screen.getByRole('region', { name: 'Denunciar anúncio' })

  test('visitante que toca em Denunciar é convidado a entrar', async () => {
    withListing({ contact_hidden_reason: 'login_required', contact_phone: undefined })
    renderDetail()
    await openForm()
    expect(within(region()).getByText('Entre na sua conta para denunciar um anúncio.')).toBeInTheDocument()
    expect(within(region()).getByRole('link', { name: 'Entrar' })).toHaveAttribute('href', '/login')
    expect(screen.queryByRole('radio')).not.toBeInTheDocument()
  })

  test('conta sem e-mail confirmado é avisada de que precisa confirmar', async () => {
    login({ email_confirmed: false })
    withListing()
    renderDetail()
    await openForm()
    expect(within(region()).getByText('Confirme seu e-mail para denunciar.')).toBeInTheDocument()
    expect(screen.queryByRole('radio')).not.toBeInTheDocument()
  })

  test('o dono não vê o botão no próprio anúncio', async () => {
    login({ id: 'dono' })
    withListing()
    renderDetail()
    await screen.findByText('TV 50"')
    expect(screen.queryByRole('button', { name: 'Denunciar anúncio' })).not.toBeInTheDocument()
  })

  test('mostra os cinco motivos e envia o escolhido com o texto', async () => {
    login()
    withListing()
    const bodies = serveReport(() => HttpResponse.json({ message: 'Obrigado, vamos analisar' }, { status: 201 }))
    renderDetail()
    await openForm()
    expect(screen.getAllByRole('radio').map(r => r.closest('label')!.textContent))
      .toEqual(['Golpe ou fraude', 'Item proibido', 'Conteúdo ofensivo', 'Repetido ou spam', 'Outro'])

    await userEvent.click(screen.getByRole('radio', { name: 'Golpe ou fraude' }))
    await userEvent.type(screen.getByLabelText(/Detalhes/), 'Pediu Pix adiantado')
    await userEvent.click(screen.getByRole('button', { name: 'Enviar denúncia' }))

    expect(await screen.findByText('Obrigado, vamos analisar')).toBeInTheDocument()
    expect(bodies).toEqual([{ reason: 'golpe', details: 'Pediu Pix adiantado' }])
    expect(screen.queryByRole('button', { name: 'Enviar denúncia' })).not.toBeInTheDocument()
  })

  test('sem motivo escolhido, não envia e pede um motivo', async () => {
    login()
    withListing()
    const bodies = serveReport(() => HttpResponse.json({ message: 'Obrigado, vamos analisar' }, { status: 201 }))
    renderDetail()
    await openForm()
    await userEvent.click(screen.getByRole('button', { name: 'Enviar denúncia' }))
    expect(await screen.findByText('Escolha um motivo.')).toBeInTheDocument()
    expect(bodies).toEqual([])
  })

  test('com o formulário aberto, o título "Denunciar anúncio" continua na tela e os detalhes são obrigatórios', async () => {
    login()
    withListing()
    renderDetail()
    await openForm()
    expect(screen.getByRole('heading', { name: 'Denunciar anúncio' })).toBeInTheDocument()
    expect(screen.getByLabelText('Detalhes (obrigatório)')).toBeInTheDocument()
  })

  test.each(['Golpe ou fraude', 'Repetido ou spam'])('motivo "%s" sem detalhes mostra o erro no campo e não envia', async name => {
    login()
    withListing()
    const bodies = serveReport(() => HttpResponse.json({ message: 'Obrigado' }, { status: 201 }))
    renderDetail()
    await openForm()
    await userEvent.click(screen.getByRole('radio', { name }))
    await userEvent.click(screen.getByRole('button', { name: 'Enviar denúncia' }))
    expect(await screen.findByText('Conte o que há de errado com o anúncio.')).toHaveAttribute('id', 'report-details-erro')
    expect(bodies).toEqual([])
  })

  test('"Outro" sem texto é recusado antes de enviar', async () => {
    login()
    withListing()
    const bodies = serveReport(() => HttpResponse.json({ message: 'Obrigado, vamos analisar' }, { status: 201 }))
    renderDetail()
    await openForm()
    await userEvent.click(screen.getByRole('radio', { name: 'Outro' }))
    await userEvent.type(screen.getByLabelText(/Detalhes/), '   ')
    await userEvent.click(screen.getByRole('button', { name: 'Enviar denúncia' }))
    expect(await screen.findByText('Conte o que há de errado com o anúncio.')).toBeInTheDocument()
    expect(screen.getByLabelText(/Detalhes/)).toHaveAttribute('aria-invalid', 'true')
    expect(bodies).toEqual([])
  })

  test('texto acima de 500 caracteres é recusado antes de enviar', async () => {
    login()
    withListing()
    const bodies = serveReport(() => HttpResponse.json({ message: 'Obrigado, vamos analisar' }, { status: 201 }))
    renderDetail()
    await openForm()
    await userEvent.click(screen.getByRole('radio', { name: 'Item proibido' }))
    fireEvent.change(screen.getByLabelText(/Detalhes/), { target: { value: 'a'.repeat(501) } })
    expect(screen.getByText('501/500')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Enviar denúncia' }))
    expect(await screen.findByText('O texto pode ter até 500 caracteres.')).toBeInTheDocument()
    expect(bodies).toEqual([])
  })

  test('a recusa da API num campo aparece junto dele', async () => {
    login()
    withListing()
    serveReport(() => HttpResponse.json({ error: 'o texto pode ter até 500 caracteres', field: 'details' }, { status: 400 }))
    renderDetail()
    await openForm()
    await userEvent.click(screen.getByRole('radio', { name: 'Repetido ou spam' }))
    await userEvent.type(screen.getByLabelText(/Detalhes/), 'repetido')
    await userEvent.click(screen.getByRole('button', { name: 'Enviar denúncia' }))
    expect(await screen.findByText('o texto pode ter até 500 caracteres')).toHaveAttribute('id', 'report-details-erro')
    expect(screen.getByRole('button', { name: 'Enviar denúncia' })).toBeInTheDocument()
  })

  test('denunciar de novo mostra a mensagem da API (409) sem formulário', async () => {
    login()
    withListing()
    serveReport(() => HttpResponse.json({ error: 'Você já denunciou este anúncio. Vamos analisar.' }, { status: 409 }))
    renderDetail()
    await openForm()
    await userEvent.click(screen.getByRole('radio', { name: 'Conteúdo ofensivo' }))
    await userEvent.type(screen.getByLabelText(/Detalhes/), 'texto')
    await userEvent.click(screen.getByRole('button', { name: 'Enviar denúncia' }))
    expect(await screen.findByText('Você já denunciou este anúncio. Vamos analisar.')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Enviar denúncia' })).not.toBeInTheDocument()
  })

  test('outro erro da API aparece e o formulário continua', async () => {
    login()
    withListing()
    serveReport(() => HttpResponse.json({ error: 'Confirme seu e-mail para denunciar' }, { status: 403 }))
    renderDetail()
    await openForm()
    await userEvent.click(screen.getByRole('radio', { name: 'Golpe ou fraude' }))
    await userEvent.type(screen.getByLabelText(/Detalhes/), 'texto')
    await userEvent.click(screen.getByRole('button', { name: 'Enviar denúncia' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Confirme seu e-mail para denunciar')
    expect(screen.getByRole('button', { name: 'Enviar denúncia' })).toBeEnabled()
  })

  test('falha de rede mostra um aviso genérico', async () => {
    login()
    withListing()
    serveReport(() => HttpResponse.error())
    renderDetail()
    await openForm()
    await userEvent.click(screen.getByRole('radio', { name: 'Golpe ou fraude' }))
    await userEvent.type(screen.getByLabelText(/Detalhes/), 'texto')
    await userEvent.click(screen.getByRole('button', { name: 'Enviar denúncia' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Não foi possível enviar a denúncia. Tente de novo.')
  })

  test('Cancelar fecha o formulário', async () => {
    login()
    withListing()
    renderDetail()
    await openForm()
    await userEvent.click(screen.getByRole('button', { name: 'Cancelar' }))
    expect(screen.queryByRole('radio')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Denunciar anúncio' })).toBeInTheDocument()
  })
})

describe('layout e estados do detalhe', () => {
  const withListing = (o: Parameters<typeof makeListing>[0]) =>
    server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing(o))))

  test('ordem do DOM: foto, título e preço, descrição, contato, compartilhar, denunciar', async () => {
    withListing({ photos: ['/a.jpg'], description: 'Descrição longa', contact_hidden_reason: 'login_required', contact_phone: undefined })
    renderDetail()
    const title = await screen.findByRole('heading', { name: 'TV 50"' })
    const nodes = [
      screen.getByRole('img'),
      title,
      screen.getByRole('heading', { level: 2, name: 'Descrição' }),
      screen.getByText('Descrição longa'),
      screen.getByText('Entre ou crie uma conta para ver o contato'),
      screen.getByRole('button', { name: 'Compartilhar' }),
      screen.getByRole('button', { name: 'Denunciar anúncio' }),
    ]
    nodes.slice(1).forEach((n, i) => {
      expect(nodes[i].compareDocumentPosition(n) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    })
  })

  test('duas colunas no desktop; a coluna do contato acompanha a rolagem sem ancestral com overflow-hidden', async () => {
    withListing({ photos: ['/a.jpg'] })
    renderDetail()
    const side = await screen.findByTestId('detail-side')
    expect(side).toHaveClass('lg:sticky', 'lg:self-start')
    expect(side).toContainElement(screen.getByTestId('contact-block'))
    expect(side.className).toMatch(/lg:top-(20|\d{2,})/)
    expect(side.className).not.toMatch(/\bz-/)
    for (let el = side.parentElement; el && el.tagName !== 'MAIN'; el = el.parentElement) {
      expect(el.className).not.toMatch(/overflow-/)
    }
    expect(side.parentElement).toHaveClass('lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]')
    // O arredondamento fica na galeria.
    expect(screen.getByRole('img').parentElement).toHaveClass('overflow-hidden')
  })

  test('sem foto, uma coluna só', async () => {
    withListing({ photos: [] })
    renderDetail()
    const side = await screen.findByTestId('detail-side')
    expect(screen.queryByRole('img')).not.toBeInTheDocument()
    expect(side.parentElement!.className).not.toMatch(/lg:grid-cols/)
  })

  test('mostra a data quando passou de um ano', async () => {
    withListing({ created_at: '2020-03-15T12:00:00Z' })
    renderDetail()
    expect(await screen.findByText('Publicado em 15/03/2020')).toBeInTheDocument()
  })

  test('o link de volta tem nome acessível, alvo de 44 px e foco visível', async () => {
    withListing({})
    renderDetail()
    const back = await screen.findByRole('link', { name: 'Voltar aos anúncios' })
    expect(back).toHaveClass('min-h-11')
    expect(back.className).toContain('focus-visible:outline')
  })

  test('foto em retrato aparece inteira (object-contain, preenchendo a moldura 4:3)', async () => {
    withListing({ photos: ['/a.jpg'] })
    renderDetail()
    const img = await screen.findByRole('img')
    expect(img).toHaveClass('object-contain')
    expect(img).not.toHaveClass('object-cover')
    expect(img).toHaveClass('h-full', 'w-full')
  })

  test('mostra há quanto tempo foi publicado e o link de volta', async () => {
    withListing({ created_at: new Date().toISOString() })
    renderDetail()
    expect(await screen.findByText('Publicado hoje')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /voltar aos anúncios/i })).toHaveAttribute('href', '/')
  })

  test('WhatsApp de quem anuncia vira "Conversar no WhatsApp"', async () => {
    withListing({ contact_whatsapp: '11988887777' })
    renderDetail()
    expect(await screen.findByRole('link', { name: /conversar no whatsapp/i })).toHaveAttribute(
      'href',
      `https://wa.me/5511988887777?text=${encodeURIComponent(`Olá! Vi seu anúncio "TV 50"" no Cecap Marketplace: ${window.location.origin}/s/l1`)}`,
    )
  })

  test('mostra esqueleto enquanto carrega', async () => {
    server.use(http.get('*/api/listings/:id', async () => { await new Promise(r => setTimeout(r, 50)); return HttpResponse.json(makeListing()) }))
    renderDetail()
    expect(screen.getByTestId('detail-skeleton')).toBeInTheDocument()
    await screen.findByRole('heading', { name: 'TV 50"' })
    expect(screen.queryByTestId('detail-skeleton')).not.toBeInTheDocument()
  })

  test('404 oferece "Ver outros anúncios"', async () => {
    server.use(http.get('*/api/listings/:id', () => new HttpResponse(null, { status: 404 })))
    renderDetail()
    expect(await screen.findByRole('link', { name: 'Ver outros anúncios' })).toHaveAttribute('href', '/')
  })

  test('erro oferece "Tentar de novo", que busca outra vez', async () => {
    let calls = 0
    server.use(http.get('*/api/listings/:id', () =>
      ++calls === 1 ? new HttpResponse(null, { status: 500 }) : HttpResponse.json(makeListing())))
    renderDetail()
    await userEvent.click(await screen.findByRole('button', { name: 'Tentar de novo' }))
    expect(await screen.findByRole('heading', { name: 'TV 50"' })).toBeInTheDocument()
  })

  test('resposta lenta do anúncio anterior não sobrescreve o atual', async () => {
    let release!: () => void
    const slow = new Promise<void>(r => { release = r })
    server.use(http.get('*/api/listings/:id', async ({ params }) => {
      if (params.id === 'a') { await slow; return HttpResponse.json(makeListing({ id: 'a', title: 'Anúncio A' })) }
      return HttpResponse.json(makeListing({ id: 'b', title: 'Anúncio B' }))
    }))
    const { Link } = await import('react-router-dom')
    renderAt(<><Link to="/listings/b">ir para B</Link><ListingDetailPage /></>, { route: '/listings/a', path: '/listings/:id' })
    await userEvent.click(screen.getByRole('link', { name: 'ir para B' }))
    expect(await screen.findByRole('heading', { name: 'Anúncio B' })).toBeInTheDocument()
    release()
    await new Promise(r => setTimeout(r, 30))
    expect(screen.getByRole('heading', { name: 'Anúncio B' })).toBeInTheDocument()
    expect(screen.queryByText('Anúncio A')).not.toBeInTheDocument()
  })
})

test.each([['sale', 'Vendido'], ['giveaway', 'Doado'], ['rent', 'Alugado'], ['wanted', 'Encerrado']] as const)(
  'anúncio encerrado de %s mostra o rótulo %s', async (category, label) => {
    server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing({ category, status: 'sold' }))))
    renderDetail()
    expect(await screen.findByText(label, { selector: 'span' })).toBeInTheDocument()
  })

test('imóvel mostra categoria, finalidade e tipo, o preço por período e "Alugado" quando encerrado', async () => {
  server.use(http.get('*/api/listings/:id', () =>
    HttpResponse.json(makeListing({
      category: 'property', purpose: 'rent', property_type: 'house', period: 'month', price: 1500, status: 'sold',
      contact_visibility: 'registered', neighborhood_name: 'Vila Barros', neighborhood_kind: 'bairro',
    }))))
  renderDetail()
  expect(await screen.findByText('Imóveis · Aluguel · Casa')).toBeInTheDocument()
  expect(screen.getByText('Alugado')).toBeInTheDocument()
  expect(screen.getByText(/1\.500,00\s*\/\s*mês/)).toBeInTheDocument()
})

describe('descrição', () => {
  const withListing = (o: Parameters<typeof makeListing>[0]) =>
    server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing(o))))

  test('a descrição tem seção própria, com título, fora do cartão de contato', async () => {
    withListing({ description: 'Pouco usada, com nota fiscal.' })
    renderDetail()
    const section = await screen.findByRole('region', { name: 'Descrição' })
    expect(within(section).getByText('Pouco usada, com nota fiscal.')).toBeInTheDocument()
    expect(screen.getByTestId('detail-side')).not.toContainElement(section)
  })

  test('sem descrição, a seção avisa em vez de sumir', async () => {
    withListing({ description: '' })
    renderDetail()
    expect(await screen.findByText('Quem anunciou não escreveu uma descrição.')).toBeInTheDocument()
  })
})

test('no celular, a barra fixa leva ao cartão de contato', async () => {
  server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing({}))))
  renderDetail()
  const link = await screen.findByRole('link', { name: 'Falar com quem anuncia' })
  expect(link).toHaveAttribute('href', '#contato')
  expect(screen.getByTestId('detail-side')).toHaveAttribute('id', 'contato')
})


test('a barra fixa existe com login_required e some quando não leva a uma ação', async () => {
  const withListing = (o: Parameters<typeof makeListing>[0]) =>
    server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing(o))))
  withListing({ contact_hidden_reason: 'login_required', contact_phone: undefined, contact_whatsapp: undefined })
  renderDetail()
  expect(await screen.findByRole('link', { name: 'Falar com quem anuncia' })).toBeInTheDocument()
})

test.each(['email_unconfirmed', 'neighborhood_only', 'contact_limit'] as const)('sem a barra fixa com %s', async reason => {
  server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing({
    contact_visibility: 'neighborhood_only', contact_phone: undefined, contact_whatsapp: undefined, contact_hidden_reason: reason,
  }))))
  renderDetail()
  await screen.findByTestId('contact-block')
  expect(screen.queryByRole('link', { name: 'Falar com quem anuncia' })).not.toBeInTheDocument()
})

test('o cartão "Quem anuncia" mostra primeiro nome, mês de entrada e anúncios ativos (plural e singular)', async () => {
  server.use(http.get('*/api/listings/:id', () =>
    HttpResponse.json(makeListing({ owner: { first_name: 'Ana', member_since: '2026-11', active_listings: 3 } }))))
  const { unmount } = renderDetail()
  const card = await screen.findByTestId('owner-card')
  expect(within(card).getByRole('heading', { name: 'Quem anuncia' })).toBeInTheDocument()
  expect(card).toHaveTextContent('Ana · no Cecap desde nov/2026 · 3 anúncios ativos')
  unmount()

  server.use(http.get('*/api/listings/:id', () =>
    HttpResponse.json(makeListing({ owner: { first_name: 'Ana', member_since: '2026-11', active_listings: 1 } }))))
  renderDetail()
  expect(await screen.findByTestId('owner-card')).toHaveTextContent('Ana · no Cecap desde nov/2026 · 1 anúncio ativo')
})

test('sem owner na resposta (API antiga) o detalhe abre sem o cartão', async () => {
  server.use(http.get('*/api/listings/:id', () => HttpResponse.json(makeListing())))
  renderDetail()
  expect(await screen.findByTestId('contact-block')).toBeInTheDocument()
  expect(screen.queryByTestId('owner-card')).not.toBeInTheDocument()
  expect(screen.queryByText('Quem anuncia')).not.toBeInTheDocument()
})
