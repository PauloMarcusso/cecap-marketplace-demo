import type { ReactNode } from 'react'

export type BadgeTone = 'neutral' | 'primary' | 'success' | 'warning' | 'danger'

const tones: Record<BadgeTone, string> = {
  neutral: 'bg-neutral-100 text-ink-muted ring-neutral-300',
  primary: 'bg-primary-light text-primary ring-primary-soft',
  success: 'bg-success-light text-success ring-success/25',
  warning: 'bg-warning-light text-warning ring-warning-line',
  danger: 'bg-danger-light text-danger ring-danger/25',
}

/** Selo curto (categoria, status). Cor nunca é a única pista: o texto diz o estado. */
export default function Badge({ tone = 'neutral', className = '', children }: {
  tone?: BadgeTone; className?: string; children: ReactNode
}) {
  return (
    <span className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-medium ring-1 ring-inset ${tones[tone]} ${className}`.trim()}>
      {children}
    </span>
  )
}
