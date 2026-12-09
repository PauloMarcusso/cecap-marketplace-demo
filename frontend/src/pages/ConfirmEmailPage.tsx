import { useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { authApi, refreshMe } from '../api/auth'
import Layout from '../components/Layout'
import AuthCard from '../components/AuthCard'
import { buttonClass } from '../lib/ui'
import { apiErrorMessage } from '../lib/apiError'

type Status = { state: 'loading' } | { state: 'ok'; message: string } | { state: 'error'; message: string }

export default function ConfirmEmailPage() {
  const [searchParams] = useSearchParams()
  const token = searchParams.get('token')
  const [status, setStatus] = useState<Status>(
    token ? { state: 'loading' } : { state: 'error', message: 'Link de confirmação inválido. Peça um novo.' },
  )
  // O link é de uso único: o StrictMode roda o efeito duas vezes em desenvolvimento, e a segunda chamada falharia.
  const started = useRef(false)

  useEffect(() => {
    if (!token || started.current) return
    started.current = true
    authApi.confirmEmail(token)
      .then(async () => {
        setStatus({ state: 'ok', message: 'E-mail confirmado' })
        // Com sessão aberta, recarrega o perfil: o aviso some e os contatos e a publicação liberam sem novo login.
        // Se falhar, o perfil é recarregado na próxima abertura.
        await refreshMe()
      })
      .catch(async err => {
        // Link aberto de novo (segundo clique, outra aba, voltar) por quem já confirmou: a API
        // recusa o link usado, mas o que interessa é que a conta está confirmada.
        const me = await refreshMe()
        if (me?.email_confirmed) {
          setStatus({ state: 'ok', message: 'E-mail já confirmado' })
          return
        }
        setStatus({ state: 'error', message: apiErrorMessage(err, 'Não foi possível confirmar o e-mail. Tente novamente.') })
      })
  }, [token])

  return (
    <Layout>
      <AuthCard title="Confirmação de e-mail"
        icon={status.state === 'loading' ? 'loading' : status.state === 'ok' ? 'check' : 'alert'}>
        {status.state === 'loading' && <p aria-busy="true" className="text-base text-ink-muted">Confirmando...</p>}
        {status.state === 'ok' && <p role="status" className="text-lg font-semibold text-success">{status.message}</p>}
        {status.state === 'error' && <p role="alert" className="text-base text-danger">{status.message}</p>}
        <Link to="/" className={`${buttonClass(status.state === 'ok' ? 'primary' : 'secondary')} w-full`}>Ir para o início</Link>
      </AuthCard>
    </Layout>
  )
}
