import { isAxiosError } from 'axios'
import { useEffect, useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { highlightsApi } from '../api/highlights'
import type { HighlightPublic } from '../api/types'
import Badge from '../components/Badge'
import Button from '../components/Button'
import Layout from '../components/Layout'
import PhotoLightbox from '../components/PhotoLightbox'
import Skeleton from '../components/Skeleton'
import { formatDateTimeMinutes, neighborhoodLabel } from '../lib/format'
import { buttonClass, focusRing, surfaceClass } from '../lib/ui'
import { useDocumentTitle } from '../lib/useDocumentTitle'
import NotFoundPage from './NotFoundPage'

// Página pública de um destaque (sem login): "Patrocinado", detalhes do tipo, fotos em qualquer
// formato e o botão para o link de quem pediu. Não aprovado, fora do período ou de conta
// suspensa: a API responde 404 e a página é a de não encontrado.
export default function HighlightPage() {
  const { id } = useParams<{ id: string }>()
  const [hl, setHl] = useState<HighlightPublic | null>(null)
  const [notFound, setNotFound] = useState(false)
  const [loadError, setLoadError] = useState(false)
  const [attempt, setAttempt] = useState(0)
  const [photoIdx, setPhotoIdx] = useState(0)
  const [zoomOpen, setZoomOpen] = useState(false)
  const zoomBtn = useRef<HTMLButtonElement>(null)

  useDocumentTitle(hl?.title ?? (notFound ? 'Página não encontrada' : 'Destaque'))

  useEffect(() => {
    if (!id) return
    let cancelled = false
    setHl(null); setNotFound(false); setLoadError(false); setPhotoIdx(0)
    highlightsApi.publicGet(id)
      .then(d => { if (!cancelled) setHl(d) })
      .catch(err => {
        if (cancelled) return
        if (isAxiosError(err) && err.response?.status === 404) setNotFound(true)
        else setLoadError(true)
      })
    return () => { cancelled = true }
  }, [id, attempt])

  if (notFound) return <NotFoundPage />
  if (loadError) return (
    <Layout width="lista">
      <div role="alert" className={`${surfaceClass} mx-auto max-w-md space-y-3 px-6 py-10 text-center`}>
        <p className="text-lg font-semibold text-ink">Não foi possível carregar o destaque.</p>
        <p className="text-sm text-ink-muted">Confira sua conexão e tente de novo.</p>
        <Button onClick={() => setAttempt(n => n + 1)}>Tentar de novo</Button>
      </div>
    </Layout>
  )
  if (!hl) return (
    <Layout width="lista">
      <div role="status" aria-label="Carregando o destaque" className="space-y-4">
        <Skeleton className="aspect-[4/3] w-full !rounded-card" />
        <Skeleton className="h-9 w-3/4" />
        <Skeleton className="h-20 w-full" />
      </div>
    </Layout>
  )

  // As fotos da página, em qualquer formato; sem elas, a foto de fundo do banner.
  const photos = hl.photos.length > 0 ? hl.photos : hl.banner_photo ? [hl.banner_photo] : []
  const total = photos.length
  const place = neighborhoodLabel(hl)
  const goTo = (i: number) => setPhotoIdx(Math.min(Math.max(i, 0), total - 1))
  const when = hl.kind === 'event'
    ? (hl.ends_at ? `De ${formatDateTimeMinutes(hl.starts_at)} até ${formatDateTimeMinutes(hl.ends_at)}` : formatDateTimeMinutes(hl.starts_at))
    : hl.ends_at ? `Até ${formatDateTimeMinutes(hl.ends_at)}` : ''

  return (
    <Layout width="lista">
      <Link to="/" className={`-ml-2 mb-2 inline-flex min-h-11 items-center gap-1 rounded-control px-2 text-sm font-medium text-ink-muted transition-colors duration-fast hover:bg-neutral-100 hover:text-ink ${focusRing}`}>
        <span aria-hidden="true">←</span>Voltar aos anúncios
      </Link>
      <div className={`space-y-4 lg:grid lg:items-start lg:gap-x-8 lg:space-y-0 ${total > 0 ? 'lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]' : 'lg:max-w-2xl'}`}>
        {total > 0 && (
          <div className="space-y-2">
            <div className="relative aspect-[4/3] overflow-hidden rounded-card border border-line bg-neutral-900 shadow-sm">
              {/* A foto inteira, em qualquer formato; a sobra é a mesma foto desfocada. */}
              <img src={photos[photoIdx]} alt="" aria-hidden="true" decoding="async"
                className="pointer-events-none absolute inset-0 h-full w-full scale-110 object-cover opacity-60 blur-2xl" />
              <img src={photos[photoIdx]} alt={`${hl.title}, foto ${photoIdx + 1} de ${total}`} className="absolute inset-0 h-full w-full object-contain" />
              <button ref={zoomBtn} type="button" aria-label="Ampliar foto" aria-haspopup="dialog" onClick={() => setZoomOpen(true)}
                className={`absolute inset-0 cursor-zoom-in ${focusRing}`} />
            </div>
            {total > 1 && (
              <ul className="flex flex-wrap gap-2" aria-label="Fotos do destaque">
                {photos.map((u, i) => (
                  <li key={u}>
                    <button type="button" aria-label={`Foto ${i + 1}`} aria-current={i === photoIdx} onClick={() => goTo(i)}
                      className={`block h-14 w-14 overflow-hidden rounded-control border ${i === photoIdx ? 'border-primary ring-2 ring-primary' : 'border-line'} ${focusRing}`}>
                      <img src={u} alt="" className="h-full w-full object-cover" />
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
        {zoomOpen && (
          <PhotoLightbox photos={photos} index={photoIdx} title={hl.title} onIndex={setPhotoIdx}
            onClose={() => { setZoomOpen(false); zoomBtn.current?.focus() }} />
        )}
        <article aria-labelledby="destaque-titulo" className={`${surfaceClass} space-y-4 p-5 sm:p-6 lg:p-8`}>
          <div className="flex flex-wrap items-center gap-2">
            <Badge tone="warning">Patrocinado</Badge>
            <Badge tone="primary">{hl.kind === 'event' ? 'Evento' : 'Divulgação'}</Badge>
            {place && <span className="text-sm text-ink-muted">{place}</span>}
          </div>
          <h1 id="destaque-titulo" className="text-2xl font-bold text-ink [overflow-wrap:anywhere] sm:text-3xl">{hl.title}</h1>
          <dl className="space-y-2 text-base text-ink">
            {hl.kind === 'event' && (
              <>
                <Fact label="Quando" value={when} />
                <Fact label="Local" value={hl.location} />
                <Fact label="Ingresso" value={hl.ticket_price} />
              </>
            )}
            {hl.kind === 'promo' && (
              <>
                <Fact label="Descrição" value={hl.summary} />
                <Fact label="Válido" value={when} />
              </>
            )}
          </dl>
          {hl.description && <p className="whitespace-pre-line text-base text-ink [overflow-wrap:anywhere]">{hl.description}</p>}
          {/^https:\/\//i.test(hl.link_url) && (
            <a href={hl.link_url} target="_blank" rel="noopener noreferrer" className={`${buttonClass('primary', 'lg')} w-full sm:w-auto`}>
              {hl.kind === 'event' ? 'Saber mais ou comprar' : 'Abrir o link'}
              <span className="sr-only"> (abre em outra aba)</span>
            </a>
          )}
        </article>
      </div>
    </Layout>
  )
}

function Fact({ label, value }: { label: string; value: string }) {
  if (!value) return null
  return (
    <div>
      <dt className="text-sm font-medium text-ink-muted">{label}</dt>
      <dd className="[overflow-wrap:anywhere]">{value}</dd>
    </div>
  )
}
