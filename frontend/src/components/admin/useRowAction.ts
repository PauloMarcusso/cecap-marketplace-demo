import { isAxiosError } from 'axios'
import { useState } from 'react'
import { apiErrorMessage } from '../../lib/apiError'

// O que a ação precisa da lista paginada (usePagedList).
interface ReloadableList<T> {
  reload: () => Promise<void>
  removeWhere: (pred: (item: T) => boolean) => void
}

// Mensagens de uma ação de linha do painel.
export interface RowActionMessages {
  // A API recusou (a mensagem dela tem prioridade) ou a rede falhou.
  failure: string
  // 404: o alvo já não está lá (apagado, ou outro admin já agiu).
  gone: string
  // A ação deu certo, mas a lista não recarregou.
  stale: string
}

// Ação sobre um item da lista do admin (remover o anúncio, arquivar as denúncias): marca o item
// como ocupado, roda a chamada e recarrega a lista, que tira o item. Pode haver várias ao mesmo
// tempo. `onChanged` roda quando a ação mudou algo no servidor (deu certo, ou o alvo já não existia).
export function useRowAction<T extends { id: string }>(list: ReloadableList<T>, onChanged?: () => void) {
  const [busyIds, setBusyIds] = useState<ReadonlySet<string>>(new Set())
  const [error, setError] = useState('')

  const run = async (id: string, call: () => Promise<void>, messages: RowActionMessages) => {
    setError('')
    setBusyIds(prev => new Set(prev).add(id))
    const done = () => setBusyIds(prev => {
      const next = new Set(prev)
      next.delete(id)
      return next
    })
    try {
      await call()
    } catch (err) {
      if (isAxiosError(err) && err.response?.status === 404) {
        // Já não está lá: sai da lista, que é recarregada.
        setError(messages.gone)
        list.removeWhere(i => i.id === id)
        onChanged?.()
        await list.reload().catch(() => undefined)
      } else {
        setError(apiErrorMessage(err, messages.failure))
      }
      done()
      return
    }
    onChanged?.()
    try {
      await list.reload()
    } catch {
      // A ação já foi feita: o item some da lista mesmo sem conseguir recarregar.
      list.removeWhere(i => i.id === id)
      setError(messages.stale)
    } finally {
      done()
    }
  }

  return { busyIds, error, run }
}
