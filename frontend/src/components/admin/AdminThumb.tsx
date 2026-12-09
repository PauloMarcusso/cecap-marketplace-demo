import { useState } from 'react'

// Miniatura do anúncio nas listas do admin. O título do anúncio sempre aparece ao lado, então a
// foto é decorativa (`alt` vazio). Sem foto, ou com a imagem quebrada, um quadro neutro com o
// texto "Sem foto" (anunciado por leitor de tela).
export default function AdminThumb({ src }: { src?: string }) {
  const box = 'flex-shrink-0 w-16 h-12 rounded-lg bg-canvas overflow-hidden'
  // Guarda qual endereço falhou: se a foto mudar, a nova tem sua chance.
  const [failed, setFailed] = useState<string | null>(null)
  if (!src || failed === src) {
    return (
      <div role="img" aria-label="Anúncio sem foto" className={`${box} flex items-center justify-center text-xs text-ink-muted`}>
        <span aria-hidden="true">Sem foto</span>
      </div>
    )
  }
  return <img src={src} alt="" loading="lazy" onError={() => setFailed(src)} className={`${box} object-cover`} />
}
