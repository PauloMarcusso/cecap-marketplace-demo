import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import Toaster from '../Toaster'
import { TOAST_MS, toast } from '../../store/toastStore'

describe('Toaster', () => {
  it('anuncia o aviso numa região viva que já existia', () => {
    const { container } = render(<Toaster />)
    const live = container.querySelector('[aria-live="polite"]')
    expect(live).not.toBeNull()
    act(() => toast('Dados salvos.'))
    expect(live).toHaveTextContent('Dados salvos.')
  })

  it('some sozinho depois do tempo', () => {
    vi.useFakeTimers()
    try {
      render(<Toaster />)
      act(() => toast('Dados salvos.'))
      expect(screen.getByText('Dados salvos.')).toBeInTheDocument()
      act(() => { vi.advanceTimersByTime(TOAST_MS) })
      expect(screen.queryByText('Dados salvos.')).not.toBeInTheDocument()
    } finally {
      vi.useRealTimers()
    }
  })

  it('fecha pelo botão', async () => {
    render(<Toaster />)
    act(() => toast('Dados salvos.'))
    await userEvent.click(screen.getByRole('button', { name: 'Fechar aviso' }))
    expect(screen.queryByText('Dados salvos.')).not.toBeInTheDocument()
  })

  it('mostra no máximo dois avisos', () => {
    render(<Toaster />)
    act(() => { toast('um'); toast('dois'); toast('três') })
    expect(screen.queryByText('um')).not.toBeInTheDocument()
    expect(screen.getByText('dois')).toBeInTheDocument()
    expect(screen.getByText('três')).toBeInTheDocument()
  })
})
