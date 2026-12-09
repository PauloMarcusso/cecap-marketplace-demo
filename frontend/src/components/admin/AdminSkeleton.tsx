import Skeleton from '../Skeleton'
import { surfaceClass } from '../../lib/ui'

// Esqueleto das listas e dos detalhes do admin, no lugar de um "Carregando..." solto.
// `role="status"` com nome acessível avisa o leitor de tela; sem animação se o usuário pediu menos movimento.
export default function AdminSkeleton({ rows = 3, label = 'Carregando', grid = false }: {
  rows?: number; label?: string; grid?: boolean
}) {
  return (
    <div role="status" aria-label={label}
      className={grid ? 'grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-3' : 'space-y-3'}>
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className={`${surfaceClass} p-4 space-y-2`}>
          <Skeleton className="h-4 w-2/3" />
          <Skeleton className="h-3 w-1/3" />
        </div>
      ))}
    </div>
  )
}
