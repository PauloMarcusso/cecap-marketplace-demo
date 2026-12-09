// Alcance do feed, sempre relativo ao bairro de quem está logado (ver GET /listings?scope=).
export type FeedScope = 'bairro' | 'vizinhos' | 'todos'

export const FEED_SCOPES: { value: FeedScope; label: string }[] = [
  { value: 'bairro', label: 'Meu bairro' },
  { value: 'vizinhos', label: 'Bairros vizinhos' },
  { value: 'todos', label: 'Todos' },
]

export const DEFAULT_SCOPE: FeedScope = 'bairro'
export const FEED_SCOPE_KEY = 'cecap-feed-scope'

const isScope = (v: unknown): v is FeedScope => FEED_SCOPES.some(s => s.value === v)

// A escolha fica no aparelho (navegador), não na conta. O armazenamento pode faltar ou
// recusar (aba anônima, dados bloqueados): aí vale o padrão, sem quebrar a Home.
export function readFeedScope(): FeedScope {
  try {
    const v = localStorage.getItem(FEED_SCOPE_KEY)
    return isScope(v) ? v : DEFAULT_SCOPE
  } catch {
    return DEFAULT_SCOPE
  }
}

export function saveFeedScope(scope: FeedScope): void {
  try {
    localStorage.setItem(FEED_SCOPE_KEY, scope)
  } catch {
    // Sem armazenamento, a escolha vale só enquanto a Home estiver aberta.
  }
}
