import { useEffect, useState, type FormEvent } from 'react'
import { authApi } from '../api/auth'
import { listingsApi } from '../api/listings'
import type { Me } from '../api/types'
import { useCEP } from '../hooks/useCEP'
import Button from './Button'
import FormField from './FormField'
import { fieldMessage, generalError, toFormError, type FormError } from '../lib/apiError'
import { formatDate, neighborhoodLabel } from '../lib/format'
import { useReportDirty } from '../lib/unsavedChanges'
import { useAuthStore } from '../store/authStore'

const FIELDS = ['cep', 'address', 'street', 'number', 'current_password'] as const

// Troca de CEP (e, com ele, de bairro) em Minha conta. O bairro novo vem do CEP, na API; aqui o
// ViaCEP só serve para dizer à pessoa, antes de enviar, para onde ela vai. Prazo, senha e a
// regra de levar os anúncios (só com a caixa marcada; sem ela ficam no bairro antigo) são da API: a tela as expõe e mostra a recusa.
export default function ChangeCepForm({ user, fresh, className }: { user: Me; fresh: boolean; className: string }) {
  const setUser = useAuthStore(s => s.setUser)
  const [cep, setCep] = useState('')
  // A rua é a do CEP até a pessoa digitar a dela.
  const [streetEdit, setStreetEdit] = useState<string | null>(null)
  const [number, setNumber] = useState('')
  const [password, setPassword] = useState('')
  // Desmarcada: sem marcar não se envia `move_listings` e os anúncios ficam no bairro antigo.
  const [moveListings, setMoveListings] = useState(false)
  // A caixa só some quando a consulta confirmou zero anúncios (em qualquer status); enquanto
  // pendente ou se falhar (null), aparece, para quem tem anúncios poder escolher.
  const [hasListings, setHasListings] = useState<boolean | null>(null)
  useEffect(() => {
    let cancelled = false
    listingsApi.mine(1).then(p => { if (!cancelled) setHasListings(p.items.length > 0) }, () => {})
    return () => { cancelled = true }
  }, [])
  const [error, setError] = useState<FormError | null>(null)
  const [done, setDone] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const { data, loading } = useCEP(cep)

  const street = streetEdit ?? data?.logradouro ?? ''

  const oldName = neighborhoodLabel(user) ?? user.neighborhood ?? 'o bairro atual'
  const newName = data
    ? (data.bairro || `${data.localidade} (cidade toda)`)
    : 'o bairro do CEP informado'
  // Só afirma que o bairro é o mesmo quando o ViaCEP respondeu e o nome coincide.
  const sameNeighborhood = !!data && !!neighborhoodLabel(user) &&
    newName.trim().toLowerCase() === neighborhoodLabel(user)!.trim().toLowerCase()
  const until = user.neighborhood_change_available_at
  const showBox = hasListings !== false
  // No mesmo bairro não há o que levar: a caixa fica de fora e não conta como alteração nem é enviada.
  const sendMove = showBox && !sameNeighborhood && moveListings

  useReportDirty(cep !== '' || number !== '' || password !== '' || sendMove || (streetEdit !== null && streetEdit !== (data?.logradouro ?? '')))

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    setDone('')
    setSubmitting(true)
    try {
      const me = await authApi.changeCep({
        cep, street, number, current_password: password,
        ...(sendMove ? { move_listings: true } : {}),
      })
      // O bairro, o contato e o feed passam a usar o perfil novo.
      setUser(me)
      setCep(''); setStreetEdit(null); setNumber(''); setPassword(''); setMoveListings(false)
      setDone(`CEP atualizado. Seu bairro agora é ${neighborhoodLabel(me) ?? me.neighborhood ?? 'o do novo CEP'}.`)
    } catch (err) {
      setError(toFormError(err, 'Não foi possível trocar o CEP. Tente novamente.'))
    } finally {
      setSubmitting(false)
    }
  }

  const general = generalError(error, FIELDS)
  // A recusa de endereço pode vir como `address` (rua e número juntos); aparece na rua.
  const streetError = fieldMessage(error, 'street') ?? fieldMessage(error, 'address')

  return (
    <form onSubmit={handleSubmit} noValidate aria-labelledby="cep-titulo" className={className}>
      <h2 id="cep-titulo" className="text-lg font-semibold text-ink">Trocar CEP</h2>
      <p className="text-sm text-ink-muted">
        O bairro vem do CEP. Depois da troca, só dá para mudar de bairro de novo em 30 dias.
      </p>
      {until && (
        <p className="text-sm text-warning">
          Você trocou de bairro há pouco: a próxima troca de bairro fica liberada em {formatDate(until)}.
        </p>
      )}
      <fieldset disabled={submitting || !fresh} className="min-w-0 space-y-4">
        <FormField label="Novo CEP" name="cep" value={cep} onChange={setCep} error={fieldMessage(error, 'cep')}
          placeholder="00000-000" autoComplete="postal-code" />
        {loading && <p className="text-sm text-ink-muted">Buscando endereço...</p>}
        {data && <p className="text-sm text-ink-muted">Bairro deste CEP: {newName}</p>}
        <FormField label="Rua" name="street" value={street} onChange={setStreetEdit} error={streetError} autoComplete="address-line1" />
        <FormField label="Número" name="number" value={number} onChange={setNumber} error={fieldMessage(error, 'number')} />
        <FormField label="Senha atual, para trocar o CEP" name="cep_current_password" type="password" value={password} onChange={setPassword}
          error={fieldMessage(error, 'current_password')} autoComplete="current-password" />
        {showBox && (
          <div className="space-y-2">
            {!sameNeighborhood && <label className="flex cursor-pointer items-start gap-3 rounded-control border border-line p-3 text-sm text-ink transition-colors duration-fast hover:border-line-strong has-[:checked]:border-primary has-[:checked]:bg-primary-light">
              <input type="checkbox" name="move_listings" checked={moveListings} onChange={e => setMoveListings(e.target.checked)} className="mt-0.5 h-5 w-5 shrink-0 accent-primary" />
              <span>Levar meus anúncios para o novo bairro</span>
            </label>}
            {sameNeighborhood ? (
              <p className="text-sm text-ink-muted">Este CEP é do mesmo bairro: seus anúncios não mudam.</p>
            ) : (
              <p className="text-sm text-warning">
                Isso muda quem vê seus anúncios e seus contatos: {moveListings
                  ? `eles saem de ${oldName} e passam a ser de ${newName}`
                  : `eles continuam para quem é de ${oldName}, e você deixa de ser dali`}.
              </p>
            )}
          </div>
        )}
      </fieldset>
      {general && <p role="alert" className="text-sm text-danger">{general}</p>}
      {done && <p role="status" className="text-sm text-success">{done}</p>}
      <Button type="submit" disabled={!fresh} loading={submitting} className="w-full">
        {submitting ? 'Trocando...' : 'Trocar CEP'}
      </Button>
    </form>
  )
}
