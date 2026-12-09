import { useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { useReportDirty } from '../lib/unsavedChanges'
import { authApi } from '../api/auth'
import { fieldMessage, generalError, toFormError, type FormError } from '../lib/apiError'
import { buttonClass } from '../lib/ui'
import Button from './Button'
import FormField from './FormField'

export const ACCOUNT_DELETED = 'Sua conta foi apagada.'

const CONFIRMATION = 'APAGAR'
const FIELDS = ['email', 'password', 'confirmation']

// Formulário de apagar a conta, usado em /account (e-mail da sessão) e em /apagar-conta (a
// pessoa digita o e-mail). Quem usa decide para onde ir em `onDeleted`, que recebe o e-mail da conta apagada. A regra é do backend:
// a conferência de APAGAR aqui só poupa a ida à API.
export default function DeleteAccountForm({ email: fixedEmail, initialEmail = '', onDeleted }: {
  email?: string; initialEmail?: string; onDeleted: (email: string) => void
}) {
  const [typedEmail, setTypedEmail] = useState(initialEmail)
  const [password, setPassword] = useState('')
  const [confirmation, setConfirmation] = useState('')
  const [error, setError] = useState<FormError | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const email = fixedEmail ?? typedEmail
  useReportDirty(typedEmail !== initialEmail || password !== '' || confirmation !== '')

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    if (confirmation.trim() !== CONFIRMATION) {
      setError({ field: 'confirmation', message: `Digite ${CONFIRMATION} para confirmar` })
      return
    }
    setSubmitting(true)
    try {
      await authApi.deleteAccount(email, password, confirmation.trim())
    } catch (err) {
      setError(toFormError(err, 'Não foi possível apagar a conta. Tente novamente.'))
      setSubmitting(false)
      return
    }
    onDeleted(email)
  }

  const general = generalError(error, FIELDS)

  return (
    <form onSubmit={handleSubmit} noValidate aria-labelledby="apagar-titulo"
      id="apagar" className="bg-surface rounded-card border border-danger/30 shadow-sm p-5 sm:p-6 space-y-4">
      <div className="flex items-start gap-3">
        <span aria-hidden="true" className="grid h-10 w-10 shrink-0 place-items-center rounded-full bg-danger-light text-danger">
          <svg viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <path d="M12 9v4M12 17h.01M10.3 3.9 2.4 17.5A2 2 0 0 0 4.1 20.5h15.8a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0Z" />
          </svg>
        </span>
        <div className="space-y-1">
          <h2 id="apagar-titulo" className="text-lg font-semibold text-danger">Apagar minha conta</h2>
          <p className="text-sm text-ink-muted">
        Seus anúncios, com as fotos, e as denúncias que você fez serão apagados. Não dá para desfazer.
          </p>
        </div>
      </div>
      <fieldset disabled={submitting} className="min-w-0 space-y-4">
        {fixedEmail === undefined && (
          <FormField label="E-mail" name="email" type="email" value={typedEmail} onChange={setTypedEmail}
            error={fieldMessage(error, 'email')} autoComplete="email" />
        )}
        <FormField label="Sua senha" name="password" id="apagar-password" type="password" value={password} onChange={setPassword}
          error={fieldMessage(error, 'password')} autoComplete="current-password" />
        <Link to="/forgot-password" className={`${buttonClass('link')} -mt-2`}>Esqueci minha senha</Link>
        <FormField label={`Digite ${CONFIRMATION} para confirmar`} name="confirmation" value={confirmation}
          onChange={setConfirmation} error={fieldMessage(error, 'confirmation')} autoComplete="off" />
      </fieldset>
      {general && <p role="alert" className="text-sm text-danger">{general}</p>}
      <Button type="submit" variant="danger" loading={submitting} className="w-full">
        {submitting ? 'Apagando...' : 'Apagar minha conta'}
      </Button>
    </form>
  )
}
