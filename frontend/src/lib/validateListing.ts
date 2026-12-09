import type { Category, ContactVisibility, PricePeriod, PropertyType, Purpose } from '../api/types'
import type { ListingInput } from '../api/listings'
import { hasPeriod } from './format'
import { PHONE_MESSAGE, phoneForApi, validPhone } from './phone'

export interface ListingFormValues {
  title: string; description: string; price: string; category: Category
  // Só valem em Imóveis; vazios até a pessoa escolher.
  purpose: Purpose | ''
  property_type: PropertyType | ''
  // Só vale no aluguel (categoria Aluguel ou imóvel para alugar); vazio até a pessoa escolher.
  period: PricePeriod | ''
  contact_phone: string; contact_whatsapp: string; contact_visibility: ContactVisibility
}

export type ListingFormErrors = Partial<Record<'title' | 'price' | 'period' | 'purpose' | 'property_type' | 'contact' | 'contact_phone' | 'contact_whatsapp', string>>

export const TITLE_MAX = 100

// Tetos de preço e textos iguais aos do backend (priceCeiling em listing_service.go). Em
// Imóveis o teto vem da finalidade; sem finalidade vale o de venda, como no backend.
function priceCeiling(category: Category, purpose: Purpose | ''): { limit: number; message: string } | undefined {
  switch (category) {
    case 'sale': return { limit: 100000, message: 'O preço máximo em Venda é R$ 100.000,00.' }
    case 'service': return { limit: 100000, message: 'O preço máximo em Serviço é R$ 100.000,00.' }
    case 'wanted': return { limit: 100000, message: 'O preço máximo em Procuro é R$ 100.000,00.' }
    case 'rent': return { limit: 50000, message: 'O preço máximo em Aluguel é R$ 50.000,00.' }
    case 'property':
      return purpose === 'rent'
        ? { limit: 100000, message: 'O preço máximo em Imóveis para alugar é R$ 100.000,00.' }
        : { limit: 20000000, message: 'O preço máximo em Imóveis à venda é R$ 20.000.000,00.' }
  }
  return undefined
}

// Como hasWordWithoutVowel do backend: palavra (só letras) de 5 ou mais sem vogal, com ou sem acento.
// Vogais nas duas caixas, sem a flag i: igual a titleVowels do backend (sem case folding).
const VOWEL = /[aeiouáàâãäéèêëíìîïóòôõöúùûüAEIOUÁÀÂÃÄÉÈÊËÍÌÎÏÓÒÔÕÖÚÙÛÜ]/
function hasWordWithoutVowel(text: string): boolean {
  return text.split(/[^\p{L}]+/u).some((w) => [...w].length >= 5 && !VOWEL.test(w))
}

// Reais e até dois centavos, com vírgula ou ponto. Sem separador de milhar: "1.000" seria
// ambíguo (mil ou um real), então é recusado em vez de adivinhado.
const PRICE_PATTERN = /^\d+(?:[.,]\d{0,2})?$/

// Lê o preço digitado: undefined se vazio, NaN se não é um valor válido.
export function parsePrice(text: string): number | undefined {
  const t = text.trim()
  if (t === '') return undefined
  return PRICE_PATTERN.test(t) ? Number(t.replace(',', '.')) : NaN
}

// Ao digitar ou colar: fica só com dígitos e uma vírgula, com até 2 casas depois dela.
// O ponto é lido antes de sair. Com vírgula no texto, os pontos são milhar e somem ("R$ 1.500,00abc" →
// "1500,00"). Sem vírgula, se o texto é milhar agrupado ("1.500", "10.000", "1.250.000") os pontos somem
// ("1500"); senão o primeiro ponto vira a vírgula decimal ("19.99" → "19,99", "1." → "1,") e os demais somem.
// Letras, espaços e símbolos são descartados.
export function sanitizePriceInput(text: string): string {
  let d = text.replace(/[^\d.,]/g, '')
  if (!d.includes(',')) {
    if (/^\d{1,3}(\.\d{3})+$/.test(d)) d = d.replace(/\./g, '')
    else {
      const dot = d.indexOf('.')
      if (dot >= 0) d = d.slice(0, dot) + ',' + d.slice(dot + 1)
    }
  }
  const t = d.replace(/[^\d,]/g, '')
  const i = t.indexOf(',')
  if (i < 0) return t
  return t.slice(0, i + 1) + t.slice(i + 1).replace(/,/g, '').slice(0, 2)
}

// Ao sair do campo: "45" → "45,00", "45,5" → "45,50". Vazio ou inválido fica como está,
// para a validação apontar o erro sem apagar o que a pessoa digitou.
export function formatPriceInput(text: string): string {
  const price = parsePrice(text)
  return price === undefined || isNaN(price) ? text : price.toFixed(2).replace('.', ',')
}

// Categorias com preço obrigatório (> 0), com a mensagem de quando falta. O mesmo vale no
// backend (normalizeListing); o formulário usa priceRequired para o rótulo do campo.
const PRICE_REQUIRED: Partial<Record<Category, string>> = {
  sale: 'Informe o preço da venda.',
  rent: 'Informe o preço do aluguel.',
  property: 'Informe o preço do imóvel.',
}

export function priceRequired(category: Category): boolean {
  return category in PRICE_REQUIRED
}


export function validateListing(v: ListingFormValues): ListingFormErrors {
  const errors: ListingFormErrors = {}
  const title = v.title.trim()
  // Conta code points como o utf8.RuneCountInString do backend (emoji vale 1, não 2).
  const titleLength = [...title].length
  if (titleLength < 3 || titleLength > TITLE_MAX) errors.title = 'O título deve ter entre 3 e 100 caracteres.'
  else if (hasWordWithoutVowel(title)) errors.title = 'Escreva o título com palavras. Ex.: Bicicleta aro 29.'

  const price = parsePrice(v.price)
  if (v.category !== 'giveaway' && price !== undefined && isNaN(price)) errors.price = 'Preço inválido.'
  else if (priceRequired(v.category) && !(price !== undefined && price > 0)) errors.price = PRICE_REQUIRED[v.category]
  if (v.category === 'property') {
    if (!v.purpose) errors.purpose = 'Escolha se o imóvel é para venda ou aluguel.'
    if (!v.property_type) errors.property_type = 'Escolha o tipo do imóvel.'
  }
  if (hasPeriod(v) && !v.period) errors.period = 'Escolha o período do aluguel.'

  const ceiling = priceCeiling(v.category, v.purpose)
  if (ceiling && price !== undefined && price > ceiling.limit) errors.price = ceiling.message

  const phone = v.contact_phone.trim()
  const whatsapp = v.contact_whatsapp.trim()
  if (!phone && !whatsapp) errors.contact = 'Informe telefone ou WhatsApp.'
  if (phone && !validPhone(phone)) errors.contact_phone = PHONE_MESSAGE
  if (whatsapp && !validPhone(whatsapp)) errors.contact_whatsapp = PHONE_MESSAGE
  return errors
}

export function toListingInput(v: ListingFormValues): ListingInput {
  const price = v.category === 'giveaway' ? undefined : parsePrice(v.price)
  const input: ListingInput = {
    title: v.title.trim(), description: v.description.trim(), category: v.category,
    contact_visibility: v.contact_visibility,
  }
  if (price !== undefined) input.price = price
  if (v.category === 'property') {
    if (v.purpose) input.purpose = v.purpose
    if (v.property_type) input.property_type = v.property_type
  }
  if (hasPeriod(v) && v.period) input.period = v.period
  // Telefone válido vai só com os dígitos, sem a máscara; um inválido vai como está (a API recusa).
  if (v.contact_phone.trim()) input.contact_phone = phoneForApi(v.contact_phone)
  if (v.contact_whatsapp.trim()) input.contact_whatsapp = phoneForApi(v.contact_whatsapp)
  return input
}
