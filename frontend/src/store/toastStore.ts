import { create } from 'zustand'

// Avisos passageiros de sucesso ("Dados salvos."). Erros nunca viram toast: ficam junto do
// campo ou da ação que falhou, onde a pessoa pode corrigir.
export interface Toast { id: number; text: string }

/** Quanto tempo um aviso fica na tela. */
export const TOAST_MS = 4000

interface ToastState {
  toasts: Toast[]
  show: (text: string) => void
  dismiss: (id: number) => void
}

let nextId = 1

export const useToastStore = create<ToastState>(set => ({
  toasts: [],
  show: text => {
    const id = nextId++
    // No máximo dois na tela: o mais antigo sai quando chega um terceiro.
    set(s => ({ toasts: [...s.toasts.slice(-1), { id, text }] }))
  },
  dismiss: id => set(s => ({ toasts: s.toasts.filter(t => t.id !== id) })),
}))

/** Mostra um aviso passageiro de sucesso. */
export const toast = (text: string) => useToastStore.getState().show(text)
