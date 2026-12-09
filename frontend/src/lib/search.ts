// Regras da busca de anúncios, as mesmas da API: de 2 a 100 caracteres (letras, não unidades
// UTF-16), contados depois de tirar os espaços das pontas. Valem para a Home e para o painel admin.
export const MIN_QUERY = 2
export const MAX_QUERY = 100
export const LONG_QUERY_MESSAGE = `A busca pode ter até ${MAX_QUERY} caracteres`
// Pausa na digitação depois da qual a busca roda sozinha, sem Enter.
export const SEARCH_DELAY_MS = 300
