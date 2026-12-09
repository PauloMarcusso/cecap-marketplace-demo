import type { ReactNode } from 'react'
import { focusRing } from '../../lib/ui'

// Classes dos botões de ação de uma linha ou cartão (com foco visível).
// O chamador dá a cor (texto e borda): neutra ou de perigo.
export const adminActionClass =
  `inline-flex min-h-9 items-center justify-center gap-1.5 rounded-control border bg-surface px-3 text-sm font-medium shadow-sm ` +
  `transition-colors duration-fast hover:bg-neutral-50 disabled:cursor-not-allowed disabled:opacity-50 ${focusRing}`

// Área de ações de um item: quebra em linhas no celular, sem estourar a largura.
export function AdminActions({ label, children }: { label: string; children: ReactNode }) {
  return <div role="group" aria-label={label} className="flex flex-wrap items-center gap-2">{children}</div>
}
