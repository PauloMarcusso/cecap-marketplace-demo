import { useEffect, useRef, useState, type ReactNode } from 'react'
import Layout from './Layout'
import { TERMS_DATE_LABEL } from '../lib/terms'
import { useDesktop } from '../lib/useDesktop'
import { focusRing } from '../lib/ui'

// Âncora de uma seção a partir do título ("4. Visibilidade do contato" → "4-visibilidade-do-contato").
function slug(title: string): string {
  return title.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')
}

interface TocItem { id: string; title: string }

// Índice das seções: lido dos h2 do texto depois de montar, para as páginas não repetirem a lista.
function Toc({ items }: { items: TocItem[] }) {
  const link = `block rounded-control px-3 py-1.5 text-sm text-ink-muted transition-colors duration-fast hover:bg-neutral-100 hover:text-ink ${focusRing}`
  return (
    <ol className="space-y-0.5">
      {items.map(i => <li key={i.id}><a href={`#${i.id}`} className={link}>{i.title}</a></li>)}
    </ol>
  )
}

// Moldura das páginas públicas de texto legal (Privacidade e Termos): título, data da última
// atualização do texto (cada página passa a sua em `updatedLabel`; o padrão é a data da versão aceita
// no cadastro), índice das seções e o texto numa coluna de
// leitura. No desktop o índice fica ao lado e acompanha a rolagem; no celular, recolhido no topo.
export default function LegalPage({ title, updatedLabel = TERMS_DATE_LABEL, children }: { title: string; updatedLabel?: string; children: ReactNode }) {
  const desktop = useDesktop()
  const article = useRef<HTMLElement>(null)
  const [toc, setToc] = useState<TocItem[]>([])
  useEffect(() => {
    const heads = article.current?.querySelectorAll<HTMLHeadingElement>('h2[id]') ?? []
    setToc([...heads].map(h => ({ id: h.id, title: h.textContent ?? '' })))
  }, [])

  return (
    <Layout width="lista">
      <div className="lg:grid lg:grid-cols-[15rem_minmax(0,44rem)] lg:justify-center lg:gap-12">
        {toc.length > 0 && (desktop ? (
          <nav aria-label="Nesta página" className="sticky top-24 self-start">
            <p className="mb-2 px-3 text-xs font-semibold uppercase tracking-wide text-ink-muted">Nesta página</p>
            <Toc items={toc} />
          </nav>
        ) : (
          <details className="mb-6 rounded-card border border-line bg-surface shadow-sm">
            <summary className={`cursor-pointer list-none rounded-card px-4 py-3 text-sm font-medium text-ink ${focusRing}`}>
              Nesta página <span aria-hidden="true" className="text-ink-muted">▾</span>
            </summary>
            <nav aria-label="Nesta página" className="border-t border-line p-2"><Toc items={toc} /></nav>
          </details>
        ))}
        <article ref={article} className="min-w-0 space-y-4 text-base leading-7 text-ink">
          <header className="mb-8 space-y-3 border-b border-line pb-6">
            <h1 className="text-3xl font-bold text-ink sm:text-4xl">{title}</h1>
            <p className="inline-flex rounded-full bg-neutral-100 px-3 py-1 text-sm text-ink-muted ring-1 ring-inset ring-line">
              Última atualização: {updatedLabel}
            </p>
          </header>
          {children}
        </article>
      </div>
    </Layout>
  )
}

export function LegalSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-3 pt-6">
      <h2 id={slug(title)} className="scroll-mt-24 text-xl font-semibold text-ink">{title}</h2>
      {children}
    </section>
  )
}

export const legalList = 'list-disc pl-5 space-y-2 marker:text-ink-muted'
export const legalLink = 'text-primary underline underline-offset-2 decoration-primary/40 hover:decoration-primary'
