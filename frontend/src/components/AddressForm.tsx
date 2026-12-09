import { useEffect } from 'react'
import { useCEP } from '../hooks/useCEP'
import { fieldMessage, type FormError } from '../lib/apiError'
import { COMPLEMENT_MAX } from '../lib/validateProfile'
import FormField from './FormField'

export interface AddressValues {
  cep: string; street: string; number: string; complement: string
  neighborhood: string; city: string; state: string
}

interface Props {
  values: AddressValues
  onChange: (field: keyof AddressValues, value: string) => void
  // Recusa da API; aparece junto do campo a que se refere.
  error?: FormError | null
}

export default function AddressForm({ values, onChange, error }: Props) {
  const { data, loading } = useCEP(values.cep)

  useEffect(() => {
    if (!data) return
    onChange('street', data.logradouro)
    onChange('neighborhood', data.bairro)
    onChange('city', data.localidade)
    onChange('state', data.uf)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [data])

  const field = (label: string, key: keyof AddressValues, placeholder = '', required = true) => (
    <FormField label={label} name={key} value={values[key]} onChange={v => onChange(key, v)} placeholder={placeholder}
      required={required} maxLength={key === 'complement' ? COMPLEMENT_MAX : undefined} error={fieldMessage(error, key)} />
  )

  return (
    <div className="space-y-3">
      {field('CEP', 'cep', '00000-000')}
      {loading && <p className="text-xs text-ink-muted">Buscando endereço...</p>}
      {field('Rua', 'street')}
      <div className="grid grid-cols-2 gap-3">
        {field('Número', 'number')}
        {field('Complemento', 'complement', 'ex: casa 2', false)}
      </div>
      {/* Opcional: o bairro vem do CEP na API; CEP sem bairro (cidade com CEP único) vale a cidade toda. */}
      <div className="space-y-1">
        {field('Bairro', 'neighborhood', '', false)}
        <p className="text-xs text-ink-muted">CEP sem bairro? Deixe em branco: vale a cidade toda.</p>
      </div>
      <div className="grid grid-cols-2 gap-3">
        {field('Cidade', 'city')}
        {field('Estado', 'state')}
      </div>
    </div>
  )
}
