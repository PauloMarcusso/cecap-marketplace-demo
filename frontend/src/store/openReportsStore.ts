import { create } from 'zustand'
import { adminApi } from '../api/admin'

interface OpenReportsState {
  // Denúncias abertas, para o item "Admin" do menu; null enquanto não se sabe (ou se falhou).
  open: number | null
  refresh: () => Promise<void>
}

// Só a resposta do pedido mais recente vale: uma ação na fila pede de novo enquanto o menu,
// montado com a página, pode ainda estar esperando a primeira.
let generation = 0

// Contador de denúncias abertas, dividido entre o menu (Layout) e a aba Denúncias, que pede
// de novo depois de remover ou arquivar. Fica só na memória: não é da conta, é do momento.
export const useOpenReportsStore = create<OpenReportsState>()(set => ({
  open: null,
  refresh: async () => {
    const gen = ++generation
    try {
      const open = await adminApi.openReportCount()
      if (gen === generation) set({ open })
    } catch {
      // Sem o número o menu mostra só "Admin"; o painel continua funcionando.
      if (gen === generation) set({ open: null })
    }
  },
}))
