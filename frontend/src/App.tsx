import { lazy, Suspense } from 'react'
import { BrowserRouter, Route, Routes } from 'react-router-dom'
import HomePage from './pages/HomePage'
import ListingDetailPage from './pages/ListingDetailPage'
import LoginPage from './pages/LoginPage'
import RegisterPage from './pages/RegisterPage'
import NotFoundPage from './pages/NotFoundPage'
import RouteTitle from './components/RouteTitle'
import RequireAuth from './components/RequireAuth'
import { useRefreshMe } from './hooks/useRefreshMe'
import Layout from './components/Layout'
import Skeleton from './components/Skeleton'

// Telas fora do caminho principal (ver e procurar anúncios, entrar, criar conta) vêm em pedaços
// separados, baixados só quando abertas: a primeira visita carrega menos JavaScript.
const AccountPage = lazy(() => import('./pages/AccountPage'))
const AdminPage = lazy(() => import('./pages/AdminPage'))
const DeleteAccountPage = lazy(() => import('./pages/DeleteAccountPage'))
const ConfirmEmailChangePage = lazy(() => import('./pages/ConfirmEmailChangePage'))
const ConfirmEmailPage = lazy(() => import('./pages/ConfirmEmailPage'))
const CreateListingPage = lazy(() => import('./pages/CreateListingPage'))
const EditListingPage = lazy(() => import('./pages/EditListingPage'))
const HighlightFormPage = lazy(() => import('./pages/HighlightFormPage'))
const HighlightPage = lazy(() => import('./pages/HighlightPage'))
const ForgotPasswordPage = lazy(() => import('./pages/ForgotPasswordPage'))
const MyListingsPage = lazy(() => import('./pages/MyListingsPage'))
const PrivacyPage = lazy(() => import('./pages/PrivacyPage'))
const TermsPage = lazy(() => import('./pages/TermsPage'))
const ResetPasswordPage = lazy(() => import('./pages/ResetPasswordPage'))

// Enquanto o pedaço da tela chega: o cabeçalho fica e o conteúdo vira esqueleto (sem pulo).
function PageFallback() {
  return (
    <Layout>
      <div role="status" aria-label="Carregando a página" className="space-y-4">
        <Skeleton className="h-9 w-1/2" />
        <Skeleton className="h-40 w-full !rounded-card" />
      </div>
    </Layout>
  )
}

export default function App() {
  useRefreshMe()
  return (
    <BrowserRouter>
      <RouteTitle />
      <Suspense fallback={<PageFallback />}>
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/listings/new" element={<RequireAuth><CreateListingPage /></RequireAuth>} />
        <Route path="/my-listings" element={<RequireAuth><MyListingsPage /></RequireAuth>} />
        <Route path="/my-listings/:id/edit" element={<RequireAuth><EditListingPage /></RequireAuth>} />
        <Route path="/destaques/novo" element={<RequireAuth><HighlightFormPage /></RequireAuth>} />
        <Route path="/destaques/:id" element={<HighlightPage />} />
        <Route path="/destaques/:id/editar" element={<RequireAuth><HighlightFormPage /></RequireAuth>} />
        <Route path="/account" element={<RequireAuth><AccountPage /></RequireAuth>} />
        <Route path="/admin" element={<RequireAuth admin><AdminPage /></RequireAuth>} />
        <Route path="/listings/:id" element={<ListingDetailPage />} />
        <Route path="/login" element={<LoginPage />} />
        <Route path="/confirm-email" element={<ConfirmEmailPage />} />
        <Route path="/confirm-email-change" element={<ConfirmEmailChangePage />} />
        <Route path="/forgot-password" element={<ForgotPasswordPage />} />
        <Route path="/reset-password" element={<ResetPasswordPage />} />
        <Route path="/apagar-conta" element={<DeleteAccountPage />} />
        <Route path="/privacidade" element={<PrivacyPage />} />
        <Route path="/termos" element={<TermsPage />} />
        <Route path="/register" element={<RegisterPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Routes>
      </Suspense>
    </BrowserRouter>
  )
}
