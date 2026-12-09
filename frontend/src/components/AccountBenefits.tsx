import type { ReactNode } from 'react'

// Explica por que o CEP é pedido e o que a conta libera. No celular vira uma linha acima do
// formulário; no desktop, uma coluna ao lado. O texto segue as regras do produto: o bairro vem
// do CEP, o contato obedece à escolha de quem anuncia e nada aqui promete segurança absoluta.
export function AccountIntroLine() {
  return (
    <p className="md:hidden mb-4 rounded-card border border-primary-soft bg-primary-light px-4 py-3 text-sm text-ink">
      Pedimos o CEP para descobrir o seu bairro. Com a conta e o e-mail confirmado, você pode ver contatos (conforme a escolha de quem anuncia), anunciar e filtrar por bairro.
    </p>
  )
}

const CHECK = 'm5 12 5 5L19 7'

export function AccountBenefits() {
  return (
    <aside aria-label="Sobre a conta"
      className="relative hidden self-start overflow-hidden rounded-sheet bg-primary md:sticky md:top-24 p-6 text-sm text-white/85 shadow-md md:block lg:p-8">
      {/* Linhas do Cecap em branco bem leve, só decoração. */}
      <div aria-hidden="true" className="pointer-events-none absolute inset-0 opacity-[0.07] [background-image:repeating-linear-gradient(to_bottom,transparent_0,transparent_11px,white_11px,white_12px)]" />
      <div className="relative space-y-6">
        <div className="space-y-2">
          <h2 className="text-lg font-semibold text-white">Por que pedimos o CEP</h2>
          <p>O seu bairro vem do CEP, não do que você digita. É ele que define o que aparece em Meu bairro e quem pode ver o seu contato.</p>
        </div>
        <div className="space-y-3">
          <h2 className="text-lg font-semibold text-white">O que a conta libera</h2>
          <ul className="space-y-3">
            {[
              'Ver contatos, conforme a escolha de quem anuncia (por padrão, qualquer pessoa com conta e e-mail confirmado; quem anuncia pode limitar ao próprio bairro).',
              'Anunciar, com o perfil completo e o e-mail confirmado.',
              'Filtrar por Meu bairro ou Bairros vizinhos.',
            ].map(item => (
              <li key={item} className="flex gap-3">
                <span aria-hidden="true" className="mt-0.5 grid h-5 w-5 shrink-0 place-items-center rounded-full bg-white/15">
                  <svg viewBox="0 0 24 24" className="h-3 w-3" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round"><path d={CHECK} /></svg>
                </span>
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </aside>
  )
}

// Grade de duas colunas no desktop: o formulário (e o que vem com ele) e a explicação ao lado.
export default function AccountSplit({ children }: { children: ReactNode }) {
  return (
    <>
      <AccountIntroLine />
      <div className="md:grid md:grid-cols-[minmax(0,1fr)_17rem] md:gap-6 lg:grid-cols-[minmax(0,1fr)_21rem] lg:gap-8">
        <div>{children}</div>
        <AccountBenefits />
      </div>
    </>
  )
}
