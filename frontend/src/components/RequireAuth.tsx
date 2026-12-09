import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router-dom'
import { useAuthStore } from '../store/authStore'

export default function RequireAuth({ children, admin = false }: { children: ReactNode; admin?: boolean }) {
  const { tokens, user } = useAuthStore()
  const location = useLocation()
  if (!tokens) return <Navigate to={`/login?next=${encodeURIComponent(location.pathname + location.search + location.hash)}`} replace />
  if (admin && !user?.is_admin) return <Navigate to="/" replace />
  return <>{children}</>
}
