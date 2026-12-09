import type { Highlight, Listing, Me } from '../api/types'

export const makeListing = (o: Partial<Listing> = {}): Listing => ({
  id: 'l1', user_id: 'u1', title: 'TV 50"', description: '', price: 800, category: 'sale',
  photos: [], contact_phone: '11999990000', contact_visibility: 'registered', status: 'active',
  expires_at: '2026-09-01T12:00:00Z', created_at: '2026-08-01T12:00:00Z',
  ...o,
})

export const makeMe = (o: Partial<Me> = {}): Me => ({
  id: 'u1', name: 'Ana', email: 'ana@example.com', phone: '11999990000', whatsapp: '',
  is_admin: false, ...o,
})

// JWT de teste: só o payload importa (cabeçalho e assinatura são falsos).
export const makeJwt = (expInSeconds: number): string => {
  const b64url = (o: object) => btoa(JSON.stringify(o)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
  return `${b64url({ alg: 'none' })}.${b64url({ exp: Math.floor(Date.now() / 1000) + expInSeconds })}.assinatura`
}

export const makeHighlight = (o: Partial<Highlight> = {}): Highlight => ({
  id: 'h1', revision_of: null, revision: null, kind: 'event', status: 'draft', title: 'Show do Zeca', summary: '',
  location: 'Clube Recreativo', ticket_price: 'R$ 80', description: '', link_url: 'https://ingressos.example/zeca',
  starts_at: '2026-12-20T23:00:00Z', ends_at: null, show_from: null, neighborhood_id: 'n1',
  neighborhood_name: 'Parque Cecap', neighborhood_kind: 'bairro', banner_photo: null, photos: [],
  rejection_reason: '', approved_at: null, live_from: null, live_until: null, ended_at: null, submitted_at: null,
  created_at: '2026-11-25T12:00:00Z', updated_at: '2026-11-25T12:00:00Z',
  ...o,
})
