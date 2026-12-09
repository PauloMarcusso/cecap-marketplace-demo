import { focusRing } from '../../lib/ui'

// Filtro aplicado a partir de um item da lista (dono, bairro, admin): mostra o nome e sai pelo ×.
export default function FilterTag({ label, onRemove }: { label: string; onRemove: () => void }) {
  return (
    <span className="inline-flex items-center gap-1 rounded-full border border-primary-soft bg-primary-light py-1 pl-3 pr-1 text-sm font-medium text-primary">
      <span>{label}</span>
      <button type="button" onClick={onRemove} aria-label={`Tirar o filtro ${label}`}
        className={`grid h-6 w-6 place-items-center rounded-full transition-colors duration-fast hover:bg-surface ${focusRing}`}>
        <svg aria-hidden="true" viewBox="0 0 24 24" className="h-3.5 w-3.5" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round"><path d="M6 6l12 12M18 6 6 18" /></svg>
      </button>
    </span>
  )
}
