import { useSearchParams } from 'react-router-dom'

// Filtro de uma aba guardado na query string: sobrevive ao recarregar e ao voltar do navegador.
// Valor que não está em `valid` (editado à mão, link velho) cai no padrão, sem quebrar a tela.
// O padrão não vai para o endereço, para o link da aba limpa continuar curto.
export function useUrlFilter<T extends string>(param: string, valid: readonly T[], fallback: T): [T, (v: T) => void] {
  const [params, setParams] = useSearchParams()
  const raw = params.get(param)
  const value = valid.find(v => v === raw) ?? fallback
  const set = (v: T) => setParams(prev => {
    const next = new URLSearchParams(prev)
    if (v === fallback) next.delete(param)
    else next.set(param, v)
    return next
  })
  return [value, set]
}
