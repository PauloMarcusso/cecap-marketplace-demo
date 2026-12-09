import type { FormEvent, ReactNode } from 'react'

// Barra de busca e filtros das abas do admin: os campos lado a lado a partir de sm e em coluna no celular.
// É um `<form role="search">`, então Enter dentro de um campo dispara `onSubmit` (a busca).
export function AdminFilterBar({ label, onSubmit, children }: {
  label: string
  onSubmit?: () => void
  children: ReactNode
}) {
  const submit = (e: FormEvent) => { e.preventDefault(); onSubmit?.() }
  return (
    <form role="search" aria-label={label} onSubmit={submit}
      className="grid items-start gap-3 rounded-card border border-line bg-surface p-4 shadow-sm sm:grid-cols-2 lg:grid-cols-4">
      {children}
    </form>
  )
}

// Rótulo, controle e mensagem de erro de um filtro. `id` liga o erro ao controle (`errorProps(id, message)`);
// a mensagem aparece com id `${id}-erro`.
export function AdminField({ label, id, message, children }: {
  label: string
  id?: string
  message?: string
  children: ReactNode
}) {
  return (
    <div className="min-w-0">
      <label className="block">
        <span className="text-sm font-medium text-ink">{label}</span>
        {children}
      </label>
      {message && <p id={id ? `${id}-erro` : undefined} className="text-sm text-danger mt-1">{message}</p>}
    </div>
  )
}
