import { useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { authApi, refreshMe } from '../api/auth'
import Layout from '../components/Layout'
import AuthCard from '../components/AuthCard'
import { buttonClass } from '../lib/ui'
import { apiErrorMessage } from '../lib/apiError'

type Status = { state: 'loading' } | { state: 'ok' } | { state: 'error'; message: string }

// Destino do link enviado ao e-mail novo (/confirm-email-change?token=...): conclui a troca.
export default function ConfirmEmailChangePage() {
  const [searchParams] = useSearchParams()
  const token = searchParams.get('token')
  const [status, setStatus] = useState<Status>(
    token ? { state: 'loading' } : { state: 'error', message: 'Link de troca de e-mail inválido. Peça a troca de novo em Minha conta.' },
  )
  // O link é de uso único: o StrictMode roda o efeito duas vezes em desenvolvimento.
  const started = useRef(false)

  useEffect(() => {
    if (!token || started.current) return
    started.current = true
    authApi.confirmEmailChange(token)
      .then(async () => {
        setStatus({ state: 'ok' })
        // Com sessão aberta, o e-mail novo passa a aparecer sem novo login.
        await refreshMe()
      })
      .catch(err => setStatus({
        state: 'error',
        message: apiErrorMessage(err, 'Não foi possível confirmar a troca de e-mail. Peça a troca de novo em Minha conta.'),
      }))
  }, [token])

  return (
    <Layout>
      <AuthCard title="Troca de e-mail"
        icon={status.state === 'loading' ? 'loading' : status.state === 'ok' ? 'check' : 'alert'}>
        {status.state === 'loading' && <p aria-busy="true" className="text-base text-ink-muted">Confirmando...</p>}
        {status.state === 'ok' && <p role="status" className="text-lg font-semibold text-success">E-mail alterado. Use o e-mail novo para entrar.</p>}
        {status.state === 'error' && <p role="alert" className="text-base text-danger">{status.message}</p>}
        <Link to="/account?aba=seguranca" className={`${buttonClass(status.state === 'ok' ? 'primary' : 'secondary')} w-full`}>Ir para Minha conta</Link>
      </AuthCard>
    </Layout>
  )
}
