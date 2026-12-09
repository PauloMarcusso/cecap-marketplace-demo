import { useEffect, useRef, useState } from 'react'
import { listingUrl, shareSummary } from '../lib/share'
import type { Shareable } from '../lib/share'

interface Props {
  listing: Shareable
  // Classe do botão e do link, para combinar com a página onde aparece.
  className: string
}

// Quanto tempo a confirmação "Link copiado" fica na tela.
export const COPIED_MS = 3000

// Um único botão "Compartilhar": no celular usa o compartilhamento do aparelho; sem ele (ou se
// falhar por outro motivo que não o cancelamento), copia o link e anuncia "Link copiado".
export default function ShareButton({ listing, className }: Props) {
  const [message, setMessage] = useState<{ text: string; error: boolean } | null>(null)
  // Um segundo toque com a folha aberta faria o aparelho recusar (InvalidStateError) e cair na cópia.
  const sharing = useRef(false)

  // A confirmação some sozinha; o erro fica até a próxima ação.
  useEffect(() => {
    if (!message || message.error) return
    const t = setTimeout(() => setMessage(null), COPIED_MS)
    return () => clearTimeout(t)
  }, [message])

  const url = listingUrl(listing, window.location.origin)

  const copy = async () => {
    // Limpa antes: copiar de novo muda o texto da região viva e é anunciado outra vez.
    setMessage(null)
    try {
      await navigator.clipboard.writeText(url)
      setMessage({ text: 'Link copiado', error: false })
    } catch {
      setMessage({ text: 'Não foi possível copiar o link.', error: true })
    }
  }

  const share = async () => {
    if (typeof navigator.share !== 'function') return copy()
    if (sharing.current) return
    sharing.current = true
    setMessage(null)
    try {
      await navigator.share({ title: listing.title, text: shareSummary(listing), url })
    } catch (err) {
      // Cancelar não é erro; outra falha cai na cópia do link.
      if (!(err instanceof DOMException && err.name === 'AbortError')) await copy()
    } finally {
      sharing.current = false
    }
  }

  const ok = message && !message.error ? message.text : ''

  return (
    <div className="flex flex-wrap items-center gap-2">
      <button type="button" className={className} onClick={share}>Compartilhar</button>
      {/* A região viva fica sempre na página (leitores de tela só anunciam o que muda dentro dela),
          mas fora do fluxo (sr-only), para não somar espaço entre os botões; o texto visível é outro. */}
      <span aria-live="polite" className="sr-only">{ok}</span>
      {ok && <span aria-hidden="true" className="text-xs text-success">{ok}</span>}
      {message?.error && <p role="alert" className="text-xs text-danger">{message.text}</p>}
    </div>
  )
}
