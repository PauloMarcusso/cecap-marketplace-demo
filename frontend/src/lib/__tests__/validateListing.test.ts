import { formatPriceInput, sanitizePriceInput, parsePrice, toListingInput, validateListing, type ListingFormValues } from '../validateListing'

const base: ListingFormValues = {
  title: 'Sofá', description: '', price: '350', category: 'sale', period: '', purpose: '', property_type: '',
  contact_phone: '', contact_whatsapp: '11999990000', contact_visibility: 'registered',
}

test('formulário válido não tem erros', () => {
  expect(validateListing(base)).toEqual({})
})

test.each([
  ['venda sem preço', { price: '' }, 'price'],
  ['venda com preço zero', { price: '0' }, 'price'],
  ['título curto', { title: 'ab' }, 'title'],
  ['sem contato', { contact_whatsapp: ' ' }, 'contact'],
] as const)('%s', (_, patch, field) => {
  expect(validateListing({ ...base, ...patch })).toHaveProperty(field)
})

test.each([
  ['sale', '', '100000,00', '100000,01', 'O preço máximo em Venda é R$ 100.000,00.'],
  ['service', '', '100000', '100000,01', 'O preço máximo em Serviço é R$ 100.000,00.'],
  ['wanted', '', '100000', '100000,01', 'O preço máximo em Procuro é R$ 100.000,00.'],
  ['rent', '', '50000', '50000,01', 'O preço máximo em Aluguel é R$ 50.000,00.'],
  ['property', 'sale', '20000000', '20000000,01', 'O preço máximo em Imóveis à venda é R$ 20.000.000,00.'],
  ['property', 'rent', '100000', '100000,01', 'O preço máximo em Imóveis para alugar é R$ 100.000,00.'],
] as const)('teto de %s %s: no teto passa, um centavo acima falha', (category, purpose, ok, over, message) => {
  const v = { ...base, category, purpose, period: 'month', property_type: 'house', price: ok } as ListingFormValues
  expect(validateListing(v)).toEqual({})
  expect(validateListing({ ...v, price: over }).price).toBe(message)
})

test('título recusa palavra de 5 letras ou mais sem vogal', () => {
  const msg = 'Escreva o título com palavras. Ex.: Bicicleta aro 29.'
  expect(validateListing({ ...base, title: 'gjhghjg' }).title).toBe(msg)
  expect(validateListing({ ...base, title: 'Vendo bcdfg' }).title).toBe(msg)
  expect(validateListing({ ...base, title: 'İSTNB' }).title).toBe(msg)
  for (const title of ['PS5 Slim', 'Óculos', 'ÁGUA', 'TV LG 43', 'DVD', 'TV 50"', 'bcdf']) expect(validateListing({ ...base, title })).toEqual({})
})

test('desapego ignora preço; serviço aceita sem preço', () => {
  expect(validateListing({ ...base, category: 'giveaway', price: '' })).toEqual({})
  expect(toListingInput({ ...base, category: 'giveaway' }).price).toBeUndefined()
  expect(validateListing({ ...base, category: 'service', price: '' })).toEqual({})
})

test('toListingInput converte preço e omite contatos vazios', () => {
  expect(toListingInput({ ...base, price: '1234.5' })).toEqual({
    title: 'Sofá', description: '', price: 1234.5, category: 'sale',
    contact_whatsapp: '11999990000', contact_visibility: 'registered',
  })
})

test('título conta caracteres como o backend (code points, não UTF-16)', () => {
  expect(validateListing({ ...base, title: 'a'.repeat(98) + '😀😀' })).not.toHaveProperty('title')
  expect(validateListing({ ...base, title: 'a'.repeat(100) + '😀' })).toHaveProperty('title')
  expect(validateListing({ ...base, title: '😀😀' })).toHaveProperty('title')
})

test.each([
  ['45', 45], ['45,5', 45.5], ['45.5', 45.5], ['45,50', 45.5], [' 45,00 ', 45], ['45,', 45], ['0,99', 0.99],
] as const)('parsePrice aceita vírgula ou ponto: %s', (text, want) => {
  expect(parsePrice(text)).toBe(want)
})

test.each(['abc', '1.000,00', '1.000', '45,123', '1e3', '-5', '4 5', ',5'])('parsePrice recusa %s (inclusive separador de milhar)', text => {
  expect(parsePrice(text)).toBeNaN()
})

test('parsePrice de campo vazio é undefined', () => {
  expect(parsePrice('')).toBeUndefined()
  expect(parsePrice('  ')).toBeUndefined()
})

test.each([
  ['45', '45,00'], ['45,5', '45,50'], ['45.5', '45,50'], ['350', '350,00'], ['0,9', '0,90'], ['', ''], ['abc', 'abc'], ['1.000,00', '1.000,00'],
])('formatPriceInput %s → %s (inválido fica como digitado)', (text, want) => {
  expect(formatPriceInput(text)).toBe(want)
})

test('valor inválido e formato brasileiro na validação', () => {
  expect(validateListing({ ...base, price: 'abc' }).price).toBe('Preço inválido.')
  expect(validateListing({ ...base, category: 'service', price: 'abc' }).price).toBe('Preço inválido.')
  expect(validateListing({ ...base, price: '1.000,00' }).price).toBe('Preço inválido.')
  expect(validateListing({ ...base, price: '' }).price).toBe('Informe o preço da venda.')
  expect(validateListing({ ...base, price: '45,50' })).toEqual({})
})

test('toListingInput manda número, com vírgula ou ponto', () => {
  expect(toListingInput({ ...base, price: '45,00' }).price).toBe(45)
  expect(toListingInput({ ...base, price: '45,50' }).price).toBe(45.5)
  expect(toListingInput({ ...base, price: '45.5' }).price).toBe(45.5)
  expect(toListingInput({ ...base, category: 'service', price: '' }).price).toBeUndefined()
})

test('aluguel exige preço e período', () => {
  const rent = { ...base, category: 'rent' as const, price: '800', period: 'month' as const }
  expect(validateListing(rent)).toEqual({})
  expect(validateListing({ ...rent, price: '' }).price).toBe('Informe o preço do aluguel.')
  expect(validateListing({ ...rent, price: '0' }).price).toBe('Informe o preço do aluguel.')
  expect(validateListing({ ...rent, period: '' }).period).toBe('Escolha o período do aluguel.')
})

test('toListingInput envia o período só no aluguel', () => {
  expect(toListingInput({ ...base, category: 'rent', price: '800', period: 'week' })).toMatchObject({
    category: 'rent', price: 800, period: 'week',
  })
  expect(toListingInput({ ...base, category: 'sale', period: 'week' })).not.toHaveProperty('period')
})

// --- Telefone e WhatsApp do contato: 10 ou 11 dígitos, com 55 do país aceito (12 ou 13) ---

const phoneMessage = 'Informe o telefone com DDD (10 ou 11 dígitos).'

test.each([
  ['fixo com DDD', '1133334444'],
  ['celular com DDD', '11999990000'],
  ['formatado', '(11) 99999-0000'],
  ['com 55 na frente, celular', '+55 11 99999-0000'],
  ['com 55 na frente, fixo', '551133334444'],
])('telefone %s é aceito', (_, phone) => {
  expect(validateListing({ ...base, contact_phone: phone, contact_whatsapp: '' })).toEqual({})
  expect(validateListing({ ...base, contact_phone: '', contact_whatsapp: phone })).toEqual({})
})

test.each([
  ['sem DDD (9 dígitos)', '999990000'],
  ['curto', '1234'],
  ['12 dígitos que não começam com 55', '111199990000'],
  ['14 dígitos', '55119999900001'],
  ['só letras', 'abc'],
  ['com o 0 da operadora (fixo)', '(011) 3333-4444'],
  ['com 55 e o 0 da operadora', '+55 011 98888-7777'],
])('telefone %s é recusado no campo do telefone', (_, phone) => {
  expect(validateListing({ ...base, contact_phone: phone, contact_whatsapp: '' })).toEqual({ contact_phone: phoneMessage })
})

test('WhatsApp inválido é recusado no campo do WhatsApp, e o outro campo segue valendo', () => {
  expect(validateListing({ ...base, contact_phone: '1133334444', contact_whatsapp: '999990000' }))
    .toEqual({ contact_whatsapp: phoneMessage })
  expect(validateListing({ ...base, contact_phone: '999', contact_whatsapp: '11999990000' }))
    .toEqual({ contact_phone: phoneMessage })
})

test('os dois inválidos aparecem juntos; os dois vazios continuam pedindo contato', () => {
  expect(validateListing({ ...base, contact_phone: '1', contact_whatsapp: '2' }))
    .toEqual({ contact_phone: phoneMessage, contact_whatsapp: phoneMessage })
  expect(validateListing({ ...base, contact_phone: ' ', contact_whatsapp: '' })).toEqual({ contact: 'Informe telefone ou WhatsApp.' })
})

describe('imóveis', () => {
  const prop = { ...base, category: 'property' as const, price: '250000', purpose: 'sale' as const, property_type: 'house' as const }

  test('exige finalidade, tipo e preço', () => {
    expect(validateListing(prop)).toEqual({})
    expect(validateListing({ ...prop, purpose: '' }).purpose).toBe('Escolha se o imóvel é para venda ou aluguel.')
    expect(validateListing({ ...prop, property_type: '' }).property_type).toBe('Escolha o tipo do imóvel.')
    expect(validateListing({ ...prop, price: '' }).price).toBe('Informe o preço do imóvel.')
  })

  test('aluguel exige o período; venda não', () => {
    expect(validateListing({ ...prop, purpose: 'rent' }).period).toBe('Escolha o período do aluguel.')
    expect(validateListing({ ...prop, purpose: 'rent', price: '2500', period: 'month' })).toEqual({})
  })

  test('toListingInput envia finalidade, tipo e o período só no aluguel; fora de Imóveis, nada', () => {
    expect(toListingInput({ ...prop, period: 'month' })).toMatchObject({ purpose: 'sale', property_type: 'house' })
    expect(toListingInput({ ...prop, period: 'month' })).not.toHaveProperty('period')
    expect(toListingInput({ ...prop, purpose: 'rent', period: 'month' })).toMatchObject({ purpose: 'rent', period: 'month' })
    const other = toListingInput({ ...prop, category: 'sale' })
    expect(other).not.toHaveProperty('purpose')
    expect(other).not.toHaveProperty('property_type')
  })
})

it.each([
  ['abc', ''],
  ['12 3', '123'],
  ['R$ 1.500,00abc', '1500,00'],
  ['45,5', '45,5'],
  ['45,678', '45,67'],
  ['4,5,6', '4,56'],
  ['-10', '10'],
  ['19.99', '19,99'],
  ['45.5', '45,5'],
  ['1.', '1,'],
  ['1.2.3', '1,23'],
  ['1.500,00', '1500,00'],
  ['1.500', '1500'],
  ['10.000', '10000'],
  ['1.250.000', '1250000'],
  ['1.5', '1,5'],
  ['12.345,67', '12345,67'],
])('sanitizePriceInput %s → %s', (text, want) => {
  expect(sanitizePriceInput(text)).toBe(want)
})
