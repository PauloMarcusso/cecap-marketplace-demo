import { useEffect, useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import { authApi, startSession } from '../api/auth'
import AccountSplit from '../components/AccountBenefits'
import FormField from '../components/FormField'
import Layout from '../components/Layout'
import { isAxiosError } from 'axios'
import { apiErrorMessage } from '../lib/apiError'
import { useAuthStore } from '../store/authStore'
import { buttonClass, buttonDisabled, inputClass } from '../lib/ui'
import { safeNext } from '../lib/safeNext'

export default function LoginPage() {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const location = useLocation()
  // O aviso (ex.: "Senha alterada...") vem no state da navegação. Fica guardado na tela e
  // sai do histórico, para não reaparecer ao recarregar ou voltar.
  const [notice] = useState((location.state as { notice?: string } | null)?.notice)
  useEffect(() => {
    const state = location.state as { notice?: string } | null
    if (!state?.notice) return
    const { notice: _, ...rest } = state
    navigate(location.pathname + location.search, { replace: true, state: Object.keys(rest).length ? rest : null })
  }, [location, navigate])
  // Aviso de sessão encerrada (conta suspensa): lido uma vez e tirado do armazenamento.
  const [sessionNotice] = useState(() => useAuthStore.getState().sessionNotice)
  useEffect(() => { if (sessionNotice) useAuthStore.getState().clearSessionNotice() }, [sessionNotice])
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [loginSuspended, setLoginSuspended] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError('')
    setLoginSuspended(false)
    setSubmitting(true)
    try {
      await startSession(await authApi.login(email, password))
      navigate(safeNext(searchParams.get('next')), { replace: true })
    } catch (err) {
      setLoginSuspended(isAxiosError(err) && err.response?.data?.code === 'account_suspended')
      setError(apiErrorMessage(err, 'Não foi possível entrar. Tente novamente.'))
      setSubmitting(false)
    }
  }

  // O aviso de sessão encerrada só existe por suspensão; no login, o code do 403 decide.
  const suspended = loginSuspended || !!sessionNotice

  return (
    <Layout width="leitura">
      <div className="mb-6 space-y-1">
        <h1 className="text-2xl sm:text-3xl font-bold text-ink">Entrar</h1>
        <p className="text-base text-ink-muted">Que bom ver você de novo por aqui.</p>
      </div>
      {notice && <p role="status" className="mb-4 rounded-card border border-success/25 bg-success-light px-4 py-3 text-sm font-medium text-success">{notice}</p>}
      <AccountSplit>
      {sessionNotice && <p role="alert" className="mb-4 rounded-card border border-danger/25 bg-danger-light px-4 py-3 text-sm text-danger font-medium">{sessionNotice}</p>}
      <form onSubmit={handleSubmit} className="bg-surface rounded-card border border-line shadow-sm p-5 sm:p-6 space-y-4">
        <label className="block">
          <span className="text-sm font-medium text-ink">E-mail</span>
          <input type="email" value={email} onChange={e => setEmail(e.target.value)} required className={inputClass} />
        </label>
        <FormField label="Senha" name="password" type="password" value={password} onChange={setPassword} required />
        {error && <p role="alert" className="rounded-card border border-danger/25 bg-danger-light px-4 py-3 text-sm text-danger">{error}</p>}
        {suspended && (
          <p className="text-sm">
            {/* Só o e-mail vai no state da navegação; a senha nunca sai desta tela. */}
            <Link to="/apagar-conta" state={{ email }} className="text-danger font-medium underline">Apagar minha conta</Link>
          </p>
        )}
        <button type="submit" disabled={submitting}
          className={`${buttonClass('primary', 'lg')} ${buttonDisabled} w-full`}>
          {submitting ? 'Entrando...' : 'Entrar'}
        </button>
      </form>
      <div className="mt-5 flex flex-col items-center gap-3 text-sm text-ink-muted sm:flex-row sm:justify-between">
        <Link to="/forgot-password" className={buttonClass('link')}>Esqueci minha senha</Link>
        <p>Ainda não tem conta? <Link to="/register" className={buttonClass('link')}>Cadastrar</Link></p>
      </div>
      </AccountSplit>
    </Layout>
  )
}
