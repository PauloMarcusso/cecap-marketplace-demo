import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, it, expect, vi } from 'vitest'
import Button, { IconButton } from '../Button'

describe('Button', () => {
  it('desabilitado não dispara o clique', async () => {
    const onClick = vi.fn()
    render(<Button disabled onClick={onClick}>Salvar</Button>)
    const b = screen.getByRole('button', { name: 'Salvar' })
    expect(b).toBeDisabled()
    await userEvent.click(b)
    expect(onClick).not.toHaveBeenCalled()
  })

  it('carregando bloqueia o clique e marca aria-busy', async () => {
    const onClick = vi.fn()
    render(<Button loading onClick={onClick}>Salvar</Button>)
    const b = screen.getByRole('button', { name: 'Salvar' })
    expect(b).toBeDisabled()
    expect(b).toHaveAttribute('aria-busy', 'true')
    await userEvent.click(b)
    expect(onClick).not.toHaveBeenCalled()
  })

  it('tem anel de foco visível em todas as variantes', () => {
    render(<>
      <Button variant="primary">a</Button><Button variant="secondary">b</Button>
      <Button variant="danger">c</Button><Button variant="link">d</Button>
    </>)
    for (const b of screen.getAllByRole('button')) expect(b.className).toContain('focus-visible:outline')
  })

  it('é type=button por padrão e cada variante tem sua cor', () => {
    render(<><Button variant="danger">x</Button><Button variant="secondary">y</Button></>)
    expect(screen.getByText('x')).toHaveAttribute('type', 'button')
    expect(screen.getByText('x').className).toContain('bg-danger')
    expect(screen.getByText('y').className).toContain('border-primary')
  })

  it('carregando mostra o ícone girando sem mudar o nome acessível', () => {
    render(<Button loading>Salvar</Button>)
    const b = screen.getByRole('button', { name: 'Salvar' })
    expect(b.querySelector('svg[aria-hidden="true"]')).not.toBeNull()
  })

  it('o tamanho padrão tem 44 px de altura mínima (alvo de toque)', () => {
    render(<><Button>a</Button><Button size="sm">b</Button></>)
    expect(screen.getByRole('button', { name: 'a' })).toHaveClass('min-h-11')
    expect(screen.getByRole('button', { name: 'b' })).toHaveClass('min-h-9')
  })

  it('botão só de ícone usa o rótulo como nome acessível', () => {
    render(<IconButton label="Fechar"><svg aria-hidden="true" /></IconButton>)
    expect(screen.getByRole('button', { name: 'Fechar' })).toBeInTheDocument()
  })
})
