import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { authApi } from '../api/auth'
import Layout from '../components/Layout'
import AuthCard from '../components/AuthCard'
import { buttonClass } from '../lib/ui'
import Button from '../components/Button'
import { fieldMessage, generalError, toFormError, type FormError } from '../lib/apiError'
import NewPasswordFields from '../components/NewPasswordFields'
import { useFocusFirstInvalid } from '../hooks/useFocusFirstInvalid'
import { validateNewPassword } from '../lib/password'
import { useAuthStore } from '../store/authStore'

export default function ResetPasswordPage() {
  const navigate = useNavigate()
  const logout = useAuthStore(s => s.logout)
  const [searchParams] = useSearchParams()
  const token = searchParams.get('token')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [submitted, setSubmitted] = useState(false)
  const [error, setError] = useState<FormError | null>(token ? null : { message: 'Link de redefinição inválido. Peça um novo.' })
  const [submitting, setSubmitting] = useState(false)
  const { formRef, focusFirstInvalid } = useFocusFirstInvalid()

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (!token) return
    setSubmitted(true)
    setError(null)
    const invalid = validateNewPassword(password, confirm)
    if (invalid.password || invalid.confirmation) {
      focusFirstInvalid()
      return
    }
    setSubmitting(true)
    try {
      await authApi.resetPassword(token, password)
      // A sessão deste navegador, se havia, é anterior à troca: o refresh dela será recusado.
      logout()
      navigate('/login', { replace: true, state: { notice: 'Senha alterada. Entre com a nova senha' } })
    } catch (err) {
      setError(toFormError(err, 'Não foi possível alterar a senha. Tente novamente.'))
      setSubmitting(false)
    }
  }

  return (
    <Layout>
      <AuthCard icon="lock" title="Nova senha" subtitle={token ? 'Escolha uma senha nova para a sua conta.' : undefined}>
      <form ref={formRef} onSubmit={handleSubmit} noValidate className="space-y-4">
        {token && (
          <NewPasswordFields password={password} confirm={confirm} onPassword={setPassword} onConfirm={setConfirm} submitted={submitted} apiError={fieldMessage(error, 'password')} />
        )}
        {generalError(error, ['password']) && <p role="alert" className="rounded-card border border-danger/25 bg-danger-light px-4 py-3 text-sm text-danger">{generalError(error, ['password'])}</p>}
        {token && (
          <Button type="submit" size="lg" loading={submitting} className="w-full">
            {submitting ? 'Alterando...' : 'Alterar senha'}
          </Button>
        )}
        <p className="text-center text-sm"><Link to="/forgot-password" className={buttonClass('link')}>Pedir um novo link</Link></p>
      </form>
      </AuthCard>
    </Layout>
  )
}
