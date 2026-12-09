import { create } from 'zustand'
import { adminApi } from '../api/admin'

interface PendingHighlightsState {
  // Pedidos de destaque aguardando aprovação (a fila do admin); null enquanto não se sabe (ou se falhou).
  pending: number | null
  refresh: () => Promise<void>
}

// Só a resposta do pedido mais recente vale, como no contador de denúncias.
let generation = 0

// Contador da aba Destaques do painel. Usa a própria fila (`adminApi.highlightQueue`); fica só na memória.
export const usePendingHighlightsStore = create<PendingHighlightsState>()(set => ({
  pending: null,
  refresh: async () => {
    const gen = ++generation
    try {
      const items = await adminApi.highlightQueue()
      if (gen === generation) set({ pending: items.length })
    } catch {
      if (gen === generation) set({ pending: null })
    }
  },
}))
