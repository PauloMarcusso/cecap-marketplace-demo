import { useEffect, useState, type KeyboardEvent, type TouchEvent, useRef } from 'react'
import { Link } from 'react-router-dom'
import { highlightsApi } from '../api/highlights'
import type { HighlightBanner } from '../api/types'
import { formatDateTimeMinutes, neighborhoodLabel } from '../lib/format'
import { focusRing } from '../lib/ui'

// Linha de detalhe do banner, por tipo: evento com data, local e ingresso; divulgação com o resumo e o prazo.
function bannerDetail(b: HighlightBanner): string {
  const parts = b.kind === 'event'
    ? [formatDateTimeMinutes(b.starts_at), b.location, b.ticket_price && `Ingresso ${b.ticket_price}`]
    : [b.summary, b.ends_at ? `Até ${formatDateTimeMinutes(b.ends_at)}` : '']
  return parts.filter(Boolean).join(' · ')
}

const arrowClass = `absolute top-1/2 z-10 -translate-y-1/2 flex h-11 w-11 items-center justify-center rounded-full bg-black/55 text-white transition-colors duration-fast hover:bg-black/75 ${focusRing}`

// Carrossel de destaques da home ("Patrocinado"): banner montado aqui, com a foto de fundo e o texto
// por cima. Sem destaque (ou se a chamada falhar) não renderiza nada e não ocupa espaço. A ordem vem
// sorteada da API a cada carga; não há movimento automático. Setas, pontos, deslizar e teclado.
export default function HighlightCarousel({ userId }: { userId?: string }) {
  // A lista guarda de quem ela é: ao trocar de conta a anterior some na hora, sem esperar a resposta nova.
  const [loaded, setLoaded] = useState<{ userId?: string; list: HighlightBanner[] }>({ list: [] })
  const [idx, setIdx] = useState(0)
  const items = loaded.userId === userId ? loaded.list : []
  const touchStart = useRef<{ x: number; y: number } | null>(null)

  useEffect(() => {
    let cancelled = false
    highlightsApi.carousel()
      .then(list => { if (!cancelled) { setLoaded({ userId, list }); setIdx(0) } })
      .catch(() => { if (!cancelled) setLoaded({ userId, list: [] }) })
    return () => { cancelled = true }
  }, [userId])

  const total = items.length
  if (total === 0) return null
  const goTo = (i: number) => setIdx(((i % total) + total) % total)
  const cur = items[Math.min(idx, total - 1)]
  const place = neighborhoodLabel(cur)

  const onKeyDown = (e: KeyboardEvent<HTMLElement>) => {
    if (e.key === 'ArrowLeft') { e.preventDefault(); goTo(idx - 1) }
    else if (e.key === 'ArrowRight') { e.preventDefault(); goTo(idx + 1) }
  }

  return (
    <section aria-roledescription="carousel" aria-label="Destaques" onKeyDown={onKeyDown}
      onTouchStart={(e: TouchEvent) => {
        touchStart.current = e.touches.length === 1 ? { x: e.touches[0].clientX, y: e.touches[0].clientY } : null
      }}
      onTouchCancel={() => { touchStart.current = null }}
      onTouchEnd={(e: TouchEvent) => {
        const s = touchStart.current
        touchStart.current = null
        if (!s || total < 2) return
        const dx = e.changedTouches[0].clientX - s.x
        const dy = e.changedTouches[0].clientY - s.y
        if (Math.abs(dx) > 40 && Math.abs(dx) > Math.abs(dy)) goTo(dx < 0 ? idx + 1 : idx - 1)
      }}
      className="relative overflow-hidden rounded-sheet border border-line bg-neutral-900 shadow-sm">
      <div role="group" aria-roledescription="slide" aria-label={`${idx + 1} de ${total}`} className="relative h-72">
        {cur.banner_photo && (
          <img src={cur.banner_photo} alt="" className="absolute inset-0 h-full w-full object-cover" />
        )}
        <div aria-hidden="true" className="absolute inset-0 bg-gradient-to-t from-black/90 via-black/45 to-black/10" />
        <div className="absolute inset-x-0 bottom-0 space-y-1.5 px-14 pb-8 pt-4 text-white sm:px-16 sm:pb-9">
          <div className="flex flex-wrap items-center gap-2 text-xs sm:text-sm">
            <span className="rounded-full bg-amber-300 px-2.5 py-0.5 font-semibold text-neutral-900">Patrocinado</span>
            {place && <span className="text-white/90">{place}</span>}
          </div>
          <h2 className="line-clamp-2 text-xl font-bold [overflow-wrap:anywhere] sm:text-3xl">{cur.title}</h2>
          <p className="line-clamp-2 text-sm text-white/95 [overflow-wrap:anywhere] sm:text-base">{bannerDetail(cur)}</p>
          <span aria-hidden="true" className="inline-flex min-h-10 items-center rounded-control bg-white px-4 text-sm font-semibold text-neutral-900">Ver detalhes</span>
        </div>
        {/* O banner todo é o link; o nome acessível traz o título e "Ver detalhes". */}
        <Link to={`/destaques/${cur.id}`} aria-label={`Ver detalhes: ${cur.title}`}
          className={`absolute inset-0 z-[5] ${focusRing}`} />
      </div>
      {total > 1 && (
        <>
          <button type="button" aria-label="Destaque anterior" onClick={() => goTo(idx - 1)} className={`${arrowClass} left-2`}>
            <svg aria-hidden="true" viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round"><path d="m15 6-6 6 6 6" /></svg>
          </button>
          <button type="button" aria-label="Próximo destaque" onClick={() => goTo(idx + 1)} className={`${arrowClass} right-2`}>
            <svg aria-hidden="true" viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round"><path d="m9 6 6 6-6 6" /></svg>
          </button>
          <div className="pointer-events-none absolute inset-x-0 bottom-1 z-10 flex justify-center">
            {items.map((b, i) => (
              <button key={b.id} type="button" aria-label={`Destaque ${i + 1} de ${total}`} aria-current={i === idx ? 'true' : undefined}
                onClick={() => goTo(i)} className={`pointer-events-auto group flex h-6 w-6 items-center justify-center rounded-full ${focusRing}`}>
                <span className={`block h-2 w-2 rounded-full ${i === idx ? 'bg-white' : 'bg-white/50'}`} />
              </button>
            ))}
          </div>
        </>
      )}
    </section>
  )
}
