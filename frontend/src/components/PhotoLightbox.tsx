import { useCallback, useEffect, useId, useRef, useState, type KeyboardEvent, type TouchEvent } from 'react'
import { focusRing } from '../lib/ui'

interface Props {
  photos: string[]
  index: number
  title: string
  onIndex: (i: number) => void
  onClose: () => void
}

const FOCUSABLE = 'button:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])'
const SWIPE_MIN_PX = 40
const MAX_ZOOM = 4

const distance = (t: React.TouchList) => Math.hypot(t[0].clientX - t[1].clientX, t[0].clientY - t[1].clientY)

// Foto ampliada em tela cheia: role="dialog" modal com rótulo, foco no "Fechar" ao abrir e Tab preso
// dentro, Esc fecha, setas e deslizar trocam de foto, pinça amplia (dois toques, sem dependência) e o
// fundo não rola enquanto está aberta. Quem a abriu devolve o foco ao fechar.
export default function PhotoLightbox({ photos, index, title, onIndex, onClose }: Props) {
  const titleId = useId()
  const box = useRef<HTMLDivElement>(null)
  const closeRef = useRef<HTMLButtonElement>(null)
  const swipe = useRef<{ x: number; y: number } | null>(null)
  const pinch = useRef<{ dist: number; scale: number } | null>(null)
  const pan = useRef<{ x: number; y: number; ox: number; oy: number } | null>(null)
  const [scale, setScale] = useState(1)
  const [pos, setOffset] = useState({ x: 0, y: 0 })
  const offset = pos
  const total = photos.length

  useEffect(() => {
    const previous = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    closeRef.current?.focus()
    return () => { document.body.style.overflow = previous }
  }, [])

  useEffect(() => { setScale(1); setOffset({ x: 0, y: 0 }) }, [index])

  const goTo = (i: number) => onIndex(Math.min(Math.max(i, 0), total - 1))

  const handleKey = useCallback((e: { key: string; shiftKey: boolean; preventDefault: () => void; stopPropagation: () => void }) => {
    if (e.key === 'Escape') { e.stopPropagation(); onClose(); return }
    if (e.key === 'ArrowLeft') { onIndex(Math.min(Math.max(index - 1, 0), total - 1)); return }
    if (e.key === 'ArrowRight') { onIndex(Math.min(Math.max(index + 1, 0), total - 1)); return }
    if (e.key !== 'Tab') return
    // Os focáveis são lidos na hora: nas pontas, o botão desabilitado fica fora da ordem do Tab.
    const items = box.current?.querySelectorAll<HTMLElement>(FOCUSABLE)
    if (!items || items.length === 0) return
    const first = items[0]
    const last = items[items.length - 1]
    const active = document.activeElement
    if (!active || !box.current?.contains(active) || !Array.from(items).includes(active as HTMLElement)) { e.preventDefault(); (e.shiftKey ? last : first).focus() }
    else if (e.shiftKey && active === first) { e.preventDefault(); last.focus() }
    else if (!e.shiftKey && active === last) { e.preventDefault(); first.focus() }
  }, [index, total, onIndex, onClose])

  const onKeyDown = (e: KeyboardEvent) => handleKey(e)

  // Se o foco sair do diálogo (clique na foto, botão que some), o teclado continua valendo.
  useEffect(() => {
    const h = (e: globalThis.KeyboardEvent) => {
      if (box.current?.contains(e.target as Node)) return
      handleKey(e)
    }
    document.addEventListener('keydown', h)
    return () => document.removeEventListener('keydown', h)
  }, [handleKey])

  const clampOffset = (x: number, y: number, s: number) => {
    const w = box.current?.clientWidth || window.innerWidth
    const h = box.current?.clientHeight || window.innerHeight
    const mx = ((s - 1) * w) / 2
    const my = ((s - 1) * h) / 2
    return { x: Math.min(Math.max(x, -mx), mx), y: Math.min(Math.max(y, -my), my) }
  }

  const onTouchStart = (e: TouchEvent) => {
    if (e.touches.length === 2) {
      pinch.current = { dist: distance(e.touches), scale }
      swipe.current = null
      pan.current = null
    } else {
      pinch.current = null
      pan.current = e.touches.length === 1 && scale > 1
        ? { x: e.touches[0].clientX, y: e.touches[0].clientY, ox: offset.x, oy: offset.y } : null
      swipe.current = e.touches.length === 1 && scale === 1 ? { x: e.touches[0].clientX, y: e.touches[0].clientY } : null
    }
  }
  const onTouchMove = (e: TouchEvent) => {
    if (e.touches.length === 2 && pinch.current) {
      const next = pinch.current.scale * (distance(e.touches) / pinch.current.dist)
      const s = Math.min(Math.max(next, 1), MAX_ZOOM)
      setScale(s)
      setOffset(o => s === 1 ? { x: 0, y: 0 } : clampOffset(o.x, o.y, s)) // volta ao centro ao sair do zoom
    } else if (e.touches.length === 1 && pan.current && scale > 1) {
      const p = pan.current
      setOffset(clampOffset(p.ox + e.touches[0].clientX - p.x, p.oy + e.touches[0].clientY - p.y, scale))
    }
  }
  const onTouchEnd = (e: TouchEvent) => {
    if (e.touches.length === 0) { pinch.current = null; pan.current = null }
    if (!swipe.current || e.changedTouches.length !== 1) return
    const dx = e.changedTouches[0].clientX - swipe.current.x
    const dy = e.changedTouches[0].clientY - swipe.current.y
    swipe.current = null
    if (scale === 1 && Math.abs(dx) >= SWIPE_MIN_PX && Math.abs(dx) > Math.abs(dy)) goTo(index + (dx < 0 ? 1 : -1))
  }
  const onTouchCancel = () => { swipe.current = null; pinch.current = null; pan.current = null }

  const btn = `grid h-11 w-11 place-items-center rounded-full bg-white/15 text-white backdrop-blur transition duration-fast hover:bg-white/25 disabled:opacity-0 disabled:pointer-events-none ${focusRing}`

  return (
    <div className="fixed inset-0 z-50 bg-neutral-900 animate-fade-in" onKeyDown={onKeyDown}>
      <div ref={box} tabIndex={-1} role="dialog" aria-modal="true" aria-labelledby={titleId} className="absolute inset-0 flex items-center justify-center outline-none">
        <h2 id={titleId} className="sr-only">Foto ampliada: {title}</h2>
        <img src={photos[index]} alt={title} draggable={false}
          onTouchStart={onTouchStart} onTouchMove={onTouchMove} onTouchEnd={onTouchEnd} onTouchCancel={onTouchCancel}
          style={{ transform: `translate(${offset.x}px, ${offset.y}px) scale(${scale})`, touchAction: scale > 1 ? 'none' : 'pan-y' }}
          className="h-full w-full select-none object-contain" />
        <button ref={closeRef} type="button" onClick={onClose}
          className={`absolute left-3 top-3 inline-flex min-h-11 items-center rounded-full bg-white/15 px-4 text-sm font-medium text-white backdrop-blur hover:bg-white/25 ${focusRing}`}>
          Fechar
        </button>
        {total > 1 && (
          <>
            <span role="status" className="absolute right-3 top-3 rounded-full bg-neutral-900/70 px-2.5 py-1 text-xs font-medium tabular-nums text-white">
              {index + 1} de {total}
            </span>
            {[-1, 1].map(step => (
              <button key={step} type="button" aria-label={step < 0 ? 'Foto anterior' : 'Próxima foto'}
                disabled={index + step < 0 || index + step >= total}
                onClick={() => goTo(index + step)}
                className={`absolute top-1/2 -translate-y-1/2 ${step < 0 ? 'left-3' : 'right-3'} ${btn}`}>
                <svg aria-hidden="true" viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="2.25" strokeLinecap="round" strokeLinejoin="round">
                  <path d={step < 0 ? 'm15 18-6-6 6-6' : 'm9 18 6-6-6-6'} />
                </svg>
              </button>
            ))}
          </>
        )}
      </div>
    </div>
  )
}
