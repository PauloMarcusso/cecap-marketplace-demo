import { formatCep, formatCount, formatDateTime, formatDateTimeMinutes, formatPrice, formatPublished, closeLabel, categoryText, statusLabel } from '../format'

test.each([[0, '0'], [999, '999'], [1000, '1.000'], [1500000, '1.500.000']])('contagem %i sai como %s', (n, text) => {
  expect(formatCount(n)).toBe(text)
})

test.each([['day', '/dia'], ['week', '/semana'], ['month', '/mês']] as const)('aluguel por %s mostra "%s" depois do preço', (period, suffix) => {
  expect(formatPrice({ category: 'rent', price: 800, period })).toMatch(new RegExp(`^R\\$\\s800,00\\${suffix}$`))
})

test('aluguel sem preço fica vazio; venda não leva período', () => {
  expect(formatPrice({ category: 'rent', price: undefined, period: 'month' })).toBe('')
  expect(formatPrice({ category: 'sale', price: 800 })).toMatch(/^R\$\s800,00$/)
})

test('data e hora saem no horário de Brasília, como os filtros de período do histórico', () => {
  // 02:30 UTC ainda é o dia anterior em Brasília (UTC-3).
  expect(formatDateTime('2026-11-05T02:30:00Z')).toBe('04/11/2026, 23:30:00')
  expect(formatDateTime('2026-11-05T15:30:00Z')).toBe('05/11/2026, 12:30:00')
})

test('data e hora dos destaques saem até os minutos, sem segundos', () => {
  expect(formatDateTimeMinutes('2026-11-05T02:30:45Z')).toBe('04/11/2026, 23:30')
})

describe('formatPublished', () => {
  const now = new Date('2026-11-16T15:00:00Z') // 12:00 em Brasília

  test.each([
    ['2026-11-16T03:00:00Z', 'Publicado hoje'],
    ['2026-11-15T14:00:00Z', 'Publicado ontem'],
    ['2026-11-13T12:00:00Z', 'Publicado há 3 dias'],
    ['2026-10-18T12:00:00Z', 'Publicado há 29 dias'],
    ['2026-10-10T12:00:00Z', 'Publicado há 1 mês'],
    ['2026-10-16T12:00:00Z', 'Publicado há 1 mês'],
    ['2026-10-17T12:00:00Z', 'Publicado há 30 dias'],
    ['2025-12-16T12:00:00Z', 'Publicado há 11 meses'],
    ['2025-12-17T12:00:00Z', 'Publicado há 10 meses'],
    ['2025-11-16T12:00:00Z', 'Publicado em 16/11/2025'],
    ['2025-11-17T12:00:00Z', 'Publicado há 11 meses'],
    ['2026-08-01T12:00:00Z', 'Publicado há 3 meses'],
    ['2025-08-01T12:00:00Z', 'Publicado em 01/08/2025'],
    ['2026-11-17T12:00:00Z', 'Publicado hoje'],
  ])('%s -> %s', (iso, expected) => {
    expect(formatPublished(iso, now)).toBe(expected)
  })

  test('conta dias de calendário em Brasília, não períodos de 24 h', () => {
    // 02:30 UTC de 16/11 ainda é 15/11 à noite em Brasília; "agora" 00:30 de 16/11 em Brasília.
    expect(formatPublished('2026-11-16T02:30:00Z', new Date('2026-11-16T03:30:00Z'))).toBe('Publicado ontem')
  })

  test('mês é de calendário: 31/01 até 28/02 ainda é dias; 15/01 em 15/02 já é 1 mês', () => {
    expect(formatPublished('2026-01-31T12:00:00Z', new Date('2026-02-28T15:00:00Z'))).toBe('Publicado há 28 dias')
    expect(formatPublished('2026-01-15T12:00:00Z', new Date('2026-02-15T15:00:00Z'))).toBe('Publicado há 1 mês')
    expect(formatPublished('2026-01-15T12:00:00Z', new Date('2026-02-14T15:00:00Z'))).toBe('Publicado há 30 dias')
  })

  test('a virada do mês acontece à meia-noite de Brasília, não de UTC', () => {
    // 02:30 UTC de 16/02 ainda é 15/02 em Brasília: faltam horas para 1 mês de 16/01.
    expect(formatPublished('2026-01-16T12:00:00Z', new Date('2026-02-16T02:30:00Z'))).toBe('Publicado há 30 dias')
    expect(formatPublished('2026-01-16T12:00:00Z', new Date('2026-02-16T03:30:00Z'))).toBe('Publicado há 1 mês')
  })
})

test('formatCep põe o hífen e deixa o que não é CEP como está', () => {
  expect(formatCep('07190050')).toBe('07190-050')
  expect(formatCep('07190-050')).toBe('07190-050')
  expect(formatCep('123')).toBe('123')
})

test('imóvel para alugar leva o período; para venda, não', () => {
  expect(formatPrice({ category: 'property', purpose: 'rent', price: 800, period: 'month' })).toMatch(/^R\$\s800,00\/mês$/)
  expect(formatPrice({ category: 'property', purpose: 'sale', price: 250000, period: undefined })).toMatch(/^R\$\s250\.000,00$/)
})

test('o encerramento de imóvel segue a finalidade', () => {
  expect(closeLabel('property', 'sale')).toBe('Vendido')
  expect(closeLabel('property', 'rent')).toBe('Alugado')
  expect(statusLabel('sold', 'property', 'rent')).toBe('Alugado')
  expect(statusLabel('active', 'property', 'rent')).toBe('Ativo')
  expect(closeLabel('sale')).toBe('Vendido')
})

test('categoryText de imóvel traz finalidade e tipo', () => {
  expect(categoryText({ category: 'property', purpose: 'rent', property_type: 'room' })).toBe('Imóveis · Aluguel · Quarto ou kitnet')
  expect(categoryText({ category: 'sale' })).toBe('Venda')
})
