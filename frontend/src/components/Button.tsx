import type { ComponentPropsWithRef, ReactNode } from 'react'
import { buttonClass, buttonDisabled, type ButtonSize, type ButtonVariant } from '../lib/ui'

interface Props extends ComponentPropsWithRef<'button'> {
  variant?: ButtonVariant
  size?: ButtonSize
  /** Mostra o estado de carregamento: bloqueia o clique, gira o ícone e avisa o leitor de tela (aria-busy). */
  loading?: boolean
}

// Ícone de carregamento: decorativo, o aria-busy do botão é que avisa.
export function Spinner({ className = 'h-4 w-4' }: { className?: string }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" className={`${className} animate-spin motion-reduce:animate-none`}>
      <circle cx="12" cy="12" r="9" stroke="currentColor" strokeOpacity="0.25" strokeWidth="3" />
      <path d="M21 12a9 9 0 0 0-9-9" stroke="currentColor" strokeWidth="3" strokeLinecap="round" />
    </svg>
  )
}

export default function Button({ variant = 'primary', size = 'md', loading = false, disabled, className = '', type = 'button', children, ...rest }: Props) {
  return (
    <button
      type={type}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      className={`${buttonClass(variant, size)} ${buttonDisabled} ${className}`.trim()}
      {...rest}
    >
      {loading && <Spinner />}
      {children}
    </button>
  )
}

const iconSizes: Record<ButtonSize, string> = { sm: 'h-9 w-9', md: 'h-11 w-11', lg: 'h-12 w-12' }

/** Botão só de ícone: o nome acessível é obrigatório, porque não há texto visível. */
export function IconButton({ label, variant = 'ghost', size = 'md', className = '', type = 'button', children, ...rest }:
  Omit<Props, 'aria-label' | 'loading'> & { label: string; children: ReactNode }) {
  return (
    <button type={type} aria-label={label}
      className={`${buttonClass(variant, size)} ${iconSizes[size]} !px-0 ${buttonDisabled} ${className}`.trim()} {...rest}>
      {children}
    </button>
  )
}
