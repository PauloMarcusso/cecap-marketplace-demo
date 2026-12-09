import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import ShareButton, { COPIED_MS } from '../ShareButton'
import { makeListing } from '../../test/fixtures'
import { shareSummary } from '../../lib/share'

const listing = makeListing({ id: 'l1', title: 'Bicicleta', price: 300, contact_whatsapp: '11988887777' })

function setNav(key: 'share' | 'clipboard', value: unknown) {
  Object.defineProperty(navigator, key, { value, configurable: true, writable: true })
}

afterEach(() => {
  // Volta ao estado do jsdom, que não tem share nem clipboard.
  delete (navigator as unknown as Record<string, unknown>).share
  delete (navigator as unknown as Record<string, unknown>).clipboard
})

describe('com compartilhamento nativo', () => {
  test('chama navigator.share com título, texto e link', async () => {
    const share = vi.fn().mockResolvedValue(undefined)
    setNav('share', share)
    render(<ShareButton listing={listing} className="x" />)
    await userEvent.click(screen.getByRole('button', { name: 'Compartilhar' }))
    expect(share).toHaveBeenCalledWith({
      title: 'Bicicleta', text: shareSummary(listing), url: `${window.location.origin}/s/l1`,
    })
    // O aparelho junta texto e url: o link não pode ir também no texto.
    expect(share.mock.calls[0][0].text).not.toContain('/s/')
    expect(share.mock.calls[0][0].text).not.toContain('11988887777')
    expect(screen.queryByText('Link copiado')).not.toBeInTheDocument()
  })

  test('cancelar não mostra nada', async () => {
    setNav('share', vi.fn().mockRejectedValue(new DOMException('cancelado', 'AbortError')))
    render(<ShareButton listing={listing} className="x" />)
    await userEvent.click(screen.getByRole('button', { name: 'Compartilhar' }))
    expect(screen.queryByText('Link copiado')).not.toBeInTheDocument()
    expect(screen.queryByText('Link copiado')).not.toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  test('tocar de novo com a folha aberta não chama de novo nem cai nas alternativas', async () => {
    let finish!: () => void
    const share = vi.fn(() => new Promise<void>(r => { finish = r }))
    setNav('share', share)
    render(<ShareButton listing={listing} className="x" />)
    const btn = screen.getByRole('button', { name: 'Compartilhar' })
    await userEvent.click(btn)
    await userEvent.click(btn)
    expect(share).toHaveBeenCalledTimes(1)
    await act(async () => finish())
    expect(screen.queryByText('Link copiado')).not.toBeInTheDocument()
    await userEvent.click(btn)
    expect(share).toHaveBeenCalledTimes(2)
  })

  test('outro erro copia o link e anuncia', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    setNav('clipboard', { writeText })
    setNav('share', vi.fn().mockRejectedValue(new Error('falhou')))
    render(<ShareButton listing={listing} className="x" />)
    await userEvent.click(screen.getByRole('button', { name: 'Compartilhar' }))
    expect(writeText).toHaveBeenCalledWith(`${window.location.origin}/s/l1`)
    expect((await screen.findAllByText('Link copiado')).length).toBeGreaterThan(0)
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
  })
})

describe('sem compartilhamento nativo', () => {
  test('mostra um único botão Compartilhar, sem links de WhatsApp', () => {
    render(<ShareButton listing={listing} className="x" />)
    expect(screen.getAllByRole('button')).toHaveLength(1)
    expect(screen.getByRole('button', { name: 'Compartilhar' })).toBeInTheDocument()
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
  })

  test('Compartilhar copia o link e confirma na tela', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    setNav('clipboard', { writeText })
    render(<ShareButton listing={listing} className="x" />)
    await userEvent.click(screen.getByRole('button', { name: 'Compartilhar' }))
    expect(writeText).toHaveBeenCalledWith(`${window.location.origin}/s/l1`)
    const shown = await screen.findAllByText('Link copiado')
    expect(shown.some(el => el.getAttribute('aria-live') === 'polite')).toBe(true)
  })

  test('copiar de novo limpa e repõe a confirmação, para ser anunciada outra vez', async () => {
    let finish!: () => void
    const writeText = vi.fn()
      .mockResolvedValueOnce(undefined)
      .mockImplementationOnce(() => new Promise<void>(r => { finish = r }))
    setNav('clipboard', { writeText })
    const { container } = render(<ShareButton listing={listing} className="x" />)
    const live = () => container.querySelector('[aria-live="polite"]')!
    await userEvent.click(screen.getByRole('button', { name: 'Compartilhar' }))
    expect(live()).toHaveTextContent('Link copiado')
    await userEvent.click(screen.getByRole('button', { name: 'Compartilhar' }))
    expect(live()).toBeEmptyDOMElement()
    finish()
    await waitFor(() => expect(live()).toHaveTextContent('Link copiado'))
  })

  test('a confirmação some depois de alguns segundos', async () => {
    vi.useFakeTimers()
    try {
      setNav('clipboard', { writeText: vi.fn().mockResolvedValue(undefined) })
      render(<ShareButton listing={listing} className="x" />)
      await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Compartilhar' })) })
      expect(screen.getAllByText('Link copiado').length).toBeGreaterThan(0)
      act(() => { vi.advanceTimersByTime(COPIED_MS) })
      expect(screen.queryByText('Link copiado')).not.toBeInTheDocument()
    } finally {
      vi.useRealTimers()
    }
  })

  test('falha ao copiar mostra erro curto', async () => {
    setNav('clipboard', { writeText: vi.fn().mockRejectedValue(new Error('negado')) })
    render(<ShareButton listing={listing} className="x" />)
    await userEvent.click(screen.getByRole('button', { name: 'Compartilhar' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Não foi possível copiar o link.')
  })
})
