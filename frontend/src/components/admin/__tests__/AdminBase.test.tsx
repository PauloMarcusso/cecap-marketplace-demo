import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { vi } from 'vitest'
import { AdminFilterBar, AdminField } from '../AdminFilterBar'
import AdminList from '../AdminList'
import AdminTable from '../AdminTable'
import { AdminActions, adminActionClass } from '../AdminActions'
import { AxiosError } from 'axios'

function setWidth(desktop: boolean) {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: desktop, media: query, addEventListener: vi.fn(), removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia
}

interface Row { id: string; name: string }
const rows: Row[] = [{ id: '1', name: 'Ana' }, { id: '2', name: 'Bia' }]
const columns = [
  { key: 'name', header: 'Nome', cell: (r: Row) => r.name },
  { key: 'acoes', header: 'Ações', srOnlyHeader: true, cell: (r: Row) => <button type="button">Abrir {r.name}</button> },
]
const table = () => (
  <AdminTable caption="Contas" columns={columns} rows={rows}
    renderCard={r => <p>{r.name} <button type="button">Abrir {r.name}</button></p>} />
)

afterEach(() => { Reflect.deleteProperty(window, 'matchMedia') })

describe('AdminTable', () => {
  test('na largura de computador é tabela com legenda e cabeçalhos de coluna', () => {
    setWidth(true)
    render(table())
    const t = screen.getByRole('table', { name: 'Contas' })
    expect(within(t).getAllByRole('columnheader').every(h => h.getAttribute('scope') === 'col')).toBe(true)
    expect(within(t).getByRole('columnheader', { name: 'Nome' })).toBeInTheDocument()
    expect(within(t).getByRole('columnheader', { name: 'Ações' })).toBeInTheDocument()
    expect(within(t).getAllByRole('row')).toHaveLength(3)
    expect(screen.queryByRole('list')).not.toBeInTheDocument()
  })

  test('a tabela rola na horizontal em vez de cortar o lado direito (cantos continuam recortados)', () => {
    setWidth(true)
    render(table())
    const box = screen.getByRole('table', { name: 'Contas' }).parentElement!
    expect(box).toHaveClass('overflow-x-auto', 'rounded-card')
    expect(box).not.toHaveClass('overflow-hidden')
  })

  test('no celular vira cartões, sem tabela e sem repetir o conteúdo', () => {
    setWidth(false)
    render(table())
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
    const list = screen.getByRole('list', { name: 'Contas' })
    expect(within(list).getAllByRole('listitem')).toHaveLength(2)
    expect(screen.getAllByText(/Ana/)).toHaveLength(2) // texto + botão do mesmo cartão, não uma segunda versão
    expect(list.querySelector('[class*="w-["]')).toBeNull() // nada com largura fixa
  })

  test('as ações da tabela chegam por teclado', async () => {
    setWidth(true)
    render(table())
    await userEvent.tab()
    expect(screen.getByRole('button', { name: 'Abrir Ana' })).toHaveFocus()
    await userEvent.tab()
    expect(screen.getByRole('button', { name: 'Abrir Bia' })).toHaveFocus()
  })

  test('sem linhas não desenha nada', () => {
    setWidth(true)
    const { container } = render(<AdminTable caption="Contas" columns={columns} rows={[]} renderCard={() => null} />)
    expect(container).toBeEmptyDOMElement()
  })
})

describe('AdminList', () => {
  const base = { items: [] as unknown[], loading: false, error: null as unknown, hasMore: false, loadMore: vi.fn() }
  const props = { empty: 'Nenhuma conta.', loadingLabel: 'Carregando contas', errorFallback: 'Falhou ao carregar.' }

  test('lista vazia mostra o estado vazio', () => {
    render(<AdminList list={base} {...props}><p>itens</p></AdminList>)
    expect(screen.getByText('Nenhuma conta.')).toBeInTheDocument()
  })

  test('carregando mostra o esqueleto e esconde o vazio e o "Carregar mais"', () => {
    render(<AdminList list={{ ...base, loading: true, hasMore: true }} {...props}><p>itens</p></AdminList>)
    expect(screen.getByRole('status', { name: 'Carregando contas' })).toBeInTheDocument()
    expect(screen.queryByText('Nenhuma conta.')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Carregar mais' })).not.toBeInTheDocument()
  })

  test('erro aparece como alerta, com a mensagem da API ou a padrão, sem o vazio', () => {
    const { rerender } = render(<AdminList list={{ ...base, error: new Error('x') }} {...props}><p>itens</p></AdminList>)
    expect(screen.getByRole('alert')).toHaveTextContent('Falhou ao carregar.')
    expect(screen.queryByText('Nenhuma conta.')).not.toBeInTheDocument()
    rerender(<AdminList list={{ ...base, error: new AxiosError('x', '400', undefined, undefined, { data: { error: 'Busca inválida' } } as never) }} {...props}><p>itens</p></AdminList>)
    expect(screen.getByRole('alert')).toHaveTextContent('Busca inválida')
  })

  test('"Carregar mais" chama loadMore e fica focável', async () => {
    const loadMore = vi.fn()
    render(<AdminList list={{ ...base, items: [1], hasMore: true, loadMore }} {...props}><p>itens</p></AdminList>)
    await userEvent.tab()
    expect(screen.getByRole('button', { name: 'Carregar mais' })).toHaveFocus()
    await userEvent.keyboard('{Enter}')
    expect(loadMore).toHaveBeenCalledOnce()
  })
})

describe('AdminFilterBar e AdminActions', () => {
  test('a barra é uma busca nomeada, o Enter envia e o erro liga ao campo', async () => {
    const onSubmit = vi.fn()
    render(
      <AdminFilterBar label="Filtrar contas" onSubmit={onSubmit}>
        <AdminField label="Buscar" id="q" message="Busca curta demais">
          <input type="search" aria-describedby="q-erro" />
        </AdminField>
      </AdminFilterBar>,
    )
    expect(screen.getByRole('search', { name: 'Filtrar contas' })).toBeInTheDocument()
    expect(screen.getByRole('searchbox', { name: /Buscar/ })).toHaveAccessibleDescription('Busca curta demais')
    await userEvent.type(screen.getByRole('searchbox'), 'ana{Enter}')
    expect(onSubmit).toHaveBeenCalledOnce()
  })

  test('a área de ações é um grupo nomeado e os botões têm foco visível', () => {
    render(<AdminActions label="Ações do anúncio"><button className={adminActionClass}>Remover</button></AdminActions>)
    expect(screen.getByRole('group', { name: 'Ações do anúncio' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Remover' }).className).toContain('focus-visible:outline')
  })
})
