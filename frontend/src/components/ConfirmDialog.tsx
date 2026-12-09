import { type ReactNode, useEffect, useId, useRef } from 'react'
import Button from './Button'

interface Props {
  title: string
  message: string
  confirmLabel: string
  /** Ação destrutiva: o botão de confirmar fica vermelho. */
  danger?: boolean
  /** Informações extras mostradas abaixo da mensagem. */
  children?: ReactNode
  onConfirm: () => void
  onCancel: () => void
}

const FOCUSABLE = 'button:not([disabled]), a[href], input, select, textarea, [tabindex]:not([tabindex="-1"])'

// Diálogo de confirmação no lugar do window.confirm: role="dialog" modal, foco em "Cancelar"
// ao abrir, Tab preso dentro, Esc cancela e o foco volta a quem o abriu ao fechar.
export default function ConfirmDialog({ title, message, confirmLabel, danger = false, children, onConfirm, onCancel }: Props) {
  const titleId = useId()
  const messageId = useId()
  const box = useRef<HTMLDivElement>(null)
  const cancelRef = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    const opener = document.activeElement as HTMLElement | null
    cancelRef.current?.focus()
    return () => { opener?.focus?.() }
  }, [])

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Escape') {
      e.stopPropagation()
      onCancel()
      return
    }
    if (e.key !== 'Tab') return
    const items = box.current?.querySelectorAll<HTMLElement>(FOCUSABLE)
    if (!items || items.length === 0) return
    const first = items[0]
    const last = items[items.length - 1]
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus() }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus() }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-neutral-900/50 p-4 backdrop-blur-[2px] animate-fade-in sm:items-center" onKeyDown={onKeyDown}>
      <div ref={box} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-describedby={messageId}
        className="w-full max-w-md rounded-sheet bg-surface border border-line shadow-lg p-6 space-y-2 animate-dialog-in">
        <h2 id={titleId} className="text-lg font-semibold text-ink">{title}</h2>
        <p id={messageId} className="text-base text-ink-muted">{message}</p>
        {children}
        <div className="flex flex-col-reverse gap-2 pt-4 sm:flex-row sm:justify-end">
          <Button ref={cancelRef} variant="secondary" onClick={onCancel}>Cancelar</Button>
          <Button variant={danger ? 'danger' : 'primary'} onClick={onConfirm}>{confirmLabel}</Button>
        </div>
      </div>
    </div>
  )
}
