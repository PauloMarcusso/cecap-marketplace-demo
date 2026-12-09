import { useState, type ReactElement } from 'react'
import { Link } from 'react-router-dom'
import type { Category, Listing } from '../api/types'
import { categoryText, formatPrice, formatPublished, neighborhoodLabel } from '../lib/format'
import { cardBody, cardInteractive, cardMedia, cardShell, focusRing } from '../lib/ui'

const svgProps = {
  viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 1.5,
  strokeLinecap: 'round', strokeLinejoin: 'round', 'aria-hidden': true, className: 'w-7 h-7',
} as const

// Um ícone SVG simples por categoria, mostrado na área neutra quando não há foto.
const CATEGORY_ICON: Record<Category, ReactElement> = {
  sale: ( // etiqueta de preço
    <svg {...svgProps}><path d="M3 12V4h8l9 9-8 8-9-9Z" /><circle cx="7.5" cy="8.5" r="1" /></svg>
  ),
  giveaway: ( // presente
    <svg {...svgProps}><rect x="3" y="8" width="18" height="4" /><path d="M5 12v8h14v-8M12 8v12M12 8c-2-4-6-3-5 0 .5 1.5 3 1 5 0Zm0 0c2-4 6-3 5 0-.5 1.5-3 1-5 0Z" /></svg>
  ),
  service: ( // chave inglesa
    <svg {...svgProps}><path d="M14.7 6.3a4 4 0 0 0-5.4 5.1L3 17.7 6.3 21l6.3-6.3a4 4 0 0 0 5.1-5.4l-2.6 2.6-2.4-.6-.6-2.4 2.6-2.6Z" /></svg>
  ),
  rent: ( // chave
    <svg {...svgProps}><circle cx="8" cy="15" r="4" /><path d="m11 12 9-9M16 7l3 3M14 9l2 2" /></svg>
  ),
  property: ( // casa
    <svg {...svgProps}><path d="M3 11 12 4l9 7M5 10v10h14V10M10 20v-6h4v6" /></svg>
  ),
  wanted: ( // lupa
    <svg {...svgProps}><circle cx="11" cy="11" r="6" /><path d="m20 20-4.5-4.5" /></svg>
  ),
}

export default function ListingCard({ listing }: { listing: Listing }) {
  const photo = listing.photos[0]
  // Guarda a URL que falhou: se a foto mudar, o erro deixa de valer sem precisar de efeito.
  const [failedPhoto, setFailedPhoto] = useState<string>()
  const broken = photo !== undefined && failedPhoto === photo
  const price = formatPrice(listing)
  const category = categoryText(listing)
  const neighborhood = neighborhoodLabel(listing)

  return (
    <Link
      to={`/listings/${listing.id}`}
      className={`group block h-full ${cardShell} ${cardInteractive} active:translate-y-0 active:shadow-sm ${focusRing}`}
    >
      <div data-testid="card-media" className={`${cardMedia} relative flex items-center justify-center overflow-hidden text-ink-muted`}>
        {photo && !broken ? (
          <img
            // alt vazio: o título já está no texto do link, e repeti-lo duplicaria o nome acessível.
            src={photo} alt="" loading="lazy" decoding="async" onError={() => setFailedPhoto(photo)}
            className="w-full h-full object-cover transition-transform duration-slow group-hover:scale-[1.03] motion-reduce:group-hover:scale-100"
          />
        ) : broken ? (
          // aria-hidden: o nome acessível do link fica só com o texto do anúncio, como com a foto (alt="").
          <span aria-hidden="true" className="text-sm">Imagem indisponível</span>
        ) : (
          // Sem foto: linhas horizontais discretas (a fachada do Cecap) e o ícone da categoria num
          // círculo, para o card parecer intencional ao lado dos que têm foto.
          <>
            <span aria-hidden="true" className="absolute inset-0 bg-cecap-lines" />
            <span className="relative grid h-14 w-14 place-items-center rounded-full bg-surface text-primary shadow-sm ring-1 ring-line">
              {CATEGORY_ICON[listing.category]}
            </span>
          </>
        )}
      </div>
      <div className={cardBody}>
        <h3 className="text-base font-semibold leading-snug text-ink line-clamp-2 transition-colors duration-fast group-hover:text-primary">{listing.title}</h3>
        {price && <p className="text-lg font-bold tracking-tight text-ink tabular-nums">{price}</p>}
        <p className="text-sm text-ink-muted line-clamp-2">
          {neighborhood ? `${category} · ${neighborhood}` : category}
        </p>
        <p className="pt-1 text-xs text-ink-muted">{formatPublished(listing.created_at)}</p>
      </div>
    </Link>
  )
}
