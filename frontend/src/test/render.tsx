import { render } from '@testing-library/react'
import type { ReactElement } from 'react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'

// Renderiza `ui` na rota `path`, começando em `route`. Navegações para outras
// rotas mostram "outra página: <pathname+search>" — útil para afirmar redirecionamentos.
export function renderAt(ui: ReactElement, { route = '/', path = '/' } = {}) {
  return render(
    <MemoryRouter initialEntries={[route]}>
      <Routes>
        <Route path={path} element={ui} />
        <Route path="*" element={<OtherPage />} />
      </Routes>
    </MemoryRouter>,
  )
}

function OtherPage() {
  const loc = useLocation()
  return <div>outra página: {loc.pathname + loc.search}</div>
}
