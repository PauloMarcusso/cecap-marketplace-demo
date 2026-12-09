import { Component, type ErrorInfo, type ReactNode } from 'react'
import { buttonClass } from '../lib/ui'

// Fica fora do Router e das stores de propósito: precisa renderizar mesmo se o erro vier do
// Layout. Por isso usa <a> comum e não o Layout.
export default class ErrorBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error(error, info.componentStack)
  }

  render() {
    if (!this.state.failed) return this.props.children
    return (
      <main role="alert" className="min-h-screen flex items-center justify-center bg-canvas p-6">
        <div className="w-full max-w-md rounded-sheet border border-line bg-surface p-8 text-center shadow-sm">
          <span aria-hidden="true" className="mx-auto mb-5 grid h-12 w-12 place-items-center rounded-full bg-danger-light text-danger">
            <svg viewBox="0 0 24 24" className="h-6 w-6" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M12 8v5M12 16.5h.01M12 3 2 20h20L12 3Z" />
            </svg>
          </span>
          <h1 className="text-2xl font-bold text-ink">Algo deu errado</h1>
          <p className="mt-2 text-base text-ink-muted">Não foi possível mostrar esta tela. Recarregue a página para tentar de novo.</p>
          <button type="button" className={`${buttonClass('primary', 'lg')} mt-6 w-full`} onClick={() => window.location.reload()}>
            Recarregar
          </button>
        </div>
      </main>
    )
  }
}
