import { useEffect, useRef, useState, type ChangeEvent, type KeyboardEvent, type PointerEvent, type ReactNode } from 'react'
import Button from './Button'
import { focusRing } from '../lib/ui'
import { paintAdjusted, renderAdjustedImage } from '../lib/imageCompressor'
import {
  clampAdjust, FRAME_4_3, initialAdjust, MAX_ZOOM, MIN_ZOOM, moveBy, moveLimits, openingAdjust, rotate, zoomBy,
  ZOOM_STEP, type Frame, type PhotoAdjust,
} from '../lib/photoFrame'
import { photoKeyAction, type PhotoKeyAction } from '../lib/photoKeys'

interface Props {
  // Sempre o arquivo original: reabrir parte dele, não do resultado anterior.
  file: File
  onApply: (adjusted: File) => void
  onCancel: () => void
  // Moldura do ajuste: 4:3 nas fotos de anúncio; a faixa do banner na foto de fundo do destaque.
  frame?: Frame
  // Onde a foto aparece, para o texto do diálogo.
  where?: string
}

const PREVIEW_W = 640
const MOVE_STEP = 0.25 // unidades da moldura (4x3 ou 5x2)
const SLIDER_KEY_STEP = 0.1 // setas no slider: 10 pontos percentuais de zoom
const EPS = 1e-6
const PAD = 'bg-white shadow-sm aria-disabled:bg-transparent aria-disabled:shadow-none'
const FOCUSABLE = 'button:not(:disabled), input:not(:disabled), [tabindex="0"]'

// Botão quadrado de ícone (44 px, alvo de toque). `inactive` marca o limite (nada a fazer) sem
// tirar o botão da ordem do Tab: um botão desabilitado com foco jogaria o foco para fora do diálogo.
function IconButton({ label, onClick, disabled, inactive, children, className = '', shape = 'rounded-lg' }: {
  label: string; onClick: () => void; disabled?: boolean; inactive?: boolean; children: ReactNode; className?: string
  shape?: string
}) {
  return (
    <button type="button" aria-label={label} title={label} disabled={disabled} aria-disabled={inactive || undefined}
      onClick={inactive ? undefined : onClick}
      className={`inline-flex h-11 w-11 shrink-0 items-center justify-center ${shape} text-ink transition-colors
        hover:bg-primary-light hover:text-primary active:bg-primary-soft
        aria-disabled:cursor-default aria-disabled:text-line-strong aria-disabled:hover:bg-transparent
        disabled:cursor-not-allowed disabled:opacity-40 ${focusRing} ${className}`}>
      {children}
    </button>
  )
}

function Icon({ d, className = 'h-5 w-5' }: { d: string; className?: string }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24" className={className} fill="none" stroke="currentColor"
      strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d={d} />
    </svg>
  )
}

const ICONS = {
  rotateLeft: 'M3 4v5h5M3.5 13a8.5 8.5 0 1 0 2-8.5L3 9',
  rotateRight: 'M21 4v5h-5M20.5 13a8.5 8.5 0 1 1-2-8.5L21 9',
  minus: 'M5 12h14',
  plus: 'M12 5v14M5 12h14',
  up: 'M12 19V5M6 11l6-6 6 6',
  down: 'M12 5v14M6 13l6 6 6-6',
  left: 'M19 12H5M11 6l-6 6 6 6',
  right: 'M5 12h14M13 6l6 6-6 6',
  center: 'M12 3v4M12 17v4M3 12h4M17 12h4M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6',
  reset: 'M4 12a8 8 0 1 0 2.3-5.7L4 8.6M4 4v4.6h4.6',
}

function Kbd({ children }: { children: ReactNode }) {
  return (
    <kbd className="inline-flex min-w-[1.375rem] items-center justify-center rounded border border-line bg-canvas px-1 font-sans text-[0.7rem] font-medium leading-5 text-ink shadow-[inset_0_-1px_0_rgba(0,0,0,0.08)]">
      {children}
    </kbd>
  )
}

// Editor de enquadramento (moldura 4:3 ou a do banner): girar, aproximar/afastar e mover a foto. Devolve o arquivo final em
// onApply ou nada em onCancel. A prévia e a imagem final usam o mesmo desenho (paintAdjusted).
export default function PhotoEditor({ file, onApply, onCancel, frame = FRAME_4_3, where = 'no anúncio' }: Props) {
  const previewH = Math.round(PREVIEW_W * frame.h / frame.w)
  const [bitmap, setBitmap] = useState<ImageBitmap | null>(null)
  const [adjust, setAdjust] = useState<PhotoAdjust>(initialAdjust)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [dragging, setDragging] = useState(false)
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const boxRef = useRef<HTMLDivElement>(null)
  const drag = useRef<{ id: number; x: number; y: number } | null>(null)
  const alive = useRef(true)

  useEffect(() => {
    alive.current = true
    return () => { alive.current = false }
  }, [])

  useEffect(() => {
    // Flag local: cada execução do efeito só vale para a sua própria promessa.
    let cancelled = false
    let made: ImageBitmap | null = null
    createImageBitmap(file).then(b => {
      if (cancelled) { b.close(); return }
      made = b
      setBitmap(b)
      setAdjust(openingAdjust(b.width, b.height, 0, frame)) // abre com a foto cobrindo a moldura
    }).catch(() => { if (!cancelled) setError('Não foi possível abrir esta foto.') })
    return () => { cancelled = true; made?.close() }
  }, [file, frame])

  useEffect(() => {
    const ctx = canvasRef.current?.getContext('2d')
    if (bitmap && ctx) paintAdjusted(ctx, bitmap, adjust, PREVIEW_W, previewH, frame)
  }, [bitmap, adjust, previewH, frame])

  // Ao abrir, guarda quem tinha o foco (o botão "Ajustar foto N") e devolve ao fechar, se ainda existir.
  useEffect(() => {
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
    canvasRef.current?.focus()
    return () => { if (opener?.isConnected) opener.focus() }
  }, [])

  const dims = bitmap ? { w: bitmap.width, h: bitmap.height } : { w: frame.w, h: frame.h }
  const update = (fn: (a: PhotoAdjust) => PhotoAdjust) => setAdjust(a => (bitmap ? fn(a) : a))
  const opening = (rotation: PhotoAdjust['rotation'] = 0) => openingAdjust(dims.w, dims.h, rotation, frame)
  const turn = (dir: 1 | -1) => update(a => rotate(dims.w, dims.h, a, dir, frame))
  const zoom = (f: number) => update(a => zoomBy(dims.w, dims.h, a, f, frame))
  const move = (dx: number, dy: number) => update(a => moveBy(dims.w, dims.h, a, dx, dy, frame))
  const center = () => update(a => opening(a.rotation)) // volta ao enquadramento de abertura da rotação atual
  const onSlider = (e: ChangeEvent<HTMLInputElement>) => {
    const v = Number(e.target.value)
    update(a => zoomBy(dims.w, dims.h, a, v / a.zoom, frame))
  }
  // Setas no slider andam 10 pontos percentuais; o step fino (0.01) fica para o arraste com o mouse.
  const onSliderKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    const delta = { ArrowRight: SLIDER_KEY_STEP, ArrowUp: SLIDER_KEY_STEP, ArrowLeft: -SLIDER_KEY_STEP, ArrowDown: -SLIDER_KEY_STEP }[e.key]
    if (delta === undefined || busy) return
    e.preventDefault()
    update(a => zoomBy(dims.w, dims.h, a, Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, Math.round((a.zoom + delta) * 100) / 100)) / a.zoom, frame))
  }

  // Até onde a foto ainda anda em cada eixo: no limite, a seta correspondente fica inativa.
  const lim = moveLimits(dims.w, dims.h, adjust, frame)
  const can = {
    up: adjust.y > -lim.y + EPS, down: adjust.y < lim.y - EPS,
    left: adjust.x > -lim.x + EPS, right: adjust.x < lim.x - EPS,
  }
  const centered = Math.abs(adjust.x) < EPS && Math.abs(adjust.y) < EPS
  const atOpening = centered && Math.abs(adjust.zoom - opening(adjust.rotation).zoom) < EPS
  const start = opening()
  const pristine = adjust.rotation === 0 && Math.abs(adjust.zoom - start.zoom) < EPS && centered
  const percent = Math.round(adjust.zoom * 100)

  const actions: Record<PhotoKeyAction, () => void> = {
    left: () => move(-MOVE_STEP, 0), right: () => move(MOVE_STEP, 0),
    up: () => move(0, -MOVE_STEP), down: () => move(0, MOVE_STEP),
    zoomIn: () => zoom(ZOOM_STEP), zoomOut: () => zoom(1 / ZOOM_STEP),
    rotateRight: () => turn(1), rotateLeft: () => turn(-1),
  }

  // Atalhos valem em qualquer controle do diálogo; no slider, as setas ficam com ele (mudam o zoom).
  const onBoxKeyDown = (e: KeyboardEvent) => {
    if (e.key === 'Escape') { e.stopPropagation(); onCancel(); return }
    if (e.key === 'Tab' && boxRef.current) {
      const focusable = boxRef.current.querySelectorAll<HTMLElement>(FOCUSABLE)
      const first = focusable[0]
      const last = focusable[focusable.length - 1]
      if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus() }
      else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus() }
      return
    }
    const action = photoKeyAction(e)
    if (!action || busy) return
    const onSliderEl = e.target instanceof HTMLInputElement
    if (onSliderEl && e.key.startsWith('Arrow')) return
    e.preventDefault()
    actions[action]()
  }

  const onPointerDown = (e: PointerEvent<HTMLCanvasElement>) => {
    drag.current = { id: e.pointerId, x: e.clientX, y: e.clientY }
    e.currentTarget.setPointerCapture?.(e.pointerId)
    setDragging(true)
  }
  const onPointerMove = (e: PointerEvent<HTMLCanvasElement>) => {
    const d = drag.current
    if (!d || d.id !== e.pointerId) return
    const width = e.currentTarget.getBoundingClientRect().width
    if (width === 0) return
    const k = frame.w / width
    move((e.clientX - d.x) * k, (e.clientY - d.y) * k)
    drag.current = { id: d.id, x: e.clientX, y: e.clientY }
  }
  const endDrag = (e: PointerEvent<HTMLCanvasElement>) => {
    if (drag.current?.id === e.pointerId) { drag.current = null; setDragging(false) }
  }

  const apply = async () => {
    if (!bitmap || busy) return
    setBusy(true)
    try {
      const final = await renderAdjustedImage(file, clampAdjust(bitmap.width, bitmap.height, adjust, frame), frame)
      if (alive.current) onApply(final)
    } catch {
      if (alive.current) { setError('Não foi possível ajustar esta foto. Tente de novo ou cancele.'); setBusy(false) }
    }
  }

  const ready = !!bitmap && !busy
  const off = !ready
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-3 sm:p-4" onKeyDown={onBoxKeyDown}>
      <div ref={boxRef} role="dialog" aria-modal="true" aria-labelledby="photo-editor-title"
        className="flex max-h-full w-full max-w-xl flex-col overflow-hidden rounded-2xl bg-white shadow-xl">
        <div className="overflow-y-auto px-4 pt-4 sm:px-5 sm:pt-5">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
              <h2 id="photo-editor-title" className="text-lg font-bold text-ink">Ajustar foto</h2>
              <p className="mt-0.5 text-sm text-ink-muted">A moldura mostra a foto como ela aparece {where}.</p>
            </div>
            <button type="button" disabled={off} aria-disabled={pristine || undefined}
              title="Voltar ao enquadramento de abertura, sem giro"
              onClick={pristine ? undefined : () => setAdjust(start)}
              className={`-mr-2 -mt-1.5 inline-flex h-11 shrink-0 items-center gap-1.5 rounded-lg px-3 text-sm font-medium text-primary transition-colors
                hover:bg-primary-light aria-disabled:cursor-default aria-disabled:text-line-strong aria-disabled:hover:bg-transparent
                disabled:cursor-not-allowed disabled:opacity-40 ${focusRing}`}>
              <Icon d={ICONS.reset} className="h-4 w-4" />
              Restaurar
            </button>
          </div>

          <div className="relative mt-3">
            <canvas ref={canvasRef} width={PREVIEW_W} height={previewH} tabIndex={0}
              aria-label="Enquadramento da foto" aria-describedby="photo-editor-help"
              className={`block w-full touch-none select-none rounded-card bg-canvas ring-1 ring-inset ring-black/10
                ${dragging ? 'cursor-grabbing' : 'cursor-grab'} ${focusRing}`}
              style={{ aspectRatio: `${frame.w} / ${frame.h}` }}
              onPointerDown={onPointerDown} onPointerMove={onPointerMove}
              onPointerUp={endDrag} onPointerCancel={endDrag} onLostPointerCapture={endDrag} />
            {/* Grade de terços enquanto arrasta, para alinhar o assunto. */}
            <div aria-hidden="true"
              className={`pointer-events-none absolute inset-0 rounded-card transition-opacity duration-150 ${dragging ? 'opacity-100' : 'opacity-0'}`}
              style={{
                backgroundImage: 'linear-gradient(to right, rgba(255,255,255,.7) 1px, transparent 1px), linear-gradient(to bottom, rgba(255,255,255,.7) 1px, transparent 1px)',
                backgroundSize: '33.333% 33.333%',
                backgroundPosition: '-1px -1px',
                boxShadow: 'inset 0 0 0 1px rgba(255,255,255,.7)',
              }} />
            {!bitmap && !error && (
              <p className="absolute inset-0 flex items-center justify-center text-sm text-ink-muted">Abrindo a foto…</p>
            )}
          </div>
          {error && <p role="alert" className="mt-2 text-sm text-danger">{error}</p>}

          {/* Zoom: botões nas pontas do slider, com o valor ao lado. */}
          <div className="mt-3 flex items-center gap-1">
            <IconButton label="Afastar" disabled={off} inactive={adjust.zoom <= MIN_ZOOM + EPS} onClick={() => zoom(1 / ZOOM_STEP)}>
              <Icon d={ICONS.minus} />
            </IconButton>
            <input type="range" aria-label="Zoom" aria-valuetext={`${percent}%`}
              min={MIN_ZOOM} max={MAX_ZOOM} step={0.01} value={adjust.zoom} disabled={off} onChange={onSlider} onKeyDown={onSliderKeyDown}
              className={`h-11 min-w-0 flex-1 cursor-pointer rounded-lg accent-primary disabled:cursor-not-allowed disabled:opacity-40 ${focusRing}`} />
            <IconButton label="Aproximar" disabled={off} inactive={adjust.zoom >= MAX_ZOOM - EPS} onClick={() => zoom(ZOOM_STEP)}>
              <Icon d={ICONS.plus} />
            </IconButton>
            <output aria-hidden="true" className="w-12 shrink-0 text-right text-sm font-medium tabular-nums text-ink-muted">
              {percent}%
            </output>
          </div>

          <div className="mt-2 flex items-start gap-4 border-t border-line pt-3">
            {/* Pad direcional: as quatro setas e, no centro, centralizar. */}
            <div role="group" aria-label="Mover a foto"
              className="grid shrink-0 grid-cols-3 gap-0.5 rounded-card border border-line bg-canvas p-0.5">
              <span />
              <IconButton label="Mover para cima" className={PAD} disabled={off} inactive={!can.up} onClick={() => move(0, -MOVE_STEP)}><Icon d={ICONS.up} /></IconButton>
              <span />
              <IconButton label="Mover para a esquerda" className={PAD} disabled={off} inactive={!can.left} onClick={() => move(-MOVE_STEP, 0)}><Icon d={ICONS.left} /></IconButton>
              <IconButton label="Centralizar" className={PAD} disabled={off} inactive={atOpening} onClick={center}><Icon d={ICONS.center} className="h-4 w-4" /></IconButton>
              <IconButton label="Mover para a direita" className={PAD} disabled={off} inactive={!can.right} onClick={() => move(MOVE_STEP, 0)}><Icon d={ICONS.right} /></IconButton>
              <span />
              <IconButton label="Mover para baixo" className={PAD} disabled={off} inactive={!can.down} onClick={() => move(0, MOVE_STEP)}><Icon d={ICONS.down} /></IconButton>
              <span />
            </div>

            <div className="flex min-w-0 flex-1 flex-col gap-2">
              <div className="flex">
                <div role="group" aria-label="Girar a foto" className="flex divide-x divide-line rounded-lg border border-line bg-white shadow-sm">
                  <IconButton label="Girar à esquerda" shape="rounded-l-[7px]" disabled={off} onClick={() => turn(-1)}><Icon d={ICONS.rotateLeft} /></IconButton>
                  <IconButton label="Girar à direita" shape="rounded-r-[7px]" disabled={off} onClick={() => turn(1)}><Icon d={ICONS.rotateRight} /></IconButton>
                </div>
              </div>
              <p id="photo-editor-help" className="text-xs leading-6 text-ink-muted">
                Arraste a foto ou use as setas ao lado para mover.
                {/* No celular não há teclado: a dica de atalhos só aparece a partir de sm. */}
                <span className="hidden sm:inline">{' '}No teclado:{' '}
                <span className="inline-flex gap-0.5 align-middle"><Kbd>←</Kbd><Kbd>↑</Kbd><Kbd>→</Kbd><Kbd>↓</Kbd></span> movem,{' '}
                <span className="inline-flex gap-0.5 align-middle"><Kbd>+</Kbd><Kbd>−</Kbd></span> mudam o zoom e <span className="inline-flex align-middle"><Kbd>R</Kbd></span> gira.</span>
              </p>
            </div>
          </div>
        </div>

        <div className="mt-4 flex justify-end gap-2 border-t border-line bg-canvas/60 px-4 py-3 sm:px-5">
          <Button variant="secondary" onClick={onCancel} className="min-h-[44px]">Cancelar</Button>
          <Button disabled={!bitmap} loading={busy} onClick={apply} className="min-h-[44px] min-w-[7.5rem]">
            {busy && (
              <svg aria-hidden="true" viewBox="0 0 24 24" className="h-4 w-4 animate-spin" fill="none">
                <circle cx="12" cy="12" r="9" stroke="currentColor" strokeOpacity=".3" strokeWidth="3" />
                <path d="M21 12a9 9 0 0 0-9-9" stroke="currentColor" strokeWidth="3" strokeLinecap="round" />
              </svg>
            )}
            {busy ? 'Aplicando…' : 'Aplicar'}
          </Button>
        </div>
      </div>
    </div>
  )
}
