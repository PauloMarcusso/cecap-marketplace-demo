import { act, cleanup, render, screen, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { server } from '../../test/server'
import { useEffect } from 'react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes, useNavigate, type NavigateFunction } from 'react-router-dom'
import Layout from '../Layout'
import { renderAt } from '../../test/render'
import { useAuthStore } from '../../store/authStore'
import { useOpenReportsStore } from '../../store/openReportsStore'
import { makeMe } from '../../test/fixtures'
import type { Me } from '../../api/types'

// O menu do celular (aberto) e o grupo do desktop têm os mesmos links; aqui se escolhe o menu.
const menu = () => within(document.getElementById('menu-conta')!)

function loginAs(isAdmin = false, publish_refusal?: Me['publish_refusal']) {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ is_admin: isAdmin, publish_refusal }))
}

test('visitante vê o link de Entrar e não tem menu', () => {
  renderAt(<Layout><p>conteúdo</p></Layout>)
  expect(screen.getByRole('link', { name: 'Entrar' })).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Menu' })).not.toBeInTheDocument()
})

test('cabeçalho compacto: marca com "Cecap" em destaque e "Anunciar" como único botão preenchido', () => {
  loginAs()
  renderAt(<Layout><p>conteúdo</p></Layout>)
  const brand = screen.getByRole('link', { name: 'Cecap Marketplace' })
  expect(brand).toHaveAttribute('href', '/')
  expect(screen.getByText('Cecap', { selector: 'span' })).toHaveClass('font-bold')
  expect(screen.getByText('Marketplace')).toHaveClass('hidden', 'sm:inline')
  expect(screen.getByRole('link', { name: '+ Anunciar' })).toHaveClass('bg-primary', 'text-white')
  expect(screen.getByRole('button', { name: 'Menu' })).not.toHaveClass('bg-primary')
  expect(screen.getByRole('link', { name: 'Cecap Marketplace' })).not.toHaveClass('bg-primary')
})

test('cabeçalho, aviso e rodapé usam sempre o container de 1120 px, em qualquer largura de conteúdo', () => {
  for (const width of ['leitura', 'formulario', 'lista', 'legal'] as const) {
    renderAt(<Layout width={width}><p>conteúdo</p></Layout>)
    expect(screen.getByRole('link', { name: 'Cecap Marketplace' }).parentElement).toHaveClass('max-w-[1120px]')
    expect(screen.getByRole('contentinfo').firstElementChild).toHaveClass('max-w-[1120px]')
    cleanup()
  }
})

test.each([
  ['leitura', 'max-w-3xl'],
  ['formulario', 'max-w-xl'],
  ['lista', 'max-w-[1120px]'],
  ['legal', 'max-w-[720px]'],
] as const)('conteúdo do tipo %s usa %s, nunca a coluna de 512 px', (width, cls) => {
  renderAt(<Layout width={width}><p>conteúdo</p></Layout>)
  expect(screen.getByRole('main')).toHaveClass(cls)
  // Item flex com mx-auto encolhe ao conteúdo sem w-full: estoura em 360 px ou fica estreito em 1280.
  expect(screen.getByRole('main')).toHaveClass('w-full')
  expect(screen.getByRole('main')).not.toHaveClass('max-w-lg')
})

test('o rodapé fica ancorado embaixo, traz o e-mail de suporte e não traz a frase do projeto', () => {
  renderAt(<Layout><p>conteúdo</p></Layout>)
  const footer = screen.getByRole('contentinfo')
  expect(footer).toHaveClass('mt-auto')
  expect(footer.parentElement).toHaveClass('min-h-screen', 'flex', 'flex-col')
  expect(within(footer).queryByText(/classificados de bairro/)).not.toBeInTheDocument()
  expect(within(footer).getByRole('link', { name: 'suporte@cecap.example' })).toHaveAttribute('href', 'mailto:suporte@cecap.example')
})

test('visitante vê Anunciar (para /listings/new) e Criar conta', () => {
  renderAt(<Layout><p>conteúdo</p></Layout>)
  expect(screen.getByRole('link', { name: '+ Anunciar' })).toHaveAttribute('href', '/listings/new')
  expect(screen.getByRole('link', { name: 'Criar conta' })).toHaveAttribute('href', '/register')
})

test('desktop: links da conta ficam à vista (lg:) e o menu só vale no celular', () => {
  loginAs(true)
  renderAt(<Layout><p>conteúdo</p></Layout>)
  const group = screen.getByRole('group', { name: 'Conta' })
  expect(group).toHaveClass('hidden', 'lg:flex')
  expect(within(group).getByRole('link', { name: 'Meu painel' })).toHaveAttribute('href', '/my-listings')
  expect(within(group).getByRole('link', { name: 'Minha conta' })).toHaveAttribute('href', '/account')
  expect(within(group).getByRole('link', { name: 'Admin' })).toHaveAttribute('href', '/admin')
  expect(screen.getByRole('button', { name: 'Menu' })).toHaveClass('lg:hidden')
})

test('desktop: quem não é admin não vê Admin', () => {
  loginAs(false)
  renderAt(<Layout><p>conteúdo</p></Layout>)
  expect(within(screen.getByRole('group', { name: 'Conta' })).queryByRole('link', { name: /Admin/ })).not.toBeInTheDocument()
})

test('logado: links da conta ficam num menu recolhido', async () => {
  loginAs()
  renderAt(<Layout><p>conteúdo</p></Layout>)
  expect(screen.getByRole('link', { name: '+ Anunciar' })).toBeInTheDocument()
  const toggle = screen.getByRole('button', { name: 'Menu' })
  expect(toggle).toHaveAttribute('aria-expanded', 'false')
  expect(document.getElementById('menu-conta')).toBeNull()

  await userEvent.click(toggle)
  expect(toggle).toHaveAttribute('aria-expanded', 'true')
  expect(menu().getByRole('link', { name: 'Meu painel' })).toBeInTheDocument()
  expect(menu().getByRole('link', { name: 'Minha conta' })).toBeInTheDocument()
  expect(menu().getByRole('button', { name: 'Sair' })).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: 'Admin' })).not.toBeInTheDocument()
})

describe('item Admin do menu', () => {
  beforeEach(() => useOpenReportsStore.setState({ open: null }))

  // Responde ao contador de denúncias abertas e conta as chamadas.
  function serveCount(respond: () => Response) {
    const calls = { n: 0 }
    server.use(http.get('*/api/admin/reports/open-count', () => { calls.n++; return respond() }))
    return calls
  }

  test('admin vê o link Admin com quantas denúncias estão abertas', async () => {
    serveCount(() => HttpResponse.json({ open: 3 }))
    loginAs(true)
    renderAt(<Layout><p>conteúdo</p></Layout>)
    await userEvent.click(screen.getByRole('button', { name: 'Menu' }))
    const link = await menu().findByRole('link', { name: 'Admin 3 denúncias abertas' })
    expect(link).toHaveAttribute('href', '/admin')
  })

  test('o badge de denúncias aparece também no link Admin do desktop', async () => {
    serveCount(() => HttpResponse.json({ open: 4 }))
    loginAs(true)
    renderAt(<Layout><p>conteúdo</p></Layout>)
    const link = await within(screen.getByRole('group', { name: 'Conta' })).findByRole('link', { name: 'Admin 4 denúncias abertas' })
    expect(link).toHaveAttribute('href', '/admin')
  })

  test('uma denúncia aberta fica no singular', async () => {
    serveCount(() => HttpResponse.json({ open: 1 }))
    loginAs(true)
    renderAt(<Layout><p>conteúdo</p></Layout>)
    await userEvent.click(screen.getByRole('button', { name: 'Menu' }))
    expect(await menu().findByRole('link', { name: 'Admin 1 denúncia aberta' })).toBeInTheDocument()
  })

  test('sem denúncias abertas, o item é só Admin', async () => {
    const calls = serveCount(() => HttpResponse.json({ open: 0 }))
    loginAs(true)
    renderAt(<Layout><p>conteúdo</p></Layout>)
    await vi.waitFor(() => expect(calls.n).toBe(1))
    await userEvent.click(screen.getByRole('button', { name: 'Menu' }))
    expect(menu().getByRole('link', { name: 'Admin' })).toBeInTheDocument()
  })

  test('se o contador falha, o item continua, sem número', async () => {
    const calls = serveCount(() => new HttpResponse(null, { status: 500 }))
    loginAs(true)
    renderAt(<Layout><p>conteúdo</p></Layout>)
    await vi.waitFor(() => expect(calls.n).toBe(1))
    await userEvent.click(screen.getByRole('button', { name: 'Menu' }))
    expect(menu().getByRole('link', { name: 'Admin' })).toBeInTheDocument()
  })

  test('quem não é admin não pede o contador', async () => {
    const calls = serveCount(() => HttpResponse.json({ open: 3 }))
    loginAs(false)
    renderAt(<Layout><p>conteúdo</p></Layout>)
    await userEvent.click(screen.getByRole('button', { name: 'Menu' }))
    expect(screen.queryByRole('link', { name: /Admin/ })).not.toBeInTheDocument()
    expect(calls.n).toBe(0)
  })
})

test.each([
  ['cadastro completo', undefined, true],
  ['sem e-mail confirmado', 'Confirme seu e-mail para anunciar', false],
  ['sem telefone', 'Informe um telefone ou WhatsApp para anunciar', false],
] as const)('"+ Anunciar" com %s (recusa: %s): visível = %s', (_, refusal, visible) => {
  loginAs(false, refusal)
  renderAt(<Layout><p>conteúdo</p></Layout>)
  const link = screen.queryByRole('link', { name: '+ Anunciar' })
  if (visible) expect(link).toBeInTheDocument()
  else expect(link).not.toBeInTheDocument()
})

test('itens do menu navegam', async () => {
  loginAs()
  renderAt(<Layout><p>conteúdo</p></Layout>)
  await userEvent.click(screen.getByRole('button', { name: 'Menu' }))
  await userEvent.click(menu().getByRole('link', { name: 'Meu painel' }))
  expect(screen.getByText('outra página: /my-listings')).toBeInTheDocument()
})

test('"Minha conta" no menu leva a /account', async () => {
  loginAs()
  renderAt(<Layout><p>conteúdo</p></Layout>)
  await userEvent.click(screen.getByRole('button', { name: 'Menu' }))
  await userEvent.click(menu().getByRole('link', { name: 'Minha conta' }))
  expect(screen.getByText('outra página: /account')).toBeInTheDocument()
})

test('Sair encerra a sessão', async () => {
  loginAs()
  renderAt(<Layout><p>conteúdo</p></Layout>)
  await userEvent.click(screen.getByRole('button', { name: 'Menu' }))
  await userEvent.click(menu().getByRole('button', { name: 'Sair' }))
  expect(useAuthStore.getState().tokens).toBeNull()
})

// Expõe o navigate do router para o teste mudar de rota sem clicar na página.
function GrabNavigate({ onReady }: { onReady: (navigate: NavigateFunction) => void }) {
  const navigate = useNavigate()
  useEffect(() => onReady(navigate), [navigate, onReady])
  return null
}

describe('menu aberto fecha sozinho', () => {
  async function openMenu() {
    const toggle = screen.getByRole('button', { name: 'Menu' })
    await userEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    return toggle
  }

  test('com Escape', async () => {
    loginAs()
    renderAt(<Layout><p>conteúdo</p></Layout>)
    const toggle = await openMenu()

    await userEvent.keyboard('{Escape}')

    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(document.getElementById('menu-conta')).toBeNull()
  })

  test('com clique fora do menu', async () => {
    loginAs()
    renderAt(<Layout><p>conteúdo</p></Layout>)
    const toggle = await openMenu()

    await userEvent.click(screen.getByText('conteúdo'))

    expect(toggle).toHaveAttribute('aria-expanded', 'false')
  })

  test('clique dentro do menu não fecha antes de navegar', async () => {
    loginAs()
    renderAt(<Layout><p>conteúdo</p></Layout>)
    await openMenu()

    await userEvent.click(menu().getByRole('link', { name: 'Meu painel' }))

    expect(screen.getByText('outra página: /my-listings')).toBeInTheDocument()
  })

  test('quando a rota muda sem desmontar o Layout (ex.: voltar do navegador)', async () => {
    loginAs()
    let navigate: NavigateFunction | undefined
    render(
      <MemoryRouter initialEntries={['/a']}>
        <GrabNavigate onReady={n => { navigate = n }} />
        <Layout>
          <Routes>
            <Route path="/a" element={<p>página a</p>} />
            <Route path="/b" element={<p>página b</p>} />
          </Routes>
        </Layout>
      </MemoryRouter>,
    )
    const toggle = await openMenu()

    act(() => { void navigate!('/b') })

    expect(screen.getByText('página b')).toBeInTheDocument()
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
  })
})

describe('aviso de e-mail não confirmado', () => {
  const unconfirmed = () => useAuthStore.getState().setSession(
    { access_token: 'a', refresh_token: 'r' },
    makeMe({ email_confirmed: false, publish_refusal: 'Confirme seu e-mail para anunciar' }),
  )

  test('não aparece para visitante nem para quem confirmou', () => {
    renderAt(<Layout><p>conteúdo</p></Layout>)
    expect(screen.queryByRole('button', { name: 'Reenviar e-mail' })).not.toBeInTheDocument()
    cleanup()
    useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ email_confirmed: true }))
    renderAt(<Layout><p>conteúdo</p></Layout>)
    expect(screen.queryByRole('button', { name: 'Reenviar e-mail' })).not.toBeInTheDocument()
  })

  test('acompanha o container de 1120 px do cabeçalho', () => {
    unconfirmed()
    renderAt(<Layout width="legal"><p>conteúdo</p></Layout>)
    const box = screen.getByText(/confirme seu e-mail/i).parentElement
    expect(box).toHaveClass('max-w-[1120px]')
  })

  test('aparece para quem não confirmou e "Reenviar e-mail" mostra sucesso', async () => {
    unconfirmed()
    let calls = 0
    server.use(http.post('*/api/auth/resend-confirmation', () => { calls++; return new HttpResponse(null, { status: 204 }) }))
    renderAt(<Layout><p>conteúdo</p></Layout>)
    expect(screen.getByText(/confirme seu e-mail/i)).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Reenviar e-mail' }))

    expect(await screen.findByText('E-mail reenviado. Confira sua caixa de entrada.')).toBeInTheDocument()
    expect(calls).toBe(1)
  })

  test('antes de 1 minuto mostra a mensagem de espera da API', async () => {
    unconfirmed()
    const message = 'aguarde 1 minuto antes de pedir um novo link'
    server.use(http.post('*/api/auth/resend-confirmation', () => HttpResponse.json({ error: message }, { status: 429 })))
    renderAt(<Layout><p>conteúdo</p></Layout>)

    await userEvent.click(screen.getByRole('button', { name: 'Reenviar e-mail' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(message)
    expect(screen.getByRole('button', { name: 'Reenviar e-mail' })).toBeEnabled()
  })

  test('erro sem mensagem da API mostra um texto genérico', async () => {
    unconfirmed()
    server.use(http.post('*/api/auth/resend-confirmation', () => new HttpResponse(null, { status: 500 })))
    renderAt(<Layout><p>conteúdo</p></Layout>)

    await userEvent.click(screen.getByRole('button', { name: 'Reenviar e-mail' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Não foi possível reenviar o e-mail. Tente novamente.')
  })
})

test('o rodapé tem os links da Política de privacidade e dos Termos de uso, com ou sem login', () => {
  renderAt(<Layout><p>conteúdo</p></Layout>)
  const footer = screen.getByRole('contentinfo')
  expect(within(footer).getByRole('link', { name: 'Política de privacidade' })).toHaveAttribute('href', '/privacidade')
  expect(within(footer).getByRole('link', { name: 'Termos de uso' })).toHaveAttribute('href', '/termos')
  cleanup()
  loginAs()
  renderAt(<Layout width="lista"><p>conteúdo</p></Layout>)
  expect(within(screen.getByRole('contentinfo')).getByRole('link', { name: 'Termos de uso' })).toBeInTheDocument()
})
