import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { adminApi } from '../../api/admin'
import type { AdminOverview as Overview } from '../../api/types'
import { formatCount } from '../../lib/format'
import { buttonClass, focusRing } from '../../lib/ui'
import AdminSkeleton from './AdminSkeleton'
import { ActivityChart, StatusChart, TopNeighborhoods } from './OverviewCharts'

// O cartão inteiro é o alvo de toque (link esticado sobre ele); dt/dd ficam dentro do dl.
function Stat({ label, value, hint, to }: { label: string; value: string; hint: string; to: string }) {
  return (
    <div className="group relative min-h-[44px] rounded-card border border-line bg-surface p-4 shadow-sm transition duration-base hover:-translate-y-0.5 hover:shadow-md sm:p-5">
      <dt className="text-xs font-semibold uppercase tracking-wide text-ink-muted">{label}</dt>
      <dd className="mt-2 text-3xl font-bold tracking-tight text-ink tabular-nums">{value}</dd>
      <dd className="mt-2 text-sm">
        <Link to={to} className={`font-medium text-primary after:absolute after:inset-0 after:rounded-card ${focusRing}`}>
          {hint} <span aria-hidden="true" className="inline-block transition-transform duration-fast group-hover:translate-x-0.5">→</span>
        </Link>
      </dd>
    </div>
  )
}

const reportsText = (open: number, listings: number) =>
  `${formatCount(open)} ${open === 1 ? 'denúncia aberta' : 'denúncias abertas'} em ${formatCount(listings)} ${listings === 1 ? 'anúncio' : 'anúncios'}`
const accountsText = (n: number) => `${formatCount(n)} ${n === 1 ? 'conta sem confirmar o e-mail' : 'contas sem confirmar o e-mail'}`

// Visão geral do painel: pendências com link para a lista filtrada, os indicadores e os gráficos
// (atividade, status dos anúncios e ranking de bairros), em SVG, em `OverviewCharts`.
export default function AdminOverview() {
  const [data, setData] = useState<Overview | null>(null)
  const [error, setError] = useState(false)
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    let cancelled = false
    adminApi.overview()
      .then(d => { if (!cancelled) { setData(d); setError(false) } })
      .catch(() => { if (!cancelled) setError(true) })
    return () => { cancelled = true }
  }, [attempt])

  const retry = useCallback(() => { setError(false); setAttempt(n => n + 1) }, [])

  if (error) {
    return (
      <div className="space-y-3 rounded-card border border-danger/25 bg-danger-light p-4">
        <p className="text-danger">Não foi possível carregar a visão geral.</p>
        <button type="button" onClick={retry} className={buttonClass('secondary')}>
          Tentar de novo
        </button>
      </div>
    )
  }
  if (!data) return <AdminSkeleton rows={8} grid label="Carregando a visão geral" />

  const { open_reports, listings_with_open_reports, unconfirmed_accounts } = data.pending
  const link = `flex min-h-[44px] items-center justify-between gap-3 rounded-card border border-danger/25 bg-danger-light px-4 py-3 font-medium text-danger transition-colors duration-fast hover:border-danger/50 ${focusRing}`
  return (
    <div className="space-y-8">
      <section className="space-y-2" aria-labelledby="ov-pendencias">
        <h3 id="ov-pendencias" className="text-lg font-semibold text-ink">Pendências</h3>
        {open_reports === 0 && unconfirmed_accounts === 0 ? (
          <p className="rounded-card border border-success/25 bg-success-light px-4 py-3 font-medium text-success">Nada pendente por aqui.</p>
        ) : (
          <ul className="space-y-2">
            {open_reports > 0 && (
              <li><Link to="/admin?aba=denuncias" className={link}>{reportsText(open_reports, listings_with_open_reports)}<span aria-hidden="true">→</span></Link></li>
            )}
            {unconfirmed_accounts > 0 && (
              <li><Link to="/admin?aba=usuarios&status=nao_confirmado" className={link}>{accountsText(unconfirmed_accounts)}<span aria-hidden="true">→</span></Link></li>
            )}
          </ul>
        )}
      </section>
      <section className="space-y-2" aria-labelledby="ov-numeros">
        <h3 id="ov-numeros" className="text-lg font-semibold text-ink">Números</h3>
        <dl className="grid grid-cols-2 lg:grid-cols-4 gap-3">
          <Stat label="Usuários" value={formatCount(data.users.total)} hint="Ver usuários" to="/admin?aba=usuarios" />
          <Stat label="Anúncios ativos" value={formatCount(data.listings.by_status.active)} hint="Ver anúncios ativos" to="/admin?aba=anuncios&status=active" />
          <Stat label="E-mails confirmados" value={`${data.users.confirmed_percent.toLocaleString('pt-BR')}%`}
            hint={unconfirmed_accounts > 0 ? 'Ver quem falta confirmar' : 'Ver todas as contas'}
            to={unconfirmed_accounts > 0 ? '/admin?aba=usuarios&status=nao_confirmado' : '/admin?aba=usuarios'} />
          <Stat label="Bairros ativos" value={formatCount(data.neighborhoods_with_active_listings)} hint="Ver bairros" to="/admin?aba=bairros" />
        </dl>
      </section>
      <ActivityChart days={data.activity_30_days} />
      <StatusChart byStatus={data.listings.by_status} />
      <TopNeighborhoods top={data.top_neighborhoods} />
    </div>
  )
}
