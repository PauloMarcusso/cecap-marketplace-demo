import { fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import AdminHistory from '../AdminHistory'
import { server } from '../../../test/server'
import type { AdminAction } from '../../../api/types'

const makeAction = (o: Partial<AdminAction> = {}): AdminAction => ({
  id: 'r1', admin_id: 'adm1', admin_name: 'Bia Admin', admin_email: 'bia@example.com',
  action: 'remove_listing', target_type: 'listing', target_id: 'l1', reason: 'Golpe do Pix',
  target_label: 'iPhone barato', created_at: '2026-11-05T15:30:00Z', ...o,
})

// Guarda a query de cada chamada e responde com `respond`.
function serve(respond: (params: URLSearchParams) => Response | Promise<Response>) {
  const calls: URLSearchParams[] = []
  server.use(http.get('*/api/admin/actions', ({ request }) => {
    const params = new URL(request.url).searchParams
    calls.push(params)
    return respond(params)
  }))
  return calls
}
const page = (items: AdminAction[], has_more = false) => HttpResponse.json({ items, has_more, page_size: 20 })

test('lista os registros com admin, ação, motivo, alvo e data, sem apagar nem editar', async () => {
  serve(() => page([
    makeAction(),
    makeAction({ id: 'r2', admin_id: null, admin_name: null, admin_email: null, target_label: 'Sofá', reason: 'Proibido' }),
  ]))
  render(<AdminHistory />)

  const first = (await screen.findByText('iPhone barato')).closest<HTMLElement>('tr, li')!
  expect(within(first).getByText('Remover anúncio')).toBeInTheDocument()
  expect(within(first).getByText('Golpe do Pix')).toBeInTheDocument()
  expect(within(first).getByRole('button', { name: 'Bia Admin' })).toBeInTheDocument()
  expect(within(first).getByText(/bia@example\.com/)).toBeInTheDocument()
  expect(within(first).getByText('05/11/2026, 12:30:00')).toBeInTheDocument()

  const second = screen.getByText('Sofá').closest<HTMLElement>('tr, li')!
  expect(within(second).getByText('Admin apagado')).toBeInTheDocument()
  expect(within(second).queryByRole('button')).not.toBeInTheDocument()

  expect(screen.queryByRole('button', { name: /apagar|editar|excluir/i })).not.toBeInTheDocument()
})

test('arquivar denúncias aparece com rótulo em português e a nota como motivo', async () => {
  serve(() => page([makeAction({ action: 'archive_reports', reason: 'Anúncio legítimo' })]))
  render(<AdminHistory />)

  const item = (await screen.findByText('iPhone barato')).closest<HTMLElement>('tr, li')!
  expect(within(item).getByText('Arquivar denúncias')).toBeInTheDocument()
  expect(within(item).getByText('Anúncio legítimo')).toBeInTheDocument()
})

test.each([
  ['suspend_user', 'Suspender conta'],
  ['reactivate_user', 'Reativar conta'],
  ['promote_user', 'Promover a admin'],
  ['demote_user', 'Rebaixar admin'],
  ['resend_confirmation', 'Reenviar confirmação'],
  ['resend_confirmation_failed', 'Reenvio da confirmação falhou'],
  ['change_user_neighborhood', 'Corrigiu o bairro de uma conta'],
] as const)('ação de conta %s aparece como "%s"', async (action, label) => {
  serve(() => page([makeAction({ action, target_type: 'user', target_id: 'u2', target_label: 'Bruno', reason: 'Spam' })]))
  render(<AdminHistory />)

  const item = (await screen.findByText('Bruno')).closest<HTMLElement>('tr, li')!
  expect(within(item).getByText(label)).toBeInTheDocument()
})

test('o filtro de ação oferece arquivar denúncias e as ações de conta', async () => {
  const calls = serve(() => page([makeAction()]))
  render(<AdminHistory />)
  await screen.findByText('iPhone barato')

  expect(within(screen.getByLabelText('Ação')).getAllByRole('option').map(o => o.textContent))
    .toEqual(['Todas', 'Remover anúncio', 'Arquivar denúncias', 'Suspender conta', 'Reativar conta',
      'Promover a admin', 'Rebaixar admin', 'Reenviar confirmação', 'Reenvio da confirmação falhou', 'Corrigiu o bairro de uma conta',
      'Adicionou fronteira', 'Removeu fronteira', 'Juntou bairros', 'Aprovou destaque', 'Recusou destaque',
      'Tirou destaque do ar', 'Mudou o aviso de preço dos destaques'])
  await userEvent.selectOptions(screen.getByLabelText('Ação'), 'Arquivar denúncias')
  await vi.waitFor(() => expect(calls.at(-1)?.get('action')).toBe('archive_reports'))
  await userEvent.selectOptions(screen.getByLabelText('Ação'), 'Suspender conta')
  await vi.waitFor(() => expect(calls.at(-1)?.get('action')).toBe('suspend_user'))
  await userEvent.selectOptions(screen.getByLabelText('Ação'), 'Corrigiu o bairro de uma conta')
  await vi.waitFor(() => expect(calls.at(-1)?.get('action')).toBe('change_user_neighborhood'))
})

test('filtro por ação manda o parâmetro action', async () => {
  const calls = serve(() => page([makeAction()]))
  render(<AdminHistory />)
  await screen.findByText('iPhone barato')

  await userEvent.selectOptions(screen.getByLabelText('Ação'), 'remove_listing')

  await vi.waitFor(() => expect(calls.at(-1)?.get('action')).toBe('remove_listing'))
  expect(calls[0].get('action')).toBeNull()
})

test('filtro por período manda from e to', async () => {
  const calls = serve(() => page([makeAction()]))
  render(<AdminHistory />)
  await screen.findByText('iPhone barato')

  fireEvent.change(screen.getByLabelText('De'), { target: { value: '2026-11-01' } })
  fireEvent.change(screen.getByLabelText('Até'), { target: { value: '2026-11-07' } })

  // As duas requisições saem quase juntas e podem chegar fora de ordem: basta uma ter os dois.
  await vi.waitFor(() =>
    expect(calls.some(c => c.get('from') === '2026-11-01' && c.get('to') === '2026-11-07')).toBe(true))
  expect(await screen.findByText('iPhone barato')).toBeInTheDocument()
})

test('período invertido mostra a recusa da API junto do campo', async () => {
  serve(params => params.get('to')
    ? HttpResponse.json({ error: 'A data final vem antes da inicial', field: 'to' }, { status: 400 })
    : page([makeAction()]))
  render(<AdminHistory />)
  await screen.findByText('iPhone barato')

  fireEvent.change(screen.getByLabelText('Até'), { target: { value: '2026-10-01' } })

  expect(await screen.findByText('A data final vem antes da inicial')).toBeInTheDocument()
  expect(screen.getByLabelText('Até')).toHaveAttribute('aria-invalid', 'true')
  expect(screen.queryByText('iPhone barato')).not.toBeInTheDocument()
})

test('clicar no admin filtra por ele, e o filtro sai pelo chip', async () => {
  const calls = serve(() => page([makeAction()]))
  render(<AdminHistory />)
  await screen.findByText('iPhone barato')

  await userEvent.click(screen.getByRole('button', { name: 'Bia Admin' }))
  await vi.waitFor(() => expect(calls.at(-1)?.get('admin_id')).toBe('adm1'))
  expect(screen.getByText('Admin: Bia Admin')).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Tirar o filtro Admin: Bia Admin' }))
  await vi.waitFor(() => expect(calls.at(-1)?.get('admin_id')).toBeNull())
  expect(screen.queryByText('Admin: Bia Admin')).not.toBeInTheDocument()
})

test('Carregar mais pede a página seguinte', async () => {
  const calls = serve(params => params.get('page') === '2'
    ? page([makeAction({ id: 'r9', target_label: 'Bicicleta' })])
    : page([makeAction()], true))
  render(<AdminHistory />)
  await screen.findByText('iPhone barato')

  await userEvent.click(screen.getByRole('button', { name: 'Carregar mais' }))

  expect(await screen.findByText('Bicicleta')).toBeInTheDocument()
  expect(screen.getByText('iPhone barato')).toBeInTheDocument()
  expect(calls.at(-1)?.get('page')).toBe('2')
  expect(screen.queryByRole('button', { name: 'Carregar mais' })).not.toBeInTheDocument()
})

test('sem registros, diz que o histórico está vazio', async () => {
  serve(() => page([]))
  render(<AdminHistory />)
  expect(await screen.findByText('Nenhum registro encontrado.')).toBeInTheDocument()
})

test('admin sem nome aparece pelo e-mail, sem repetir o e-mail, e filtra por ele', async () => {
  const calls = serve(() => page([makeAction({ admin_id: 'adm2', admin_name: null, admin_email: 'sem.nome@example.com' })]))
  render(<AdminHistory />)

  const item = (await screen.findByText('iPhone barato')).closest<HTMLElement>('tr, li')!
  await userEvent.click(within(item).getByRole('button', { name: 'sem.nome@example.com' }))
  expect(item).not.toHaveTextContent('(sem.nome@example.com)')
  await vi.waitFor(() => expect(calls.at(-1)?.get('admin_id')).toBe('adm2'))
  expect(screen.getByText('Admin: sem.nome@example.com')).toBeInTheDocument()
})

test('admin sem nome nem e-mail aparece como "Admin sem nome", no botão e no chip', async () => {
  const calls = serve(() => page([makeAction({ admin_id: 'adm3', admin_name: null, admin_email: null })]))
  render(<AdminHistory />)

  const item = (await screen.findByText('iPhone barato')).closest<HTMLElement>('tr, li')!
  await userEvent.click(within(item).getByRole('button', { name: 'Admin sem nome' }))
  await vi.waitFor(() => expect(calls.at(-1)?.get('admin_id')).toBe('adm3'))
  expect(screen.getByText('Admin: Admin sem nome')).toBeInTheDocument()
})

describe('layout e acessibilidade', () => {
  afterEach(() => { Reflect.deleteProperty(window, 'matchMedia') })
  const mobile = () => {
    window.matchMedia = vi.fn().mockImplementation((query: string) => ({
      matches: false, media: query, addEventListener: vi.fn(), removeEventListener: vi.fn(),
    })) as unknown as typeof window.matchMedia
  }

  test('no computador é uma tabela com cabeçalhos', async () => {
    serve(() => page([makeAction()]))
    render(<AdminHistory />)

    const table = await screen.findByRole('table', { name: 'Histórico de ações' })
    for (const h of ['Quando', 'Ação', 'Alvo', 'Motivo', 'Admin']) {
      expect(within(table).getByRole('columnheader', { name: h })).toBeInTheDocument()
    }
  })

  test('no celular são cartões, sem tabela, com motivo e admin', async () => {
    mobile()
    serve(() => page([makeAction()]))
    render(<AdminHistory />)

    const card = (await screen.findByText('iPhone barato')).closest('li')!
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
    expect(within(card).getByText('Golpe do Pix')).toBeInTheDocument()
    expect(within(card).getByRole('button', { name: 'Bia Admin' })).toBeInTheDocument()
  })
})
