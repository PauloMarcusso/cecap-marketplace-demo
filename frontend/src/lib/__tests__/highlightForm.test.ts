import { brasiliaToISO, emptyHighlight, isoToBrasilia, toFormValues, toHighlightInput, validateHighlight } from '../highlightForm'
import { makeHighlight } from '../../test/fixtures'

test('datas vão e voltam no relógio de Brasília', () => {
  expect(brasiliaToISO('2026-12-20T20:00')).toBe('2026-12-20T23:00:00.000Z')
  expect(brasiliaToISO('2026-12-20')).toBe('2026-12-20T03:00:00.000Z')
  expect(isoToBrasilia('2026-12-20T23:00:00Z')).toBe('2026-12-20T20:00')
  expect(isoToBrasilia(null)).toBe('')
  expect(toFormValues(makeHighlight()).starts_at).toBe('2026-12-20T20:00')
})

test('o evento pede título, local, início e link https; a divulgação, texto curto e fim', () => {
  expect(Object.keys(validateHighlight(emptyHighlight('event'))).sort()).toEqual(['link_url', 'location', 'starts_at', 'title'])
  expect(Object.keys(validateHighlight(emptyHighlight('promo'))).sort()).toEqual(['ends_at', 'link_url', 'starts_at', 'summary', 'title'])
  const ok = { ...emptyHighlight('event'), title: 'Show', location: 'Clube', starts_at: '2026-12-20T20:00', link_url: 'http://x.com' }
  expect(validateHighlight(ok).link_url).toBe('O link precisa começar com https://')
  expect(validateHighlight({ ...ok, link_url: 'https://x.com', ends_at: '2026-12-20T19:00' }).ends_at).toMatch(/antes do início/)
  expect(validateHighlight({ ...ok, link_url: 'https://x.com' })).toEqual({})
})

test('o corpo só leva os campos do tipo', () => {
  const ev = toHighlightInput({ ...emptyHighlight('event'), title: ' Show ', summary: 'sobra', location: 'Clube', ticket_price: 'R$ 80',
    link_url: 'https://x.com', starts_at: '2026-12-20T20:00', show_from: '2026-12-10' })
  expect(ev).toMatchObject({ kind: 'event', title: 'Show', summary: '', location: 'Clube', ticket_price: 'R$ 80', show_from: '2026-12-10T03:00:00.000Z' })
  const promo = toHighlightInput({ ...emptyHighlight('promo'), title: 'Pizza', summary: '20%', location: 'sobra', link_url: 'https://x.com',
    starts_at: '2026-12-01T00:00', ends_at: '2026-12-07T00:00' })
  expect(promo).toMatchObject({ kind: 'promo', location: '', ticket_price: '', summary: '20%', ends_at: '2026-12-07T03:00:00.000Z' })
  expect(promo.show_from).toBeUndefined()
})
