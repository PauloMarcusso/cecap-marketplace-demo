import { matchPath, useLocation } from 'react-router-dom'
import { useDocumentTitle } from '../lib/useDocumentTitle'

// Título da aba das telas de rota fixa. O detalhe do anúncio (/listings/:id) põe o título do
// próprio anúncio e por isso não está aqui.
const TITLES: [string, string | null][] = [
  ['/', null],
  ['/listings/new', 'Anunciar'],
  ['/my-listings', 'Meu painel'],
  ['/my-listings/:id/edit', 'Editar anúncio'],
  ['/destaques/novo', 'Divulgar no bairro'],
  ['/destaques/:id/editar', 'Editar destaque'],
  ['/account', 'Minha conta'],
  ['/admin', 'Administração'],
  ['/login', 'Entrar'],
  ['/register', 'Criar conta'],
  ['/confirm-email', 'Confirmar e-mail'],
  ['/confirm-email-change', 'Confirmar novo e-mail'],
  ['/forgot-password', 'Esqueci a senha'],
  ['/reset-password', 'Nova senha'],
  ['/apagar-conta', 'Apagar conta'],
  ['/privacidade', 'Privacidade'],
  ['/termos', 'Termos de uso'],
]

export default function RouteTitle() {
  const { pathname } = useLocation()
  const hit = TITLES.find(([p]) => matchPath({ path: p, end: true }, pathname))
  const isDetail = (!!matchPath('/listings/:id', pathname) && pathname !== '/listings/new')
    || (!!matchPath('/destaques/:id', pathname) && pathname !== '/destaques/novo')
  const title = hit ? hit[1] : isDetail ? undefined : 'Página não encontrada'
  // No detalhe, quem define é a página; aqui só se evita sobrescrever.
  return isDetail ? null : <Title value={title} />
}

function Title({ value }: { value: string | null | undefined }) {
  useDocumentTitle(value)
  return null
}
