import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { Me, Tokens } from '../api/types'

interface AuthState {
  user: Me | null
  tokens: Tokens | null
  // Aviso para a tela de login quando a sessão acabou por um motivo que a pessoa precisa saber
  // (conta suspensa). A tela de login mostra uma vez e limpa. Só em memória (fora do persist);
  // logout() não o toca, setSession (login bem-sucedido) o apaga.
  sessionNotice: string | null
  setSession: (tokens: Tokens, user: Me) => void
  setTokens: (tokens: Tokens) => void
  setUser: (user: Me) => void
  logout: () => void
  // Encerra a sessão e deixa o aviso para a tela de login.
  logoutWithNotice: (notice: string) => void
  clearSessionNotice: () => void
}

export const useAuthStore = create<AuthState>()(
  persist(
    set => ({
      user: null,
      tokens: null,
      sessionNotice: null,
      setSession: (tokens, user) => set({ tokens, user, sessionNotice: null }),
      setTokens: tokens => set({ tokens }),
      setUser: user => set({ user }),
      logout: () => set({ tokens: null, user: null }),
      logoutWithNotice: notice => set({ tokens: null, user: null, sessionNotice: notice }),
      clearSessionNotice: () => set({ sessionNotice: null }),
    }),
    {
      name: 'cecap-auth',
      partialize: ({ user, tokens }) => ({ user, tokens }),
      // Só user e tokens voltam do storage: um cecap-auth antigo ainda pode ter sessionNotice.
      merge: (persisted, current) => {
        const { user = null, tokens = null } = (persisted ?? {}) as Partial<AuthState>
        return { ...current, user, tokens }
      },
    },
  ),
)

export const useIsAuthenticated = () => useAuthStore(s => s.tokens !== null)
