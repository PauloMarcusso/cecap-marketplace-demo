import { useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { authApi } from '../api/auth'
import Layout from '../components/Layout'
import AuthCard from '../components/AuthCard'
import Button from '../components/Button'
import { apiErrorMessage } from '../lib/apiError'
import { buttonClass, inputClass } from '../lib/ui'

export default function ForgotPasswordPage() {
  const [email, setEmail] = useState('')
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError('')
    setMessage('')
    setSubmitting(true)
    try {
      setMessage(await authApi.forgotPassword(email))
    } catch (err) {
      setError(apiErrorMessage(err, 'Não foi possível enviar o pedido. Tente novamente.'))
    }
    setSubmitting(false)
  }

  return (
    <Layout>
      <AuthCard icon="mail" title="Esqueci minha senha" subtitle="Informe o e-mail da sua conta para receber um link de redefinição.">
      <form onSubmit={handleSubmit} className="space-y-4">
        <label className="block">
          <span className="text-sm font-medium text-ink">E-mail</span>
          <input type="email" value={email} onChange={e => setEmail(e.target.value)} required className={inputClass} />
        </label>
        {message && <p role="status" className="rounded-card border border-success/25 bg-success-light px-4 py-3 text-sm font-medium text-success">{message}</p>}
        {error && <p role="alert" className="rounded-card border border-danger/25 bg-danger-light px-4 py-3 text-sm text-danger">{error}</p>}
        <Button type="submit" size="lg" loading={submitting} className="w-full">
          {submitting ? 'Enviando...' : 'Enviar link'}
        </Button>
      </form>
      <p className="text-center text-sm">
        <Link to="/login" className={buttonClass('link')}>Voltar para o login</Link>
      </p>
      </AuthCard>
    </Layout>
  )
}
