import { useEffect } from 'react'
import { refreshMe } from '../api/auth'

// O Me fica persistido no navegador e pode estar desatualizado (sessão anterior a um campo novo,
// ou a situação do morador mudou). Com sessão aberta, recarrega o perfil uma vez ao abrir o app.
// Falhas não fazem nada aqui: renovar o token ou encerrar a sessão é trabalho do interceptor.
export function useRefreshMe() {
  useEffect(() => {
    let cancelled = false
    void refreshMe(() => !cancelled)
    return () => { cancelled = true }
  }, [])
}
