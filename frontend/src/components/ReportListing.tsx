import { isAxiosError } from 'axios'
import { type FormEvent, useState } from 'react'
import { Link } from 'react-router-dom'
import { listingsApi } from '../api/listings'
import type { Listing, ReportReason } from '../api/types'
import { apiErrorMessage, fieldMessage, toFormError, type FormError } from '../lib/apiError'
import { REPORT_REASON_LABEL } from '../lib/format'
import { buttonDisabled, buttonVariants, errorProps, focusRing, inputClass } from '../lib/ui'
import { useAuthStore, useIsAuthenticated } from '../store/authStore'
import { FieldError } from './FormField'

// Tamanho máximo do texto, em caracteres, como a API conta.
const MAX_DETAILS = 500

// Recusa feita antes de enviar; a API repete as mesmas regras e a resposta dela também aparece.
function validate(reason: ReportReason | '', details: string): FormError | null {
  if (!reason) return { field: 'reason', message: 'Escolha um motivo.' }
  const text = details.trim()
  if (!text) return { field: 'details', message: 'Conte o que há de errado com o anúncio.' }
  if ([...text].length > MAX_DETAILS) return { field: 'details', message: `O texto pode ter até ${MAX_DETAILS} caracteres.` }
  return null
}

const linkButton = `text-sm text-ink-muted underline hover:text-ink ${focusRing}`

// Denúncia do anúncio no detalhe. Quem pode denunciar é decidido pela API (conta logada, e-mail
// confirmado, não ser o dono); aqui a tela só antecipa e explica. O dono não vê o botão.
export default function ReportListing({ listing }: { listing: Listing }) {
  const isAuthenticated = useIsAuthenticated()
  const user = useAuthStore(s => s.user)
  const [open, setOpen] = useState(false)
  const [reason, setReason] = useState<ReportReason | ''>('')
  const [details, setDetails] = useState('')
  const [error, setError] = useState<FormError | null>(null)
  const [sending, setSending] = useState(false)
  // Mensagem final: o agradecimento ou o aviso de que a pessoa já denunciou (409).
  const [done, setDone] = useState('')

  if (isAuthenticated && user?.id === listing.user_id) return null

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const invalid = validate(reason, details)
    setError(invalid)
    if (invalid || !reason) return
    setSending(true)
    try {
      setDone(await listingsApi.report(listing.id, reason, details.trim()))
    } catch (err) {
      if (isAxiosError(err) && err.response?.status === 409) setDone(apiErrorMessage(err, 'Você já denunciou este anúncio.'))
      else setError(toFormError(err, 'Não foi possível enviar a denúncia. Tente de novo.'))
    } finally {
      setSending(false)
    }
  }

  const cancel = () => {
    setOpen(false)
    setError(null)
  }

  const reasonMessage = fieldMessage(error, 'reason')
  const detailsMessage = fieldMessage(error, 'details')
  const generalMessage = error && !['reason', 'details'].includes(error.field ?? '') ? error.message : ''
  const length = [...details.trim()].length

  let body
  if (done) {
    body = <p role="status" className="text-sm text-primary">{done}</p>
  } else if (!open) {
    body = <button type="button" onClick={() => setOpen(true)} className={linkButton}>Denunciar anúncio</button>
  } else if (!isAuthenticated) {
    body = (
      <p className="text-sm text-ink-muted">
        Entre na sua conta para denunciar um anúncio.{' '}
        <Link to="/login" className="text-primary font-medium">Entrar</Link>
      </p>
    )
  } else if (user?.email_confirmed === false) {
    // Só `false` recusa: numa sessão antiga, sem o campo, quem decide é a API.
    body = <p className="text-sm text-ink-muted">Confirme seu e-mail para denunciar.</p>
  } else {
    body = (
      <form onSubmit={submit} noValidate className="space-y-3">
        <fieldset {...errorProps('report-reason', reasonMessage)}>
          <legend className="text-sm font-medium text-ink mb-2">Motivo</legend>
          <div className="space-y-1">
            {(Object.keys(REPORT_REASON_LABEL) as ReportReason[]).map(r => (
              <label key={r} className="flex min-h-9 cursor-pointer items-center gap-3 text-sm text-ink">
                <input type="radio" name="report-reason" value={r} checked={reason === r}
                  onChange={() => setReason(r)} className="h-5 w-5 accent-primary" />
                {REPORT_REASON_LABEL[r]}
              </label>
            ))}
          </div>
          <FieldError name="report-reason" error={reasonMessage} />
        </fieldset>
        <div>
          <label className="block">
            <span className="text-sm font-medium text-ink">Detalhes (obrigatório)</span>
            <textarea value={details} onChange={e => setDetails(e.target.value)} rows={3}
              className={inputClass} {...errorProps('report-details', detailsMessage)} />
          </label>
          <p className={`text-xs text-right ${length > MAX_DETAILS ? 'text-danger' : 'text-ink-muted'}`}>{length}/{MAX_DETAILS}</p>
          <FieldError name="report-details" error={detailsMessage} />
        </div>
        {generalMessage && <p role="alert" className="text-sm text-danger">{generalMessage}</p>}
        <div className="flex gap-2">
          <button type="submit" disabled={sending}
            className={`${buttonVariants.danger} ${buttonDisabled}`}>
            {sending ? 'Enviando...' : 'Enviar denúncia'}
          </button>
          <button type="button" onClick={cancel} className={buttonVariants.secondary}>Cancelar</button>
        </div>
      </form>
    )
  }

  return (
    <section aria-label="Denunciar anúncio" className="border-t border-line pt-4">
      {open && !done && <h2 className="text-base font-semibold text-ink mb-3">Denunciar anúncio</h2>}
      {body}
    </section>
  )
}
