import { createContext, useContext, useEffect, useId, type MutableRefObject } from 'react'

// Quem está com alterações não salvas, por formulário. A página (AccountPage) guarda o conjunto
// e consulta antes de trocar de aba; fora dela (ex.: /apagar-conta) o hook não faz nada.
export const UnsavedChangesContext = createContext<MutableRefObject<Set<string>> | null>(null)

// useReportDirty informa se o formulário difere do que está salvo. Ao desmontar (trocar de aba,
// sair da página) ele deixa de contar.
export function useReportDirty(dirty: boolean) {
  const registry = useContext(UnsavedChangesContext)
  const id = useId()
  useEffect(() => {
    if (!registry) return
    const set = registry.current
    if (dirty) set.add(id)
    else set.delete(id)
    return () => { set.delete(id) }
  }, [registry, id, dirty])
}
