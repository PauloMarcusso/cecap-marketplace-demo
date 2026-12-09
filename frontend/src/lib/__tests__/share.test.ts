import { listingUrl, shareSummary } from '../share'
import { makeListing } from '../../test/fixtures'

const origin = 'https://app.exemplo.com.br'

test('o resumo tem título e preço, sem o link', () => {
  const l = makeListing({ id: 'abc', title: 'TV 50"', price: 800, category: 'sale' })
  const text = shareSummary(l)
  expect(text).toContain('TV 50"')
  expect(text).toContain('R$')
  expect(text).toContain('800')
  expect(text).not.toContain('/listings/abc')
})

test('sem preço, o resumo tem só o título', () => {
  const l = makeListing({ id: 'abc', title: 'Aulas', price: undefined, category: 'service' })
  expect(shareSummary(l)).toBe('Aulas')
})

test('desapego diz Grátis', () => {
  const l = makeListing({ id: 'abc', title: 'Sofá', price: undefined, category: 'giveaway' })
  expect(shareSummary(l)).toBe('Sofá - Grátis')
})

test('o resumo nunca contém telefone nem WhatsApp, mesmo com o contato preenchido', () => {
  const l = makeListing({ contact_phone: '11999990000', contact_whatsapp: '11988887777' })
  const text = shareSummary(l)
  expect(text).not.toContain('11999990000')
  expect(text).not.toContain('11988887777')
})

test('o link aponta para a página de prévia /s/:id na origem informada', () => {
  expect(listingUrl({ id: 'x1' }, origin)).toBe('https://app.exemplo.com.br/s/x1')
})

test('aluguel leva o período no preço compartilhado', () => {
  const l = makeListing({ id: 'abc', title: 'Furadeira', price: 30, category: 'rent', period: 'day' })
  expect(shareSummary(l)).toMatch(/^Furadeira - R\$\s*30,00\/dia$/)
})

test('imóvel para alugar leva o período no preço compartilhado', () => {
  const l = makeListing({ id: 'abc', title: 'Casa no Cecap', price: 1800, category: 'property', purpose: 'rent', property_type: 'house', period: 'month' })
  expect(shareSummary(l)).toMatch(/^Casa no Cecap - R\$\s*1\.800,00\/mês$/)
})
