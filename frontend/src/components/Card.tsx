import type { HTMLAttributes } from 'react'
import { surfaceClass } from '../lib/ui'

// Superfície padrão para painéis e formulários: raio, borda e sombra dos tokens, padding de 16 px
// no celular e 24 px a partir de sm.
export default function Card({ className = '', ...rest }: HTMLAttributes<HTMLDivElement>) {
  return <div className={`${surfaceClass} p-4 sm:p-6 ${className}`.trim()} {...rest} />
}
