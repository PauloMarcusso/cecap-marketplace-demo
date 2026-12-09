import { apiClient } from './client'
import type { Me, Tokens } from './types'
import { useAuthStore } from '../store/authStore'

export interface RegisterPayload {
  name: string; email: string; password: string; phone: string; whatsapp: string
  cep: string; street: string; number: string; complement: string
  neighborhood: string; city: string; state: string
  // Versão dos textos aceitos (TERMS_VERSION) e a declaração de ter 18 anos ou mais.
  terms_version: string; age_confirmed: boolean
}

export interface ProfilePayload { name: string; phone: string; whatsapp: string; complement: string }

// Troca de CEP: `move_listings` é opcional e só vale se o bairro mudar; ausente ou false, os anúncios ficam no bairro antigo.
export interface ChangeCepPayload {
  cep: string; street: string; number: string; current_password: string; move_listings?: boolean
}

export const authApi = {
  register: (p: RegisterPayload) => apiClient.post<Tokens>('/auth/register', p).then(r => r.data),
  login: (email: string, password: string) =>
    apiClient.post<Tokens>('/auth/login', { email, password }).then(r => r.data),
  confirmEmail: (token: string) => apiClient.post('/auth/confirm-email', { token }).then(() => undefined),
  resendConfirmation: () => apiClient.post('/auth/resend-confirmation').then(() => undefined),
  forgotPassword: (email: string) =>
    apiClient.post<{ message: string }>('/auth/forgot-password', { email }).then(r => r.data.message),
  resetPassword: (token: string, password: string) =>
    apiClient.post('/auth/reset-password', { token, password }).then(() => undefined),
  // Rota pública (sem token): a senha é conferida no corpo. O 401 de senha errada não mexe na sessão,
  // porque o interceptor não renova nem encerra a sessão em /auth/*.
  deleteAccount: (email: string, password: string, confirmation: string) =>
    apiClient.post('/auth/delete-account', { email, password, confirmation }).then(() => undefined),
  // Troca de e-mail em duas etapas: pedir (com a senha) e abrir o link enviado ao e-mail novo.
  confirmEmailChange: (token: string) =>
    apiClient.post('/auth/confirm-email-change', { token }).then(() => undefined),
  me: () => apiClient.get<Me>('/me').then(r => r.data),
  updateProfile: (p: ProfilePayload) => apiClient.patch<Me>('/me', p).then(r => r.data),
  // Devolve o perfil já com o bairro novo (e o prazo da próxima troca).
  changeCep: (p: ChangeCepPayload) => apiClient.post<Me>('/me/cep', p).then(r => r.data),
  // Não troca nada ainda: manda um link ao e-mail novo (24 h).
  requestEmailChange: (newEmail: string, currentPassword: string) =>
    apiClient.post('/me/email', { new_email: newEmail, current_password: currentPassword }).then(() => undefined),
  // Devolve tokens novos: a troca encerra as outras sessões e a atual precisa deles para seguir.
  changePassword: (currentPassword: string, password: string) =>
    apiClient.post<Tokens>('/me/password', { current_password: currentPassword, password }).then(r => r.data),
}

// startSession grava os tokens, busca o perfil e completa a sessão.
export async function startSession(tokens: Tokens): Promise<Me> {
  useAuthStore.getState().setTokens(tokens)
  try {
    const me = await authApi.me()
    useAuthStore.getState().setSession(tokens, me)
    return me
  } catch (err) {
    // Sem perfil não há sessão consistente: não deixe tokens órfãos persistidos.
    useAuthStore.getState().logout()
    throw err
  }
}

// refreshMe recarrega o perfil de quem tem sessão aberta e o grava no store. Devolve o Me
// gravado (ou o que outra gravação pôs no meio tempo, mais novo), ou null sem sessão, em
// falha (renovar o token ou encerrar a sessão é trabalho do interceptor) ou quando `apply`
// diz que o resultado não interessa mais.
export async function refreshMe(apply: () => boolean = () => true): Promise<Me | null> {
  if (!useAuthStore.getState().tokens) return null
  const before = useAuthStore.getState().user
  try {
    const me = await authApi.me()
    if (!apply() || !useAuthStore.getState().tokens) return null
    // Outra gravação trocou o usuário enquanto este GET estava no ar (ex.: o PATCH de Minha
    // conta): ela é mais nova que esta resposta, que não pode desfazê-la.
    const current = useAuthStore.getState().user
    if (current && current !== before) return current
    useAuthStore.getState().setUser(me)
    return me
  } catch {
    return null
  }
}
