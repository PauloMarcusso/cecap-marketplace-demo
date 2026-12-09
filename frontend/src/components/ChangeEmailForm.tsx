import { useState, type FormEvent } from 'react'
import { authApi } from '../api/auth'
import Button from './Button'
import FormField from './FormField'
import { useReportDirty } from '../lib/unsavedChanges'
import { fieldMessage, generalError, toFormError, type FormError } from '../lib/apiError'

const FIELDS = ['email', 'current_password'] as const

// Pede a troca de e-mail: a API manda um link (24 h) ao e-mail novo e avisa o antigo. Nada muda
// até o link ser aberto, e o /me não guarda o pedido: a confirmação só vale nesta tela, na hora.
export default function ChangeEmailForm({ fresh, className }: { fresh: boolean; className: string }) {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<FormError | null>(null)
  const [sentTo, setSentTo] = useState('')
  const [submitting, setSubmitting] = useState(false)

  useReportDirty(email !== '' || password !== '')

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    setSentTo('')
    setSubmitting(true)
    try {
      const target = email.trim()
      await authApi.requestEmailChange(target, password)
      setSentTo(target)
      setEmail('')
      setPassword('')
    } catch (err) {
      setError(toFormError(err, 'Não foi possível pedir a troca de e-mail. Tente novamente.'))
    } finally {
      setSubmitting(false)
    }
  }

  const general = generalError(error, FIELDS)

  return (
    <form onSubmit={handleSubmit} noValidate aria-labelledby="email-titulo" className={className}>
      <h3 id="email-titulo" className="text-lg font-semibold text-ink">Trocar e-mail</h3>
      <fieldset disabled={submitting || !fresh} className="min-w-0 space-y-4">
        <FormField label="Novo e-mail" name="email" type="email" value={email} onChange={setEmail}
          error={fieldMessage(error, 'email')} autoComplete="email" />
        <FormField label="Senha atual, para trocar o e-mail" name="email_current_password" type="password" value={password}
          onChange={setPassword} error={fieldMessage(error, 'current_password')} autoComplete="current-password" />
      </fieldset>
      <p className="text-sm text-ink-muted">
        Vamos enviar um link ao e-mail novo e avisar o atual. O e-mail só muda depois que você abrir o link.
      </p>
      {general && <p role="alert" className="text-sm text-danger">{general}</p>}
      {sentTo && (
        <p role="status" className="text-sm text-success">
          Enviamos um link para {sentTo}. Abra-o em até 24 horas para concluir a troca; até lá, vale o e-mail atual.
        </p>
      )}
      <Button type="submit" disabled={!fresh} loading={submitting} className="w-full">
        {submitting ? 'Enviando...' : 'Trocar e-mail'}
      </Button>
    </form>
  )
}
