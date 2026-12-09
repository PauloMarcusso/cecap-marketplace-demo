import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import FormField from '../FormField'

function Controlado({ initial = '' }: { initial?: string }) {
  const [v, setV] = useState(initial)
  return <><FormField label="Senha" name="password" type="password" value={v} onChange={setV} /><button type="button" onClick={() => setV('')}>limpar</button></>
}

function Campo({ type = 'password' }: { type?: string }) {
  const [v, setV] = useState('')
  return <form><FormField label="Senha" name="password" type={type} value={v} onChange={setV} autoComplete="current-password" /></form>
}

describe('FormField de senha', () => {
  it('começa oculto e alterna mostrar e ocultar, com nome acessível e valor preservado', async () => {
    const user = userEvent.setup()
    render(<Campo />)
    const campo = screen.getByLabelText('Senha')
    await user.type(campo, 'segredo123')
    expect(campo).toHaveAttribute('type', 'password')
    const botao = screen.getByRole('button', { name: 'Mostrar senha: Senha' })
    expect(botao).toHaveAttribute('type', 'button')
    expect(botao).toHaveAttribute('aria-pressed', 'false')
    await user.click(botao)
    expect(campo).toHaveAttribute('type', 'text')
    expect(campo).toHaveValue('segredo123')
    expect(campo).toHaveAttribute('autocomplete', 'current-password')
    expect(botao).toHaveAccessibleName('Mostrar senha: Senha')
    expect(botao).toHaveAttribute('aria-pressed', 'true')
    await user.click(botao)
    expect(campo).toHaveAttribute('type', 'password')
    expect(campo).toHaveValue('segredo123')
  })

  it('é alcançável e operável por teclado, e não submete o formulário', async () => {
    const user = userEvent.setup()
    render(<Campo />)
    await user.tab()
    await user.tab()
    expect(screen.getByRole('button', { name: 'Mostrar senha: Senha' })).toHaveFocus()
    await user.keyboard('{Enter}')
    expect(screen.getByLabelText('Senha')).toHaveAttribute('type', 'text')
  })

  it('campo que não é de senha não ganha o botão', () => {
    render(<Campo type="text" />)
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('o rótulo do botão é fixo e só aria-pressed muda (sem anunciar "Ocultar senha, pressionado")', async () => {
    const user = userEvent.setup()
    render(<Campo />)
    await user.click(screen.getByRole('button', { name: 'Mostrar senha: Senha' }))
    expect(screen.queryByRole('button', { name: 'Ocultar senha' })).toBeNull()
    expect(screen.getByRole('button', { name: 'Mostrar senha: Senha', pressed: true })).toBeInTheDocument()
  })

  it('volta a ocultar quando o valor é limpado de fora (ex.: formulário enviado)', async () => {
    const user = userEvent.setup()
    render(<Controlado initial="segredo123" />)
    await user.click(screen.getByRole('button', { name: 'Mostrar senha: Senha' }))
    expect(screen.getByLabelText('Senha')).toHaveAttribute('type', 'text')
    await user.click(screen.getByRole('button', { name: 'limpar' }))
    expect(screen.getByLabelText('Senha')).toHaveAttribute('type', 'password')
    expect(screen.getByRole('button', { name: 'Mostrar senha: Senha' })).toHaveAttribute('aria-pressed', 'false')
  })

  it('o botão fica no mesmo contêiner do input, fora do rótulo, para alinhar com o input', () => {
    render(<Campo />)
    const input = screen.getByLabelText('Senha')
    const botao = screen.getByRole('button', { name: 'Mostrar senha: Senha' })
    expect(botao.parentElement).toBe(input.parentElement)
    expect(botao.closest('label')).toBeNull()
  })

  it('dois campos com o mesmo name e ids distintos não repetem ids da dica e do erro', () => {
    render(<form>
      <FormField label="A" name="password" type="password" value="" onChange={() => {}} error="erro A" hint="dica A" />
      <FormField label="B" name="password" id="apagar-password" type="password" value="" onChange={() => {}} error="erro B" hint="dica B" />
    </form>)
    expect(screen.getByLabelText('A')).toHaveAccessibleDescription('dica A erro A')
    expect(screen.getByLabelText('B')).toHaveAccessibleDescription('dica B erro B')
  })
})
