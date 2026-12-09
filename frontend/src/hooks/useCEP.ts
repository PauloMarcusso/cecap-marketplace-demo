import { useEffect, useState } from 'react'
import { lookupCEP, type CEPData } from '../api/viacep'

// Consulta o ViaCEP com debounce de 400 ms; ignora respostas de CEPs antigos.
export function useCEP(cep: string) {
  const [data, setData] = useState<CEPData | null>(null)
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    const clean = cep.replace(/\D/g, '')
    if (clean.length !== 8) {
      setData(null)
      setLoading(false)
      return
    }
    let cancelled = false
    setLoading(true)
    const timer = setTimeout(() => {
      lookupCEP(clean)
        .then(d => !cancelled && setData(d))
        .finally(() => !cancelled && setLoading(false))
    }, 400)
    return () => { cancelled = true; clearTimeout(timer) }
  }, [cep])

  return { data, loading }
}
