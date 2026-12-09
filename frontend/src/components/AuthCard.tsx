import type { ReactNode } from 'react'
import { Spinner } from './Button'

export type AuthIcon = 'mail' | 'lock' | 'check' | 'alert' | 'loading'

const ICON_PATH: Record<Exclude<AuthIcon, 'loading'>, string> = {
  mail: 'M4 6h16v12H4zM4 7l8 6 8-6',
  lock: 'M6 11h12v10H6zM8.5 11V7.5a3.5 3.5 0 0 1 7 0V11',
  check: 'm5 12 5 5L19 7',
  alert: 'M12 8v5M12 16.5h.01M12 3 2 20h20L12 3Z',
}

const ICON_TONE: Record<AuthIcon, string> = {
  mail: 'bg-primary-light text-primary',
  lock: 'bg-primary-light text-primary',
  check: 'bg-success-light text-success',
  alert: 'bg-danger-light text-danger',
  loading: 'bg-neutral-100 text-ink-muted',
}

// Moldura das telas curtas de conta (esqueci a senha, nova senha, confirmações): um cartão
// estreito e centralizado, com um ícone que diz o estado, o título da página e uma linha de
// explicação. O ícone é decorativo: o estado também está no texto.
export default function AuthCard({ icon, title, subtitle, children }: {
  icon: AuthIcon; title: string; subtitle?: ReactNode; children: ReactNode
}) {
  return (
    <div className="mx-auto max-w-md rounded-sheet border border-line bg-surface p-6 shadow-sm sm:p-8">
      <span aria-hidden="true" className={`mb-5 grid h-12 w-12 place-items-center rounded-full ${ICON_TONE[icon]}`}>
        {icon === 'loading' ? <Spinner className="h-6 w-6" /> : (
          <svg viewBox="0 0 24 24" className="h-6 w-6" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <path d={ICON_PATH[icon]} />
          </svg>
        )}
      </span>
      <h1 className="text-2xl font-bold text-ink">{title}</h1>
      {subtitle && <p className="mt-2 text-base text-ink-muted">{subtitle}</p>}
      <div className="mt-6 space-y-4">{children}</div>
    </div>
  )
}
