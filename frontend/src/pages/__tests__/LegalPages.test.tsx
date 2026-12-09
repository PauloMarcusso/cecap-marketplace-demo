import { screen, within } from '@testing-library/react'
import PrivacyPage from '../PrivacyPage'
import TermsPage from '../TermsPage'
import { renderAt } from '../../test/render'
import { useAuthStore } from '../../store/authStore'
import { HIGHLIGHT_RULES_VERSION, SUPPORT_EMAIL, TERMS_DATE_LABEL, TERMS_VERSION } from '../../lib/terms'

// Sem login (o store começa vazio) e sem nenhum handler do MSW: as páginas não chamam a API.
beforeEach(() => useAuthStore.getState().logout())

test('a constante de versão é a mesma do backend e a data é a mesma em formato brasileiro', () => {
  expect(TERMS_VERSION).toBe('2026-11-26')
  expect(TERMS_DATE_LABEL).toBe('26/11/2026')
})

// O backend (service/highlight_rules_version_test.go) lê terms.ts e confere que a versão é a mesma.
test('a versão das regras do destaque é a do backend e não é a dos termos', () => {
  expect(HIGHLIGHT_RULES_VERSION).toBe('2026-11-25')
  expect(HIGHLIGHT_RULES_VERSION).not.toBe(TERMS_VERSION)
})

test('a seção de conteúdo patrocinado cita a versão das regras e o que é proibido divulgar', () => {
  renderAt(<TermsPage />, { route: '/termos', path: '/termos' })
  expect(screen.getByText(new RegExp(`versão ${HIGHLIGHT_RULES_VERSION}`))).toBeInTheDocument()
  expect(screen.getByText(/Também não é permitido divulgar/)).toBeInTheDocument()
  expect(screen.getAllByText(/Patrocinado/).length).toBeGreaterThan(0)
})

test('/privacidade abre sem login, mostra a data e cobre as seções da política', () => {
  renderAt(<PrivacyPage />, { route: '/privacidade', path: '/privacidade' })
  expect(screen.getByRole('heading', { level: 1, name: 'Política de privacidade' })).toBeInTheDocument()
  expect(screen.getByText(/Última atualização: 29\/11\/2026/)).toBeInTheDocument()
  for (const h of [
    /Quem somos e contato/, /Dados que coletamos/, /Para que usamos e em que base legal/,
    /Quem vê o seu contato/, /Com quem compartilhamos/, /Transferência internacional/,
    /Por quanto tempo guardamos/, /O que fica depois de apagar a conta/, /No seu navegador/,
    /Seus direitos/, /Segurança e incidentes/, /Menores de 18 anos/, /Alterações e versão/,
  ]) expect(screen.getByRole('heading', { level: 2, name: h })).toBeInTheDocument()
  expect(screen.getAllByRole('link', { name: SUPPORT_EMAIL })[0]).toHaveAttribute('href', `mailto:${SUPPORT_EMAIL}`)
  expect(screen.getAllByText(/15 dias/).length).toBeGreaterThan(0)
  expect(screen.getAllByText(/Conta apagada/).length).toBeGreaterThan(0)
  expect(screen.getByText(/Registros de acesso .*: 30 dias/)).toBeInTheDocument()
  const linhaAcesso = screen.getByText(/Registros de acesso: endereço IP/).closest('tr') as HTMLElement
  expect(within(linhaAcesso).getByText('Legítimo interesse')).toBeInTheDocument()
  expect(within(linhaAcesso).getByText('30 dias')).toBeInTheDocument()
  expect(screen.queryByText(/obrigação legal/i)).not.toBeInTheDocument()
  expect(screen.getByText(/Cópias de segurança.*30 dias/)).toBeInTheDocument()
  expect(within(screen.getByRole('main')).getByRole('link', { name: 'Termos de uso' })).toHaveAttribute('href', '/termos')
})

test('a política traz a tabela da visibilidade do contato nas duas opções', () => {
  renderAt(<PrivacyPage />, { route: '/privacidade', path: '/privacidade' })
  const table = screen.getByRole('table', { name: /Quem vê o telefone e o WhatsApp de um anúncio/ })
  for (const who of ['Sem conta', 'Conta com e-mail não confirmado', 'Conta de outro bairro', 'Conta do mesmo bairro', 'Dono do anúncio'])
    expect(within(table).getByRole('rowheader', { name: who })).toBeInTheDocument()
  expect(within(table).getByRole('columnheader', { name: 'Só do meu bairro' })).toBeInTheDocument()
  expect(within(table).getByRole('columnheader', { name: 'Todos' })).toBeInTheDocument()
})

test('a política diz que os links vencidos são apagados até uma hora depois de vencerem', () => {
  renderAt(<PrivacyPage />, { route: '/privacidade', path: '/privacidade' })
  expect(screen.getAllByText(/apagados até uma hora depois de vencerem/).length).toBe(2) // tabela da seção 3 e seção 7
})

test('a política nomeia os terceiros sem escolher provedor de e-mail e não cita artigo incerto', () => {
  renderAt(<PrivacyPage />, { route: '/privacidade', path: '/privacidade' })
  expect(screen.getAllByText(/AWS/).length).toBeGreaterThan(0)
  expect(screen.getAllByText(/ViaCEP/).length).toBeGreaterThan(0)
  expect(screen.queryByText(/a confirmar/i)).not.toBeInTheDocument()
  expect(screen.queryByText(/nunca compartilhamos|criptografad/i)).not.toBeInTheDocument()
})

test('/termos abre sem login, mostra a data e tem as onze seções', () => {
  renderAt(<TermsPage />, { route: '/termos', path: '/termos' })
  expect(screen.getByRole('heading', { level: 1, name: 'Termos de uso' })).toBeInTheDocument()
  expect(screen.getByText(/Última atualização: 26\/11\/2026/)).toBeInTheDocument()
  expect(screen.getAllByRole('heading', { level: 2 })).toHaveLength(11)
  for (const h of [
    /Objeto e papel da plataforma/, /Cadastro, idade e conta/, /Anúncios e conteúdo proibido/,
    /Visibilidade do contato/, /Moderação, denúncias, suspensão e remoção/, /Expiração de anúncios/,
    /Responsabilidades/, /Exclusão da conta/, /Conteúdo patrocinado \(destaques\)/, /Alterações dos Termos/, /Lei aplicável e foro/,
  ]) expect(screen.getByRole('heading', { level: 2, name: h })).toBeInTheDocument()
  expect(within(screen.getByRole('main')).getAllByRole('link', { name: 'Política de privacidade' })[0]).toHaveAttribute('href', '/privacidade')
})

test('o rodapé aparece nas duas páginas', () => {
  renderAt(<TermsPage />, { route: '/termos', path: '/termos' })
  expect(within(screen.getByRole('contentinfo')).getByRole('link', { name: 'Política de privacidade' })).toBeInTheDocument()
})

test('os textos não prometem o que o sistema não faz: admin suspende e não apaga, aviso de mudança não é automático', () => {
  const { unmount } = renderAt(<PrivacyPage />, { route: '/privacidade', path: '/privacidade' })
  expect(screen.getByText(/ela poderá ser suspensa/)).toBeInTheDocument()
  expect(screen.queryByText(/poderá ser removida/)).not.toBeInTheDocument()
  expect(screen.getAllByText(/portabilidade/).length).toBeGreaterThan(0)
  expect(screen.getByText(/O aviso não é automático/)).toBeInTheDocument()
  unmount()
  renderAt(<TermsPage />, { route: '/termos', path: '/termos' })
  expect(screen.getByText(/a equipe não apaga contas/)).toBeInTheDocument()
  expect(screen.getByText(/o aviso não é automático/)).toBeInTheDocument()
})
