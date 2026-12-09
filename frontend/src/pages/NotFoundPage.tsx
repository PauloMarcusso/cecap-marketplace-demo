import { Link } from 'react-router-dom'
import Layout from '../components/Layout'
import { buttonClass } from '../lib/ui'

export default function NotFoundPage() {
  return (
    <Layout width="formulario">
      <div className="py-12 text-center sm:py-20">
        {/* As linhas do Cecap atrás do número, como na área sem foto dos cards. */}
        <div aria-hidden="true" className="relative mx-auto mb-8 grid h-32 w-48 place-items-center overflow-hidden rounded-sheet border border-line bg-cecap-lines">
          <span className="rounded-card bg-surface px-4 py-1 text-4xl font-bold tracking-tight text-primary shadow-sm ring-1 ring-line">404</span>
        </div>
        <h1 className="text-3xl font-bold text-ink">Página não encontrada</h1>
        <p className="mx-auto mt-3 max-w-sm text-base text-ink-muted">O endereço não existe ou o anúncio saiu do ar.</p>
        <Link to="/" className={`${buttonClass('primary', 'lg')} mt-8`}>Ver os anúncios</Link>
      </div>
    </Layout>
  )
}
