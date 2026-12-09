import type { AdminOverview, OverviewDay } from '../../api/types'
import { formatCount, neighborhoodLabel } from '../../lib/format'

// Rótulos curtos para valores altos: 12500 vira "12,5 mil". Arredonda antes de escolher a
// unidade, para 999999 virar "1 mi" e não "1000 mil".
function compact(n: number): string {
  const one = (v: number) => String(Math.round(v * 10) / 10).replace('.', ',')
  if (n < 1000) return String(n)
  if (Math.round(n / 100) / 10 < 1000) return `${one(n / 1000)} mil`
  return `${one(n / 1_000_000)} mi`
}

// "YYYY-MM-DD" já é o dia de Brasília: só se reordena o texto, sem passar por Date (fuso local).
const dayLabel = (d: string) => { const [, m, day] = d.split('-'); return `${day}/${m}` }

const W = 320, H = 150, L = 38, R = 8, T = 10, B = 24

function Section({ id, title, children }: { id: string; title: string; children: React.ReactNode }) {
  return (
    <section className="space-y-2" aria-labelledby={id}>
      <h3 id={id} className="text-lg font-semibold text-ink">{title}</h3>
      <div className="bg-surface rounded-card border border-line shadow-sm p-4 sm:p-5 space-y-3">{children}</div>
    </section>
  )
}

function Legend({ dashed, label, total }: { dashed?: boolean; label: string; total: number }) {
  return (
    <li className="flex items-center gap-2 text-sm text-ink">
      <svg width="28" height="10" aria-hidden="true">
        <line x1="1" x2="27" y1="5" y2="5" strokeWidth="2.5" strokeDasharray={dashed ? '5 3' : undefined}
          className={dashed ? 'stroke-chart-users' : 'stroke-chart-listings'} />
        {dashed ? <rect x="10" y="1" width="8" height="8" className="fill-chart-users" />
          : <circle cx="14" cy="5" r="4" className="fill-chart-listings" />}
      </svg>
      <span>{label}: {formatCount(total)} no período</span>
    </li>
  )
}

export function ActivityChart({ days }: { days: OverviewDay[] }) {
  const listings = days.reduce((a, d) => a + d.new_listings, 0)
  const users = days.reduce((a, d) => a + d.new_users, 0)
  return (
    <Section id="ov-atividade" title="Atividade em 30 dias">
      {days.length < 2 ? (
        <p className="text-sm text-ink-muted">Sem dados de atividade ainda.</p>
      ) : (
        <ActivityBody days={days} listings={listings} users={users} />
      )}
    </Section>
  )
}

function ActivityBody({ days, listings, users }: { days: OverviewDay[]; listings: number; users: number }) {
  const max = Math.max(1, ...days.map(d => Math.max(d.new_listings, d.new_users)))
  const x = (i: number) => L + (i * (W - L - R)) / (days.length - 1)
  const y = (v: number) => T + (1 - v / max) * (H - T - B)
  const pts = (f: (d: OverviewDay) => number) => days.map((d, i) => `${x(i).toFixed(1)},${y(f(d)).toFixed(1)}`)
  const first = days[0].date, last = days[days.length - 1].date
  const summary = listings === 0 && users === 0
    ? `Nenhuma atividade de ${dayLabel(first)} a ${dayLabel(last)}.`
    : `De ${dayLabel(first)} a ${dayLabel(last)}: ${formatCount(listings)} anúncios novos e ${formatCount(users)} cadastros. Maior valor em um dia: ${formatCount(max)}.`
  const lines: { f: (d: OverviewDay) => number; dashed: boolean }[] = [
    { f: d => d.new_listings, dashed: false }, { f: d => d.new_users, dashed: true },
  ]
  return (
    <>
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={`Atividade em 30 dias. ${summary}`} className="w-full max-w-xl h-auto">
        <title>Atividade em 30 dias</title>
        <desc>{summary}</desc>
        <line x1={L} x2={W - R} y1={y(0)} y2={y(0)} className="stroke-line-strong" strokeWidth="1" />
        <line x1={L} x2={W - R} y1={y(max)} y2={y(max)} className="stroke-line" strokeWidth="1" />
        <text x={L - 4} y={y(0) + 3} textAnchor="end" fontSize="10" className="fill-ink-muted">0</text>
        <text x={L - 4} y={y(max) + 3} textAnchor="end" fontSize="10" className="fill-ink-muted">{compact(max)}</text>
        <text x={L} y={H - 6} textAnchor="start" fontSize="10" className="fill-ink-muted">{dayLabel(first)}</text>
        <text x={W - R} y={H - 6} textAnchor="end" fontSize="10" className="fill-ink-muted">{dayLabel(last)}</text>
        {lines.map(({ f, dashed }, k) => (
          <g key={k}>
            <polyline points={pts(f).join(' ')} fill="none" strokeWidth="2" strokeDasharray={dashed ? '5 3' : undefined}
              className={dashed ? 'stroke-chart-users' : 'stroke-chart-listings'} />
            {days.map((d, i) => dashed
              ? <rect key={i} x={x(i) - 2} y={y(f(d)) - 2} width="4" height="4" className="fill-chart-users" />
              : <circle key={i} cx={x(i)} cy={y(f(d))} r="2" className="fill-chart-listings" />)}
          </g>
        ))}
      </svg>
      <ul className="space-y-1">
        <Legend label="Anúncios novos (linha contínua, círculos)" total={listings} />
        <Legend dashed label="Cadastros (linha tracejada, quadrados)" total={users} />
      </ul>
      <details className="text-sm">
        <summary className={`cursor-pointer text-primary min-h-[44px] flex items-center`}>Ver os números de cada dia</summary>
        <div className="max-h-64 overflow-y-auto">
          <table className="w-full text-left">
            <thead><tr><th className="py-1 pr-2 font-medium">Dia</th><th className="py-1 pr-2 font-medium">Anúncios novos</th><th className="py-1 font-medium">Cadastros</th></tr></thead>
            <tbody>
              {days.map(d => (
                <tr key={d.date} className="border-t border-line">
                  <td className="py-1 pr-2">{dayLabel(d.date)}</td><td className="py-1 pr-2">{formatCount(d.new_listings)}</td><td className="py-1">{formatCount(d.new_users)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>
    </>
  )
}

const STATUS: { key: 'active' | 'paused' | 'expired' | 'sold'; label: string; fill: string }[] = [
  { key: 'active', label: 'Ativos', fill: 'fill-chart-active' },
  { key: 'paused', label: 'Pausados', fill: 'fill-chart-paused' },
  { key: 'expired', label: 'Expirados', fill: 'fill-chart-expired' },
  { key: 'sold', label: 'Encerrados', fill: 'fill-chart-sold' },
]

export function StatusChart({ byStatus }: { byStatus: AdminOverview['listings']['by_status'] }) {
  const total = STATUS.reduce((a, s) => a + byStatus[s.key], 0)
  // Maiores restos: os inteiros somam exatamente 100; empate de resto fica na ordem de STATUS.
  const floors = STATUS.map(s => Math.floor((byStatus[s.key] * 100) / total))
  const order = STATUS.map((_, i) => i).sort((a, b) =>
    ((byStatus[STATUS[b].key] * 100) % total) - ((byStatus[STATUS[a].key] * 100) % total) || a - b)
  let left = total > 0 ? 100 - floors.reduce((a, n) => a + n, 0) : 0
  for (const i of order) { if (left > 0 && byStatus[STATUS[i].key] > 0) { floors[i]++; left-- } }
  const pct = (i: number) => `${floors[i]}%`
  const summary = STATUS.map((s, i) => `${s.label}: ${formatCount(byStatus[s.key])}${total ? ` (${pct(i)})` : ''}`).join('; ')
  const starts = STATUS.map((_, i) => STATUS.slice(0, i).reduce((a, s) => a + byStatus[s.key], 0))
  return (
    <Section id="ov-status" title="Status dos anúncios">
      {total === 0 ? (
        <p className="text-sm text-ink-muted">Nenhum anúncio ainda.</p>
      ) : (
        <svg viewBox="0 0 300 24" role="img" aria-label={`Status dos anúncios. Total ${formatCount(total)}. ${summary}`} className="w-full h-auto">
          <title>Status dos anúncios</title>
          <desc>{summary}</desc>
          {STATUS.map((s, i) => {
            const w = (byStatus[s.key] / total) * 300
            const x = (starts[i] / total) * 300
            return w > 0 ? <rect key={s.key} x={x} y="0" width={w} height="24" className={`${s.fill} stroke-white`} strokeWidth="1.5" /> : null
          })}
        </svg>
      )}
      <ul className="grid grid-cols-2 gap-2 text-sm text-ink">
        {STATUS.map((s, i) => (
          <li key={s.key} className="flex items-start gap-2">
            <svg width="12" height="12" className="mt-1 shrink-0" aria-hidden="true"><rect width="12" height="12" className={s.fill} /></svg>
            <span>{s.label}: {formatCount(byStatus[s.key])}{total > 0 && ` (${pct(i)})`}</span>
          </li>
        ))}
      </ul>
    </Section>
  )
}

export function TopNeighborhoods({ top }: { top: AdminOverview['top_neighborhoods'] }) {
  const rows = [
    ...top.items.map(n => ({
      key: n.id,
      name: neighborhoodLabel({ neighborhood_name: n.name, neighborhood_kind: n.kind }) ?? n.name,
      place: `${n.city}/${n.state}`, n: n.active_listings,
    })),
    ...(top.others > 0 ? [{ key: 'outros', name: 'Outros', place: '', n: top.others }] : []),
  ]
  const max = Math.max(1, ...rows.map(r => r.n))
  return (
    <Section id="ov-bairros" title="Bairros com mais anúncios">
      {rows.length === 0 ? (
        <p className="text-sm text-ink-muted">Nenhum anúncio ativo em bairros ainda.</p>
      ) : (
        <ol className="space-y-2">
          {rows.map(r => (
            <li key={r.key} className="text-sm">
              <div className="flex justify-between gap-2 text-ink">
                <span className="min-w-0 break-words">{r.name}{r.place && <span className="text-ink-muted"> · {r.place}</span>}</span>
                <span className="font-semibold shrink-0">{formatCount(r.n)} {r.n === 1 ? 'anúncio ativo' : 'anúncios ativos'}</span>
              </div>
              <div className="h-2 mt-1 rounded bg-primary-light" aria-hidden="true">
                <div className="h-2 rounded bg-chart-listings" style={{ width: `${(r.n / max) * 100}%` }} />
              </div>
            </li>
          ))}
        </ol>
      )}
    </Section>
  )
}
