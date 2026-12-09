import { useEffect } from 'react'
import { TOAST_MS, useToastStore, type Toast } from '../store/toastStore'

function ToastItem({ toast }: { toast: Toast }) {
  const dismiss = useToastStore(s => s.dismiss)
  useEffect(() => {
    const t = setTimeout(() => dismiss(toast.id), TOAST_MS)
    return () => clearTimeout(t)
  }, [toast.id, dismiss])
  return (
    <li className="pointer-events-auto flex items-center gap-3 rounded-card bg-neutral-900 py-2.5 pl-4 pr-2 text-sm text-white shadow-lg animate-toast-in motion-reduce:animate-none">
      <svg aria-hidden="true" viewBox="0 0 24 24" className="h-5 w-5 shrink-0 text-primary-soft" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
        <path d="m5 12 5 5L19 7" />
      </svg>
      <span className="min-w-0 flex-1">{toast.text}</span>
      <button type="button" aria-label="Fechar aviso" onClick={() => dismiss(toast.id)}
        className="grid h-8 w-8 shrink-0 place-items-center rounded-control text-white/70 hover:bg-white/10 hover:text-white focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white">
        <svg aria-hidden="true" viewBox="0 0 24 24" className="h-4 w-4" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
          <path d="M6 6l12 12M18 6 6 18" />
        </svg>
      </button>
    </li>
  )
}

// Região dos avisos passageiros. Fica sempre montada (no Layout): leitores de tela só anunciam
// o que muda dentro de uma região viva que já existia. Embaixo e no centro no celular, no canto
// direito no desktop, acima de tudo menos dos diálogos.
export default function Toaster() {
  const toasts = useToastStore(s => s.toasts)
  return (
    <div aria-live="polite" className="pointer-events-none fixed inset-x-0 bottom-0 z-40 flex justify-center p-4 sm:justify-end">
      <ul className="flex w-full max-w-sm flex-col gap-2">
        {toasts.map(t => <ToastItem key={t.id} toast={t} />)}
      </ul>
    </div>
  )
}
