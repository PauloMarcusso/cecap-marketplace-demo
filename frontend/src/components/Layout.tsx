import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Link, NavLink, useLocation, useNavigate } from 'react-router-dom'
import EmailUnconfirmedBanner from './EmailUnconfirmedBanner'
import Toaster from './Toaster'
import { canPublish } from '../lib/publish'
import { SUPPORT_EMAIL } from '../lib/terms'
import { buttonClass, focusRing } from '../lib/ui'
import { useAuthStore, useIsAuthenticated } from '../store/authStore'
import { useOpenReportsStore } from '../store/openReportsStore'

// Cabeçalho, aviso e rodapé ficam sempre no mesmo container de 1120 px. O conteúdo escolhe a
// largura pelo tipo de tela: leitura (anúncio, conta), formulário, lista (feed, Meu painel,
// admin) e legal (texto corrido). Todas centralizadas dentro do container.
// emailBanner=false esconde o aviso de e-mail não confirmado, para a página que já oferece o
// reenvio no próprio conteúdo (Minha conta) não mostrar dois botões para a mesma ação.
export type LayoutWidth = 'leitura' | 'formulario' | 'lista' | 'legal'

const contentWidth: Record<LayoutWidth, string> = {
  leitura: 'max-w-3xl',
  formulario: 'max-w-xl',
  lista: 'max-w-[1120px]',
  legal: 'max-w-[720px]',
}

const CONTAINER = 'max-w-[1120px]'

export default function Layout({ children, width = 'formulario', emailBanner = true }: {
  children: ReactNode; width?: LayoutWidth; emailBanner?: boolean
}) {
  const isAuthenticated = useIsAuthenticated()
  const isAdmin = useAuthStore(s => s.user?.is_admin ?? false)
  const mayPublish = useAuthStore(s => canPublish(s.user))
  const logout = useAuthStore(s => s.logout)
  const openReports = useOpenReportsStore(s => s.open)
  const refreshOpenReports = useOpenReportsStore(s => s.refresh)
  const navigate = useNavigate()
  const location = useLocation()
  // O menu fica aberto só na entrada do histórico em que foi aberto: mudar de rota
  // (inclusive voltar do navegador) o fecha sem precisar de efeito.
  const [openAt, setOpenAt] = useState<string | null>(null)
  const menuOpen = openAt === location.key
  const closeMenu = () => setOpenAt(null)
  const navRef = useRef<HTMLElement>(null)
  const toggleRef = useRef<HTMLButtonElement>(null)

  // O admin vê no menu quantas denúncias estão abertas; o número é pedido a cada página.
  useEffect(() => {
    if (isAdmin) refreshOpenReports()
  }, [isAdmin, refreshOpenReports])
  const reportBadge = isAdmin && openReports ? openReports : 0

  useEffect(() => {
    if (!menuOpen) return
    const onPointerDown = (e: PointerEvent) => {
      if (!navRef.current?.contains(e.target as Node)) setOpenAt(null)
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      setOpenAt(null)
      toggleRef.current?.focus()
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [menuOpen])

  const handleLogout = () => {
    closeMenu()
    logout()
    navigate('/')
  }

  const reportCount = (
    <span className="min-w-[1.25rem] text-center text-xs font-medium text-white bg-danger rounded-full px-1.5">
      {reportBadge}{' '}
      <span className="sr-only">{reportBadge === 1 ? 'denúncia aberta' : 'denúncias abertas'}</span>
    </span>
  )
  // Link da página atual (aria-current, que o NavLink põe) fica marcado também por fundo e peso.
  const deskClass = `px-3 py-2 rounded-control font-medium text-ink-muted whitespace-nowrap transition-colors duration-fast hover:text-ink hover:bg-neutral-100 aria-[current=page]:text-ink aria-[current=page]:bg-neutral-100 ${focusRing}`
  const itemClass = `block px-4 py-2.5 text-ink transition-colors duration-fast hover:bg-neutral-100 aria-[current=page]:font-semibold ${focusRing}`

  return (
    <div className="min-h-screen flex flex-col bg-canvas text-ink">
      <header className="sticky top-0 z-10 border-b border-line/70 bg-surface/90 backdrop-blur supports-[backdrop-filter]:bg-surface/80">
        <div className={`relative ${CONTAINER} mx-auto px-4 h-16 flex items-center justify-between gap-2`}>
          <Link to="/" className={`truncate rounded-control text-xl tracking-tight text-primary ${focusRing}`}>
            <span className="font-bold">Cecap</span>
            {' '}
            <span className="hidden sm:inline font-medium text-ink-muted">Marketplace</span>
          </Link>
          <nav ref={navRef} className="flex items-center gap-2 text-sm min-w-0">
            {isAuthenticated ? (
              <>
                {mayPublish && (
                  <Link to="/listings/new" className={buttonClass('primary', 'sm')}>+ Anunciar</Link>
                )}
                {/* No desktop os links da conta ficam à vista; no celular, no menu recolhido. */}
                <div role="group" aria-label="Conta" className="hidden lg:flex items-center gap-1">
                  <NavLink to="/my-listings" className={deskClass}>Meu painel</NavLink>
                  <NavLink to="/account" className={deskClass}>Minha conta</NavLink>
                  {isAdmin && (
                    <NavLink to="/admin" className={`${deskClass} flex items-center gap-1.5`}>
                      Admin
                      {reportBadge > 0 && ' '}
                      {reportBadge > 0 && reportCount}
                    </NavLink>
                  )}
                  <button type="button" onClick={handleLogout} className={`${deskClass} text-ink-muted`}>Sair</button>
                </div>
                <button
                  ref={toggleRef}
                  type="button"
                  aria-label="Menu"
                  aria-expanded={menuOpen}
                  aria-controls="menu-conta"
                  onClick={() => setOpenAt(menuOpen ? null : location.key)}
                  className={`relative grid h-11 w-11 place-items-center rounded-control text-ink-muted transition-colors duration-fast hover:bg-neutral-100 hover:text-ink lg:hidden ${focusRing}`}
                >
                  {reportBadge > 0 && (
                    <span aria-hidden="true" className="absolute top-1 right-1 w-2 h-2 rounded-full bg-danger" />
                  )}
                  <svg aria-hidden="true" viewBox="0 0 24 24" className="w-6 h-6" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                    <path d="M4 6h16M4 12h16M4 18h16" />
                  </svg>
                </button>
                {menuOpen && (
                  <div id="menu-conta" className="lg:hidden absolute right-4 top-full mt-2 w-56 rounded-card border border-line bg-surface py-1 shadow-md animate-menu-in">
                    <NavLink to="/my-listings" onClick={closeMenu} className={itemClass}>Meu painel</NavLink>
                    <NavLink to="/account" onClick={closeMenu} className={itemClass}>Minha conta</NavLink>
                    {isAdmin && (
                      <NavLink to="/admin" onClick={closeMenu} className={`${itemClass} flex items-center justify-between gap-2`}>
                        Admin
                        {reportBadge > 0 && ' '}
                        {reportBadge > 0 && reportCount}
                      </NavLink>
                    )}
                    <button type="button" onClick={handleLogout} className={`${itemClass} w-full border-t border-line text-left text-ink-muted`}>Sair</button>
                  </div>
                )}
              </>
            ) : (
              <>
                <Link to="/listings/new" className={buttonClass('primary', 'sm')}>+ Anunciar</Link>
                <Link to="/login" className={`${buttonClass('ghost', 'sm')} text-primary`}>Entrar</Link>
                <Link to="/register" className={`${buttonClass('ghost', 'sm')} hidden sm:inline-flex text-primary`}>Criar conta</Link>
              </>
            )}
          </nav>
        </div>
      </header>
      {emailBanner && <EmailUnconfirmedBanner width={CONTAINER} />}
      <main className={`${contentWidth[width]} w-full mx-auto px-4 py-6 sm:py-8`}>{children}</main>
      <Toaster />
      <footer className="mt-auto border-t border-line bg-surface">
        <div className={`${CONTAINER} mx-auto px-4 py-8 sm:py-10 flex flex-col gap-6 sm:flex-row sm:items-start sm:justify-between`}>
          <div className="space-y-2 max-w-sm">
            <p className="text-lg font-bold tracking-tight text-primary">Cecap Marketplace</p>
            <p className="text-sm text-ink-muted">Classificados entre vizinhos. Cada bairro com os mesmos direitos, do Parque Cecap a qualquer CEP.</p>
          </div>
          <div className="space-y-2 text-sm text-ink-muted">
            <p>
              Suporte: <a href={`mailto:${SUPPORT_EMAIL}`} className="underline underline-offset-2 hover:text-primary">{SUPPORT_EMAIL}</a>
            </p>
            <p className="flex flex-wrap gap-x-4 gap-y-1">
              <Link to="/privacidade" className="underline underline-offset-2 hover:text-primary">Política de privacidade</Link>
              <Link to="/termos" className="underline underline-offset-2 hover:text-primary">Termos de uso</Link>
            </p>
          </div>
        </div>
      </footer>
    </div>
  )
}
