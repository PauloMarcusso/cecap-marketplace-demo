import { useEffect } from 'react'

export const SITE_NAME = 'Cecap Marketplace'

// Título da aba: "<Tela> · Cecap Marketplace"; sem tela, só o nome do site.
export function documentTitle(screen?: string | null) {
  return screen ? `${screen} · ${SITE_NAME}` : SITE_NAME
}

export function useDocumentTitle(screen?: string | null) {
  useEffect(() => {
    document.title = documentTitle(screen)
  }, [screen])
}
