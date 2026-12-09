// Bloco cinza no lugar do conteúdo que ainda vai chegar. Decorativo: quem envolve os blocos põe
// role="status" e um nome ("Carregando seus anúncios"). Sem pulsar se o usuário pediu menos movimento.
export default function Skeleton({ className = '' }: { className?: string }) {
  return <div aria-hidden="true" className={`rounded-md bg-neutral-200/80 animate-pulse motion-reduce:animate-none ${className}`.trim()} />
}
