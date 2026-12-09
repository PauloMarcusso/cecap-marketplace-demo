import type { ReactNode } from 'react'
import { useDesktop } from '../../lib/useDesktop'
import { surfaceClass } from '../../lib/ui'

export interface AdminColumn<T> {
  key: string
  header: string
  cell: (item: T) => ReactNode
  // Coluna só de ações: o cabeçalho fica visível só para leitor de tela.
  srOnlyHeader?: boolean
  className?: string
}

// Lista do admin: tabela a partir da largura de computador (lg) e cartões no celular. Só um dos
// dois é montado (`useDesktop`), então o conteúdo não se repete na tela nem para o leitor de tela.
// `caption` nomeia a tabela e a lista; `renderCard` desenha um item no celular. Interação (links,
// botões) fica dentro das células e dos cartões, onde o Tab já chega com foco visível.
// `expanded` (opcional) desenha o painel aberto de um item (detalhes, fronteiras): numa linha logo
// abaixo dele na tabela, dentro do cartão no celular. Devolve null quando o item está fechado.
export default function AdminTable<T extends { id: string }>({ caption, columns, rows, renderCard, expanded }: {
  caption: string
  columns: AdminColumn<T>[]
  rows: T[]
  renderCard: (item: T) => ReactNode
  expanded?: (item: T) => ReactNode
}) {
  const desktop = useDesktop()
  if (rows.length === 0) return null
  if (!desktop) {
    return (
      <ul aria-label={caption} className="space-y-3">
        {rows.map(r => (
          <li key={r.id} className={`${surfaceClass} p-4 space-y-2 min-w-0 break-words`}>
            {renderCard(r)}
            {expanded?.(r)}
          </li>
        ))}
      </ul>
    )
  }
  return (
    <div className={`${surfaceClass} overflow-x-auto`}>
      <table className="w-full text-sm text-left">
        <caption className="sr-only">{caption}</caption>
        <thead className="bg-neutral-50 text-xs uppercase tracking-wide text-ink-muted">
          <tr>
            {columns.map(c => (
              <th key={c.key} scope="col" className={`px-4 py-3 font-semibold ${c.className ?? ''}`}>
                {c.srOnlyHeader ? <span className="sr-only">{c.header}</span> : c.header}
              </th>
            ))}
          </tr>
        </thead>
        {/* Um tbody por item: a linha e o painel aberto dele ficam juntos. */}
        {rows.map(r => {
          const panel = expanded?.(r)
          return (
            <tbody key={r.id} className="border-t border-line">
              <tr className="align-top transition-colors duration-fast hover:bg-neutral-50">
                {columns.map(c => <td key={c.key} className={`px-4 py-3 break-words ${c.className ?? ''}`}>{c.cell(r)}</td>)}
              </tr>
              {panel && <tr><td colSpan={columns.length} className="px-4 pb-4">{panel}</td></tr>}
            </tbody>
          )
        })}
      </table>
    </div>
  )
}
