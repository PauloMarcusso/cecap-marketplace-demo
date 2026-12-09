import { isAxiosError } from 'axios'
import { useEffect, useRef, useState, type KeyboardEvent, type TouchEvent } from 'react'
import { Link, useParams } from 'react-router-dom'
import { listingsApi } from '../api/listings'
import type { Listing } from '../api/types'
import Button from '../components/Button'
import ContactSection from '../components/ContactSection'
import PhotoLightbox from '../components/PhotoLightbox'
import Layout from '../components/Layout'
import ReportListing from '../components/ReportListing'
import ShareButton from '../components/ShareButton'
import { categoryText, statusLabel, formatPrice, formatPublished, formatMemberSince, neighborhoodLabel } from '../lib/format'
import { buttonClass, focusRing, surfaceClass } from '../lib/ui'
import Badge from '../components/Badge'
import Skeleton from '../components/Skeleton'
import { useDocumentTitle } from '../lib/useDocumentTitle'
import { useIsAuthenticated } from '../store/authStore'

// Deslocamento horizontal mínimo para um toque contar como "deslizar".
const SWIPE_MIN_PX = 40

export default function ListingDetailPage() {
  const { id } = useParams<{ id: string }>()
  const isAuthenticated = useIsAuthenticated()
  const [listing, setListing] = useState<Listing | null>(null)
  const [notFound, setNotFound] = useState(false)
  const [loadError, setLoadError] = useState(false)
  const [photoIdx, setPhotoIdx] = useState(0)
  const [attempt, setAttempt] = useState(0)
  const [zoomOpen, setZoomOpen] = useState(false)
  const zoomBtn = useRef<HTMLButtonElement>(null)
  const touchStart = useRef<{ x: number; y: number } | null>(null)

  useDocumentTitle(listing?.title ?? (notFound ? 'Anúncio não encontrado' : 'Anúncio'))

  useEffect(() => {
    if (!id) return
    let cancelled = false
    setListing(null)
    setNotFound(false)
    setLoadError(false)
    setPhotoIdx(0)
    listingsApi.get(id)
      .then(data => { if (!cancelled) setListing(data) })
      .catch(err => {
        if (cancelled) return
        if (isAxiosError(err) && err.response?.status === 404) setNotFound(true)
        else setLoadError(true)
      })
    return () => { cancelled = true }
  }, [id, isAuthenticated, attempt])

  if (loadError) return (
    <Layout width="lista">
      <div role="alert" className={`${surfaceClass} mx-auto max-w-md px-6 py-10 text-center space-y-3`}>
        <p className="text-lg font-semibold text-ink">Não foi possível carregar o anúncio.</p>
        <p className="text-sm text-ink-muted">Confira sua conexão e tente de novo.</p>
        <Button onClick={() => setAttempt(n => n + 1)}>Tentar de novo</Button>
      </div>
    </Layout>
  )
  if (notFound) return (
    <Layout width="lista">
      <div className={`${surfaceClass} mx-auto max-w-md px-6 py-10 text-center space-y-3`}>
        <p className="text-lg font-semibold text-ink">Anúncio não encontrado.</p>
        <p className="text-sm text-ink-muted">Ele pode ter sido encerrado ou removido por quem anunciou.</p>
        <Link to="/" className={buttonClass('primary')}>Ver outros anúncios</Link>
      </div>
    </Layout>
  )
  if (!listing) return (
    <Layout width="lista">
      <div role="status" aria-label="Carregando o anúncio" data-testid="detail-skeleton"
        className="grid gap-6 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        <Skeleton className="aspect-[4/3] w-full !rounded-card" />
        <div className="space-y-4">
          <Skeleton className="h-6 w-1/3 !rounded-full" />
          <Skeleton className="h-9 w-3/4" />
          <Skeleton className="h-8 w-1/3" />
          <Skeleton className="h-12 w-full !rounded-control" />
          <Skeleton className="h-20 w-full" />
        </div>
      </div>
    </Layout>
  )
  const neighborhood = neighborhoodLabel(listing)
  const total = listing.photos.length
  const goTo = (i: number) => setPhotoIdx(Math.min(Math.max(i, 0), total - 1))

  return (
    <Layout width="lista">
      <Link to="/" className={`-ml-2 mb-2 inline-flex min-h-11 items-center gap-1 rounded-control px-2 text-sm font-medium text-ink-muted transition-colors duration-fast hover:bg-neutral-100 hover:text-ink ${focusRing}`}>
        <span aria-hidden="true">←</span>Voltar aos anúncios
      </Link>
      {/* Como nos classificados mais usados (OLX, Mercado Livre, Marketplace): no desktop, foto e
          descrição na coluna larga e o resumo com o contato numa coluna estreita que acompanha a
          rolagem. A ordem do DOM (foto, resumo, descrição) é a de leitura no celular. */}
      <div className={`space-y-4 lg:grid lg:items-start lg:gap-x-8 lg:gap-y-6 lg:space-y-0 ${total > 0 ? 'lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]' : 'lg:max-w-2xl'}`}>
        {listing.photos.length > 0 && (
          <div
            className="relative aspect-[4/3] bg-neutral-900 overflow-hidden rounded-card border border-line shadow-sm lg:col-start-1 lg:row-start-1"
            {...(total > 1 && {
              role: 'group',
              'aria-roledescription': 'carrossel',
              'aria-label': 'Fotos do anúncio',
              tabIndex: 0,
              onKeyDown: (e: KeyboardEvent<HTMLDivElement>) => {
                if (e.key === 'ArrowLeft') goTo(photoIdx - 1)
                else if (e.key === 'ArrowRight') goTo(photoIdx + 1)
              },
              // Com mais de um dedo (pinça) não há deslizar; touchcancel descarta o gesto.
              onTouchStart: (e: TouchEvent<HTMLDivElement>) => {
                touchStart.current = e.touches.length === 1 ? { x: e.touches[0].clientX, y: e.touches[0].clientY } : null
              },
              onTouchCancel: () => { touchStart.current = null },
              onTouchEnd: (e: TouchEvent<HTMLDivElement>) => {
                if (!touchStart.current) return
                const dx = e.changedTouches[0].clientX - touchStart.current.x
                const dy = e.changedTouches[0].clientY - touchStart.current.y
                touchStart.current = null
                // Rolagem vertical com um pouco de deriva lateral não é deslizar.
                if (Math.abs(dx) >= SWIPE_MIN_PX && Math.abs(dx) > Math.abs(dy)) goTo(photoIdx + (dx < 0 ? 1 : -1))
              },
            })}
          >
            {/* Fundo: a mesma foto desfocada, para a foto em retrato não ficar com faixas vazias dos lados. */}
            <img src={listing.photos[photoIdx]} alt="" aria-hidden="true" decoding="async"
              className="pointer-events-none absolute inset-0 h-full w-full scale-110 object-cover opacity-60 blur-2xl" />
            <img src={listing.photos[photoIdx]} alt={listing.title} fetchPriority="high" className="absolute inset-0 h-full w-full object-contain" />
            <button ref={zoomBtn} type="button" aria-label="Ampliar foto" aria-haspopup="dialog" onClick={() => setZoomOpen(true)}
              className={`absolute inset-0 cursor-zoom-in ${focusRing}`} />
            {total > 1 && (
              <>
                <span role="status" className="absolute top-3 right-3 rounded-full bg-neutral-900/70 px-2.5 py-1 text-xs font-medium text-white backdrop-blur tabular-nums">
                  {photoIdx + 1}/{total}
                </span>
                {[-1, 1].map(step => (
                  <button key={step} type="button" aria-label={step < 0 ? 'Foto anterior' : 'Próxima foto'}
                    aria-disabled={photoIdx + step < 0 || photoIdx + step >= total}
                    onClick={() => goTo(photoIdx + step)}
                    className={`absolute top-1/2 -translate-y-1/2 ${step < 0 ? 'left-3' : 'right-3'} grid w-11 h-11 place-items-center rounded-full bg-surface/90 text-ink shadow-md backdrop-blur transition duration-fast hover:bg-surface aria-disabled:opacity-0 aria-disabled:pointer-events-none ${focusRing}`}>
                    <svg aria-hidden="true" viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="2.25" strokeLinecap="round" strokeLinejoin="round">
                      <path d={step < 0 ? 'm15 18-6-6 6-6' : 'm9 18 6-6-6-6'} />
                    </svg>
                  </button>
                ))}
                <div className="absolute bottom-0 left-0 right-0 flex justify-center">
                  {listing.photos.map((_, i) => (
                    <button key={i} type="button" aria-label={`Foto ${i + 1}`} aria-current={i === photoIdx} onClick={() => setPhotoIdx(i)}
                      className="w-11 h-11 flex items-center justify-center">
                      <span className={`w-2 h-2 rounded-full ${i === photoIdx ? 'bg-white' : 'bg-white/50'}`} />
                    </button>
                  ))}
                </div>
              </>
            )}
          </div>
        )}

        {zoomOpen && (
          <PhotoLightbox photos={listing.photos} index={photoIdx} title={listing.title} onIndex={setPhotoIdx}
            onClose={() => { setZoomOpen(false); zoomBtn.current?.focus() }} />
        )}

        {/* O anúncio: o que é, quanto custa e a descrição, num bloco só, logo abaixo da foto. */}
        <article aria-labelledby="anuncio-titulo"
          className={`${surfaceClass} p-5 sm:p-6 lg:p-8 ${total > 0 ? 'lg:col-start-1 lg:row-start-2' : ''}`}>
          <div className="flex flex-wrap items-center gap-2">
            <Badge tone="primary">{categoryText(listing)}</Badge>
            {listing.status !== 'active' && (
              <Badge>{statusLabel(listing.status, listing.category, listing.purpose)}</Badge>
            )}
            {neighborhood && (
              <span className="inline-flex items-center gap-1 text-sm text-ink-muted">
                <svg aria-hidden="true" viewBox="0 0 24 24" className="h-4 w-4" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M12 21s-7-6.1-7-11.5a7 7 0 0 1 14 0C19 14.9 12 21 12 21Z" /><circle cx="12" cy="9.5" r="2.5" />
                </svg>
                {neighborhood}
              </span>
            )}
          </div>
          {/* Título e preço um embaixo do outro: um preço longo ("R$ 99.999.999,99/semana") não
              espreme o título. */}
          <div className="mt-4 space-y-2">
            <h1 id="anuncio-titulo" className="text-2xl sm:text-3xl font-bold leading-tight text-ink break-words">{listing.title}</h1>
            {formatPrice(listing) && (
              <p className="text-2xl sm:text-3xl font-bold tracking-tight text-primary tabular-nums break-words">{formatPrice(listing)}</p>
            )}
            <p className="text-sm text-ink-muted">{formatPublished(listing.created_at)}</p>
          </div>
          <section aria-labelledby="descricao-titulo" className="mt-6 space-y-3 border-t border-line pt-6">
            <h2 id="descricao-titulo" className="text-xl font-semibold text-ink">Descrição</h2>
            {listing.description
              ? <p className="text-base leading-7 text-ink whitespace-pre-line break-words">{listing.description}</p>
              : <p className="text-base text-ink-muted">Quem anunciou não escreveu uma descrição.</p>}
          </section>
        </article>

        {/* Contato: cartão compacto ao lado da foto no desktop, que acompanha a rolagem (abaixo do
            cabeçalho fixo, h≈4rem); no celular vem depois da descrição, e a barra no rodapé leva a ele.
            Quem vê o telefone é a API. */}
        <div data-testid="detail-side" id="contato"
          className={`${surfaceClass} scroll-mt-24 p-5 sm:p-6 space-y-4 lg:sticky lg:top-20 lg:self-start lg:max-h-[calc(100vh-6rem)] lg:overflow-y-auto ${total > 0 ? 'lg:col-start-2 lg:row-start-1 lg:row-span-3' : ''}`}>
          <div data-testid="contact-block" className="space-y-3">
            <h2 className="text-lg font-semibold text-ink">Fale com quem anuncia</h2>
            <ContactSection
              visibility={listing.contact_visibility}
              hiddenReason={listing.contact_hidden_reason}
              neighborhood={neighborhood}
              phone={listing.contact_phone}
              whatsapp={listing.contact_whatsapp}
              isAuthenticated={isAuthenticated}
              listing={listing}
            />
            <p className="text-xs text-ink-muted">Combine a entrega num lugar movimentado e desconfie de pedido de pagamento adiantado.</p>
          </div>
          {listing.owner && (
            <div data-testid="owner-card" className="border-t border-line pt-3 space-y-1">
              <h2 className="text-sm font-semibold text-ink">Quem anuncia</h2>
              <p className="text-sm text-ink-muted">
                <span className="font-medium text-ink">{listing.owner.first_name}</span>
                {formatMemberSince(listing.owner.member_since) && (
                  <><span aria-hidden="true"> · </span>no Cecap desde {formatMemberSince(listing.owner.member_since)}</>
                )}
                <span aria-hidden="true"> · </span>
                {listing.owner.active_listings} {listing.owner.active_listings === 1 ? 'anúncio ativo' : 'anúncios ativos'}
              </p>
            </div>
          )}
          {listing.status === 'active' && (
            <div className="border-t border-line pt-3">
              <ShareButton listing={listing} className={buttonClass('ghost', 'sm')} />
            </div>
          )}
        </div>

        {/* Só o anúncio ativo pode ser denunciado (os outros a API nem mostra a quem não é dono). */}
        {listing.status === 'active' && (
          <div className={total > 0 ? 'lg:col-start-1 lg:row-start-3' : 'lg:mt-6'}>
            <ReportListing listing={listing} />
          </div>
        )}
      </div>
      {/* No celular, o contato fica depois da descrição; esta barra fixa leva até ele de qualquer ponto. */}
      {/* Só aparece quando leva a uma ação: contato à mostra ou convite para entrar. O espaçador some junto. */}
      {(listing.contact_phone || listing.contact_whatsapp || listing.contact_hidden_reason === 'login_required') && (
        <>
          <div className="h-20 lg:hidden" aria-hidden="true" />
          <div className="fixed inset-x-0 bottom-0 z-30 border-t border-line bg-surface/95 px-4 py-3 backdrop-blur lg:hidden">
            <a href="#contato" className={`${buttonClass('primary')} w-full`}>Falar com quem anuncia</a>
          </div>
        </>
      )}
    </Layout>
  )
}
