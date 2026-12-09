import { canRenew } from '../renew'
import { makeListing } from '../../test/fixtures'

const now = new Date('2026-11-04T12:00:00Z')
const inDays = (d: number) => new Date(now.getTime() + d * 24 * 60 * 60 * 1000).toISOString()

test('expirado sempre pode renovar', () => {
  expect(canRenew(makeListing({ status: 'expired', expires_at: inDays(-5) }), now)).toBe(true)
})

test('ativo pode renovar quando vence em até 3 dias', () => {
  const status = 'active' as const
  expect(canRenew(makeListing({ status, expires_at: inDays(3) }), now)).toBe(true)
  expect(canRenew(makeListing({ status, expires_at: inDays(1) }), now)).toBe(true)
  expect(canRenew(makeListing({ status, expires_at: inDays(-1) }), now)).toBe(true) // já venceu, o job ainda não passou
})

test('pausado nunca pode renovar: renovar o reativaria, e pausado não expira', () => {
  expect(canRenew(makeListing({ status: 'paused', expires_at: inDays(1) }), now)).toBe(false)
  expect(canRenew(makeListing({ status: 'paused', expires_at: inDays(-1) }), now)).toBe(false)
})

test.each(['active'] as const)('%s não pode renovar quando vence em mais de 3 dias', status => {
  expect(canRenew(makeListing({ status, expires_at: inDays(3.01) }), now)).toBe(false)
  expect(canRenew(makeListing({ status, expires_at: inDays(30) }), now)).toBe(false)
})

test('vendido nunca pode renovar', () => {
  expect(canRenew(makeListing({ status: 'sold', expires_at: inDays(1) }), now)).toBe(false)
})
