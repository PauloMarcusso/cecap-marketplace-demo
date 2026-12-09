import { inputClass } from '../../lib/ui'

const btn = 'text-sm px-3 py-1.5 rounded-lg border disabled:opacity-50'

// Campo de texto e botão de uma ação do admin sobre um item (motivo da remoção, nota do
// arquivamento). Com `required`, o botão só se ativa com texto; o texto vai sem espaços nas pontas.
export default function ReasonAction({ label, action, value, onChange, onSubmit, busy, required = false, danger = false }: {
  label: string
  action: string
  value: string
  onChange: (text: string) => void
  onSubmit: (text: string) => void
  busy: boolean
  required?: boolean
  danger?: boolean
}) {
  const trimmed = value.trim()
  return (
    <div className="w-full space-y-2">
      <label className="block">
        <span className="text-sm font-medium text-ink">{label}</span>
        <input value={value} onChange={e => onChange(e.target.value)} className={inputClass} />
      </label>
      <button type="button" disabled={busy || (required && trimmed === '')} onClick={() => onSubmit(trimmed)}
        className={`${btn} ${danger ? 'text-danger border-danger' : 'text-ink border-line-strong'}`}>{action}</button>
    </div>
  )
}
