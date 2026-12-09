import type { Listing } from '../api/types'

// Mesmo prazo do e-mail de aviso de expiração (ExpiryWarning no backend).
export const RENEW_WINDOW_MS = 3 * 24 * 60 * 60 * 1000

// Renovar só aparece quando faz diferença: expirado, ou ativo perto de vencer. Pausado
// não: renovar deixa o anúncio ativo (voltaria ao feed) e o pausado não expira; reativar
// já renova se o prazo venceu. A rota aceita qualquer anúncio não vendido; a regra é só da tela.
export function canRenew(l: Listing, now: Date = new Date()): boolean {
  if (l.status === 'expired') return true
  if (l.status !== 'active') return false
  return new Date(l.expires_at).getTime() - now.getTime() <= RENEW_WINDOW_MS
}
