import { useLocation, useNavigate } from 'react-router-dom'
import DeleteAccountForm, { ACCOUNT_DELETED } from '../components/DeleteAccountForm'
import Layout from '../components/Layout'
import { useAuthStore } from '../store/authStore'

// Apagar a conta sem sessão: para quem não consegue entrar (conta suspensa). O e-mail digitado
// no login chega pelo state da navegação; a senha nunca passa por aqui.
export default function DeleteAccountPage() {
  const navigate = useNavigate()
  const initialEmail = (useLocation().state as { email?: string } | null)?.email
  // Só encerra a sessão se a conta apagada for a dela: quem está logado pode apagar por aqui
  // outra conta de que sabe a senha.
  const done = (email: string) => {
    const user = useAuthStore.getState().user
    if (user && user.email.trim().toLowerCase() === email.trim().toLowerCase()) useAuthStore.getState().logout()
    navigate('/login', { replace: true, state: { notice: ACCOUNT_DELETED } })
  }
  return (
    <Layout>
      <div className="mx-auto max-w-md">
        <h1 className="text-2xl sm:text-3xl font-bold text-ink mb-6">Apagar conta</h1>
        <DeleteAccountForm initialEmail={initialEmail} onDeleted={done} />
      </div>
    </Layout>
  )
}
