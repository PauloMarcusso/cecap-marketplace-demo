import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import MyHighlights from '../MyHighlights'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeHighlight, makeMe } from '../../test/fixtures'
import type { Highlight } from '../../api/types'
import { useAuthStore } from '../../store/authStore'

function loginAs(publish_refusal?: string) {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ publish_refusal }))
}
beforeEach(() => loginAs())

const list = (items: Highlight[]) => server.use(http.get('*/api/me/highlights', () => HttpResponse.json({ items })))
const show = () => renderAt(<MyHighlights />, { route: '/x', path: '/x' })
const card = (title: string) => screen.getByText(title).closest('li')!

test('mostra cada situação com o selo, o motivo e as ações permitidas', async () => {
  list([
    makeHighlight({ id: 'd', title: 'Rascunho A', status: 'draft' }),
    makeHighlight({ id: 'p', title: 'Aguardando B', status: 'pending' }),
    makeHighlight({ id: 'a', title: 'Aprovado C', status: 'approved', approved_at: '2026-11-25T12:00:00Z', live_from: '2026-12-01T03:00:00Z', live_until: '2026-12-21T03:00:00Z' }),
    makeHighlight({ id: 'r', title: 'Recusado D', status: 'rejected', rejection_reason: 'Link não abre' }),
    makeHighlight({ id: 'e', title: 'Encerrado E', status: 'ended', approved_at: '2026-11-25T12:00:00Z', ended_at: '2026-12-02T12:00:00Z' }),
    makeHighlight({ id: 'x', title: 'Tirado F', status: 'removed', approved_at: '2026-11-25T12:00:00Z' }),
  ])
  show()
  await screen.findByText('Rascunho A')
  const d = card('Rascunho A')
  expect(within(d).getByText('Rascunho')).toBeInTheDocument()
  expect(within(d).getByRole('link', { name: /Editar/ })).toHaveAttribute('href', '/destaques/d/editar')
  expect(within(d).getByRole('button', { name: /Apagar/ })).toBeInTheDocument()

  const p = card('Aguardando B')
  expect(within(p).getByText('Aguardando aprovação')).toBeInTheDocument()
  expect(within(p).getByRole('button', { name: /Apagar/ })).toBeInTheDocument()

  const a = card('Aprovado C')
  expect(within(a).getByText('Aprovado')).toBeInTheDocument()
  expect(within(a).getByRole('button', { name: /Encerrar/ })).toBeInTheDocument()
  expect(within(a).queryByRole('button', { name: /Apagar/ })).not.toBeInTheDocument()

  const r = card('Recusado D')
  expect(within(r).getByText('Recusado')).toBeInTheDocument()
  expect(within(r).getByText(/Motivo da recusa: Link não abre/)).toBeInTheDocument()
  expect(within(r).getByRole('link', { name: /Editar e enviar/ })).toBeInTheDocument()

  const e = card('Encerrado E')
  expect(within(e).getByText('Encerrado', { selector: 'span' })).toBeInTheDocument()
  expect(within(e).queryByRole('link')).not.toBeInTheDocument()
  expect(within(e).queryByRole('button')).not.toBeInTheDocument() // já foi ao ar: não se apaga

  const x = card('Tirado F')
  expect(within(x).getByText('Tirado do ar', { selector: 'span' })).toBeInTheDocument()
  expect(within(x).queryByRole('button')).not.toBeInTheDocument()
})

test('aprovado com nova versão avisa que a aprovada continua no ar e deixa descartar a revisão', async () => {
  const rev = makeHighlight({ id: 'rev', revision_of: 'a', status: 'pending' })
  list([makeHighlight({ id: 'a', title: 'Aprovado C', status: 'approved', approved_at: '2026-11-25T12:00:00Z', revision: rev })])
  let removed = ''
  server.use(http.delete('*/api/me/highlights/rev', () => { removed = 'rev'; return new HttpResponse(null, { status: 204 }) }))
  show()
  const c = (await screen.findByText('Aprovado C')).closest('li')!
  expect(within(c).getByText(/nova versão aguarda aprovação/)).toHaveTextContent('A versão aprovada continua no ar até lá')
  await userEvent.click(within(c).getByRole('button', { name: /Descartar a nova versão/ }))
  await userEvent.click(screen.getByRole('button', { name: 'Descartar' }))
  await screen.findByText('Aprovado C')
  expect(removed).toBe('rev')
})

test('nova versão recusada mostra o motivo', async () => {
  const rev = makeHighlight({ id: 'rev', revision_of: 'a', status: 'rejected', rejection_reason: 'Foto não combina' })
  list([makeHighlight({ id: 'a', title: 'Aprovado C', status: 'approved', approved_at: '2026-11-25T12:00:00Z', revision: rev })])
  show()
  expect(await screen.findByText(/Sua nova versão foi recusada: Foto não combina\. A versão aprovada continua no ar\./)).toBeInTheDocument()
})

test('encerrar pede confirmação e chama a API', async () => {
  list([makeHighlight({ id: 'a', title: 'Aprovado C', status: 'approved', approved_at: '2026-11-25T12:00:00Z' })])
  let ended = false
  server.use(http.post('*/api/me/highlights/a/end', () => { ended = true; return HttpResponse.json(makeHighlight({ id: 'a', status: 'ended' })) }))
  show()
  await userEvent.click(await screen.findByRole('button', { name: /Encerrar "Aprovado C"/ }))
  expect(screen.getByRole('dialog')).toHaveTextContent('definitiva')
  await userEvent.click(screen.getByRole('button', { name: 'Encerrar' }))
  await screen.findByText('Aprovado C')
  expect(ended).toBe(true)
})

test('apagar um que nunca foi ao ar; o 409 do servidor aparece como aviso', async () => {
  list([makeHighlight({ id: 'd', title: 'Rascunho A', status: 'draft' })])
  server.use(http.delete('*/api/me/highlights/d', () => HttpResponse.json({ error: 'Este destaque já foi ao ar; encerre-o em vez de apagar' }, { status: 409 })))
  show()
  await userEvent.click(await screen.findByRole('button', { name: /Apagar "Rascunho A"/ }))
  await userEvent.click(screen.getByRole('button', { name: 'Apagar' }))
  expect(await screen.findByRole('alert')).toHaveTextContent('já foi ao ar')
})

test('lista vazia e quem não pode anunciar vê o motivo, sem o botão Divulgar', async () => {
  loginAs('Confirme seu e-mail para anunciar')
  list([])
  show()
  expect(await screen.findByText('Você ainda não tem destaques.')).toBeInTheDocument()
  expect(screen.getByRole('alert')).toHaveTextContent('Confirme seu e-mail para anunciar')
  expect(screen.queryByRole('link', { name: 'Divulgar no bairro' })).not.toBeInTheDocument()
})

test('quem pode anunciar tem o atalho Divulgar no bairro', async () => {
  list([])
  show()
  expect(await screen.findByRole('link', { name: 'Divulgar no bairro' })).toHaveAttribute('href', '/destaques/novo')
})

test('o aprovado que já está no ar leva à página pública; o que ainda não começou não', async () => {
  list([
    makeHighlight({ id: 'no-ar', title: 'No ar', status: 'approved', approved_at: '2026-10-01T12:00:00Z', live_from: '2026-10-02T03:00:00Z', live_until: '2099-01-01T03:00:00Z' }),
    makeHighlight({ id: 'futuro', title: 'Futuro', status: 'approved', approved_at: '2026-10-01T12:00:00Z', live_from: '2099-01-01T03:00:00Z', live_until: '2099-02-01T03:00:00Z' }),
  ])
  show()
  await screen.findByText('No ar')
  expect(within(card('No ar')).getByRole('link', { name: /página pública/ })).toHaveAttribute('href', '/destaques/no-ar')
  expect(within(card('Futuro')).queryByRole('link', { name: /página pública/ })).not.toBeInTheDocument()
})
