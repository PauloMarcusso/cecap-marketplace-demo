import { useEffect, useState } from 'react'

// URL temporária de um arquivo escolhido, para mostrar a foto antes de enviar. Efeito (e não
// useMemo) para sobreviver ao ciclo montar/desmontar/montar do StrictMode. A URL guarda o arquivo
// de que veio: ao trocar de arquivo, a renderização antes do efeito não devolve a URL já revogada.
export function useObjectUrl(file: File | undefined): string | undefined {
  const [made, setMade] = useState<{ file: File; url: string }>()
  useEffect(() => {
    if (!file) return
    const u = URL.createObjectURL(file)
    setMade({ file, url: u })
    return () => URL.revokeObjectURL(u)
  }, [file])
  return file && made?.file === file ? made.url : undefined
}
