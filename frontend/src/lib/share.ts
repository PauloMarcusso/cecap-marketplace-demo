import type { Listing } from '../api/types'
import { formatPrice } from './format'

// Só os campos que entram no texto: o tipo impede passar telefone ou WhatsApp.
export type Shareable = Pick<Listing, 'id' | 'title' | 'category' | 'price' | 'period' | 'purpose'>

// Link público do anúncio: origem do app + /s/:id, a página que a API serve com a prévia
// (foto e preço) para o WhatsApp e leva a pessoa ao detalhe.
export function listingUrl(l: Pick<Listing, 'id'>, origin: string): string {
  return `${origin}/s/${l.id}`
}

// Título e preço (quando houver), sem o link. É o texto do compartilhamento nativo:
// lá o link vai à parte (url) e o aparelho o junta ao texto, então repeti-lo o duplicaria.
export function shareSummary(l: Shareable): string {
  const price = formatPrice(l)
  return price ? `${l.title} - ${price}` : l.title
}
