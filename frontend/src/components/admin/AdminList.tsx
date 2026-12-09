import type { ReactNode } from 'react'
import { apiErrorMessage } from '../../lib/apiError'
import { buttonClass } from '../../lib/ui'
import AdminSkeleton from './AdminSkeleton'

// Parte do que `usePagedList` devolve que a moldura precisa.
export interface AdminListState {
  items: unknown[]
  loading: boolean
  error: unknown
  hasMore: boolean
  loadMore: () => void
}

// Moldura de uma lista paginada do admin: erro, estado vazio, itens (`children`), esqueleto de
// carregamento e "Carregar mais", sempre na mesma ordem em todas as abas.
export default function AdminList({ list, empty, loadingLabel, errorFallback, children }: {
  list: AdminListState
  empty: string
  loadingLabel: string
  errorFallback: string
  children: ReactNode
}) {
  return (
    <>
      {list.error != null && <p role="alert" className="rounded-card border border-danger/25 bg-danger-light px-4 py-3 text-sm text-danger">{apiErrorMessage(list.error, errorFallback)}</p>}
      {!list.loading && !list.error && list.items.length === 0 && (
        <p className="rounded-card border border-dashed border-line-strong px-4 py-10 text-center text-ink-muted">{empty}</p>
      )}
      {children}
      {list.loading && <AdminSkeleton label={loadingLabel} />}
      {list.hasMore && !list.loading && (
        <button type="button" onClick={list.loadMore}
          className={`${buttonClass('secondary')} w-full sm:w-auto`}>
          Carregar mais
        </button>
      )}
    </>
  )
}
