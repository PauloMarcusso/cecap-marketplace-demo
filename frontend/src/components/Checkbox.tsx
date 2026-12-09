import type { ReactNode } from 'react'
import { errorProps } from '../lib/ui'
import { FieldError } from './FormField'

// Caixa de marcar com a recusa (da API ou do app) logo abaixo, ligada a ela para leitor de tela.
export default function Checkbox({ name, checked, onChange, error, children }: {
  name: string; checked: boolean; onChange: (v: boolean) => void; error?: string; children: ReactNode
}) {
  return (
    <div>
      <label className="flex cursor-pointer items-start gap-3 text-sm text-ink">
        <input type="checkbox" checked={checked} onChange={e => onChange(e.target.checked)}
          {...errorProps(name, error)} className="mt-0.5 h-5 w-5 shrink-0 cursor-pointer rounded accent-primary" />
        <span>{children}</span>
      </label>
      <FieldError name={name} error={error} />
    </div>
  )
}
