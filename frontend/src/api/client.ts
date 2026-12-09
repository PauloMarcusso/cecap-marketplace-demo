import axios, { type InternalAxiosRequestConfig } from 'axios'
import { useAuthStore } from '../store/authStore'
import type { Tokens } from './types'

export const API_BASE = import.meta.env.VITE_API_URL ?? '/api'

export const apiClient = axios.create({ baseURL: API_BASE })

type RetriableConfig = InternalAxiosRequestConfig & { _retry?: boolean }

// Várias requisições podem receber 401 juntas; todas esperam a MESMA renovação.
let refreshing: Promise<Tokens> | null = null

// newerTokens devolve os tokens da sessão se eles não são mais os que este refresh usou: a
// sessão mudou enquanto ele estava no ar (troca de senha nesta aba, ou outra aba que renovou
// ou trocou a senha e gravou no localStorage). Nesse caso valem os da sessão, não o resultado
// do refresh antigo, que a API pode já recusar (a troca de senha encerra os refresh anteriores).
function newerTokens(used: string): Tokens | null {
  const tokens = useAuthStore.getState().tokens
  return tokens && tokens.refresh_token !== used ? tokens : null
}

async function refreshTokens(): Promise<Tokens> {
  const refresh_token = useAuthStore.getState().tokens?.refresh_token
  if (!refresh_token) throw new Error('sem refresh token')
  let data: Tokens
  try {
    ;({ data } = await axios.post<Tokens>(`${API_BASE}/auth/refresh`, { refresh_token }))
  } catch (err) {
    // Antes de tratar a recusa como fim da sessão, relê o armazenamento: outra aba pode ter
    // gravado tokens novos que esta aba ainda não viu.
    await useAuthStore.persist.rehydrate()
    const newer = newerTokens(refresh_token)
    if (newer) return newer
    throw err
  }
  // A pessoa saiu da conta enquanto a renovação estava no ar: não reabre a sessão.
  if (!useAuthStore.getState().tokens) throw new Error('sessão encerrada durante a renovação')
  const newer = newerTokens(refresh_token)
  if (newer) return newer
  useAuthStore.getState().setTokens(data)
  return data
}

// Só 400/401 do /auth/refresh (ou falta de refresh token) provam que a sessão acabou.
// Rede fora ou 5xx são passageiros: a sessão continua e a próxima requisição tenta de novo.
function sessionRejected(err: unknown): boolean {
  if (!axios.isAxiosError(err)) return true
  const status = err.response?.status
  return status === 400 || status === 401
}

// Mensagem de conta suspensa: o 403 que a API manda no refresh e em toda rota autenticada com
// `code: "account_suspended"`. Decide pelo code, nunca pelo texto; undefined para os outros 403.
function suspendedMessage(err: unknown): string | undefined {
  if (!axios.isAxiosError(err) || err.response?.status !== 403) return undefined
  if (err.response.data?.code !== 'account_suspended') return undefined
  const msg = err.response.data?.error
  return typeof msg === 'string' ? msg : 'Conta suspensa.'
}

// Depois de uma renovação que falhou: conta suspensa encerra a sessão com o aviso para a tela de
// login; recusa da sessão encerra sem aviso; o resto (rede, 5xx) mantém a sessão.
function endSessionIfRejected(err: unknown) {
  const suspended = suspendedMessage(err)
  if (suspended) useAuthStore.getState().logoutWithNotice(suspended)
  else if (sessionRejected(err)) useAuthStore.getState().logout()
}

// Lê o `exp` (segundos) do payload do JWT, sem validar assinatura; undefined se não for um JWT legível.
function tokenExpiry(token: string): number | undefined {
  try {
    const payload = token.split('.')[1]
    const b64 = payload.replace(/-/g, '+').replace(/_/g, '/')
    const exp = JSON.parse(atob(b64.padEnd(Math.ceil(b64.length / 4) * 4, '='))).exp
    return typeof exp === 'number' ? exp : undefined
  } catch {
    return undefined
  }
}

const EXPIRY_MARGIN_MS = 30_000

function isExpiring(token: string): boolean {
  const exp = tokenExpiry(token)
  return exp !== undefined && exp * 1000 - Date.now() < EXPIRY_MARGIN_MS
}

// Rotas opcionalmente autenticadas ignoram token expirado em vez de responder 401,
// então renovamos ANTES de enviar para não degradar a resposta (ex.: contato oculto).
apiClient.interceptors.request.use(async config => {
  const { tokens } = useAuthStore.getState()
  let token = tokens?.access_token
  if (token && tokens?.refresh_token && !config.url?.startsWith('/auth/') && isExpiring(token)) {
    try {
      refreshing ??= refreshTokens().finally(() => { refreshing = null })
      token = (await refreshing).access_token
    } catch (err) {
      endSessionIfRejected(err)
      token = undefined
    }
  }
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

apiClient.interceptors.response.use(
  res => res,
  async error => {
    const original = error.config as RetriableConfig | undefined
    const isAuthCall = original?.url?.startsWith('/auth/')
    // Conta suspensa no meio da sessão: encerra aqui, também nas rotas autenticadas sob /auth/
    // (ex.: reenviar confirmação); só o login fica de fora, pois a tela dele mostra a própria recusa.
    const suspended = original?.url?.startsWith('/auth/login') ? undefined : suspendedMessage(error)
    if (suspended) {
      if (useAuthStore.getState().tokens) useAuthStore.getState().logoutWithNotice(suspended)
      return Promise.reject(error)
    }
    if (error.response?.status !== 401 || !original || original._retry || isAuthCall) {
      return Promise.reject(error)
    }
    original._retry = true
    try {
      refreshing ??= refreshTokens().finally(() => { refreshing = null })
      const tokens = await refreshing
      original.headers.Authorization = `Bearer ${tokens.access_token}`
      return apiClient(original)
    } catch (err) {
      endSessionIfRejected(err)
      return Promise.reject(error)
    }
  },
)
