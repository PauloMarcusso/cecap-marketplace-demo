import { useEffect, useState } from 'react'

const QUERY = '(min-width: 1024px)'

// Tela larga (lg do Tailwind). Sem matchMedia (jsdom) vale como larga, para os componentes montarem.
export function useDesktop(): boolean {
  const [desktop, setDesktop] = useState(() => typeof window.matchMedia !== 'function' || window.matchMedia(QUERY).matches)
  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return
    const mq = window.matchMedia(QUERY)
    const on = () => setDesktop(mq.matches)
    on()
    mq.addEventListener('change', on)
    return () => mq.removeEventListener('change', on)
  }, [])
  return desktop
}
