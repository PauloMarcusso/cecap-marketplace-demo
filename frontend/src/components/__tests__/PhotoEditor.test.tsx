import { useState } from 'react'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import PhotoEditor from '../PhotoEditor'
import { paintAdjusted, renderAdjustedImage } from '../../lib/imageCompressor'

vi.mock('../../lib/imageCompressor', () => ({
  paintAdjusted: vi.fn(),
  renderAdjustedImage: vi.fn(),
}))

const bitmap = { width: 1200, height: 1600, close: vi.fn() }
const file = new File(['x'], 'original.png', { type: 'image/png' })
const expectAdjust = (rotation: number, zoom: number, x = 0, y = 0) => {
  const a = vi.mocked(paintAdjusted).mock.calls.at(-1)![2]
  expect(a.rotation).toBe(rotation)
  expect(a.zoom).toBeCloseTo(zoom)
  expect(a.x).toBeCloseTo(x)
  expect(a.y).toBeCloseTo(y)
}
const lastAdjust = () => vi.mocked(paintAdjusted).mock.calls.at(-1)![2]

beforeEach(() => {
  bitmap.close.mockClear()
  bitmap.width = 1200
  bitmap.height = 1600
  vi.mocked(paintAdjusted).mockClear()
  vi.mocked(renderAdjustedImage).mockReset()
  vi.stubGlobal('createImageBitmap', vi.fn(async () => bitmap))
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({} as CanvasRenderingContext2D)
})
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks() })

async function open(onApply = vi.fn(), onCancel = vi.fn()) {
  render(<PhotoEditor file={file} onApply={onApply} onCancel={onCancel} />)
  await waitFor(() => expect(paintAdjusted).toHaveBeenCalled())
  return { onApply, onCancel }
}

test('botões de aproximar e mover ajustam a prévia (foto horizontal)', async () => {
  bitmap.width = 1600
  bitmap.height = 1200
  await open()
  await userEvent.click(screen.getByRole('button', { name: 'Aproximar' }))
  expect(lastAdjust().zoom).toBeCloseTo(1.25)
  await userEvent.click(screen.getByRole('button', { name: 'Mover para a direita' }))
  expect(lastAdjust().x).toBeGreaterThan(0)
})

test('girar à direita e à esquerda', async () => {
  await open()
  await userEvent.click(screen.getByRole('button', { name: 'Girar à direita' }))
  expect(lastAdjust().rotation).toBe(90)
  await userEvent.click(screen.getByRole('button', { name: 'Girar à esquerda' }))
  await userEvent.click(screen.getByRole('button', { name: 'Girar à esquerda' }))
  expect(lastAdjust().rotation).toBe(270)
})

test('teclado: + aproxima, - afasta, setas movem, R gira', async () => {
  bitmap.width = 1600
  bitmap.height = 1200
  await open()
  const frame = screen.getByLabelText('Enquadramento da foto')
  frame.focus()
  await userEvent.keyboard('{+}{+}{ArrowDown}')
  expect(lastAdjust().zoom).toBeCloseTo(1.5625)
  expect(lastAdjust().y).toBeGreaterThan(0)
  await userEvent.keyboard('{-}{-}')
  expect(lastAdjust().zoom).toBe(1)
  await userEvent.keyboard('r')
  expect(lastAdjust().rotation).toBe(90)
})

test('arrastar com ponteiro move a foto com zoom (foto 4:3)', async () => {
  bitmap.width = 1600
  bitmap.height = 1200
  await open()
  await userEvent.click(screen.getByRole('button', { name: 'Aproximar' }))
  const frame = screen.getByLabelText('Enquadramento da foto')
  frame.getBoundingClientRect = () => ({ width: 400 }) as DOMRect
  fireEvent.pointerDown(frame, { pointerId: 1, clientX: 100, clientY: 100 })
  fireEvent.pointerMove(frame, { pointerId: 1, clientX: 80, clientY: 100 })
  const x = lastAdjust().x
  expect(x).toBeLessThan(0)
  fireEvent.pointerUp(frame, { pointerId: 1 })
  fireEvent.pointerMove(frame, { pointerId: 1, clientX: 0, clientY: 100 })
  expect(lastAdjust().x).toBe(x)
})

test('aplicar devolve o arquivo final feito a partir do original', async () => {
  const final = new File(['y'], 'original.jpg', { type: 'image/jpeg' })
  vi.mocked(renderAdjustedImage).mockResolvedValue(final)
  const { onApply } = await open()
  await userEvent.click(screen.getByRole('button', { name: 'Girar à direita' }))
  await userEvent.click(screen.getByRole('button', { name: 'Aplicar' }))
  await waitFor(() => expect(onApply).toHaveBeenCalledWith(final))
  expect(vi.mocked(renderAdjustedImage).mock.calls[0][0]).toBe(file)
  expect(vi.mocked(renderAdjustedImage).mock.calls[0][1].rotation).toBe(90)
})

test('cancelar (botão ou Esc) não devolve nada', async () => {
  const { onApply, onCancel } = await open()
  await userEvent.click(screen.getByRole('button', { name: 'Cancelar' }))
  await userEvent.keyboard('{Escape}')
  expect(onCancel).toHaveBeenCalledTimes(2)
  expect(onApply).not.toHaveBeenCalled()
})

test('falha ao gerar mostra aviso e mantém o editor aberto', async () => {
  vi.mocked(renderAdjustedImage).mockRejectedValue(new Error('x'))
  const { onApply } = await open()
  await userEvent.click(screen.getByRole('button', { name: 'Aplicar' }))
  expect(await screen.findByRole('alert')).toHaveTextContent('Não foi possível ajustar')
  expect(onApply).not.toHaveBeenCalled()
})

test('libera o bitmap ao fechar', async () => {
  const view = render(<PhotoEditor file={file} onApply={vi.fn()} onCancel={vi.fn()} />)
  await waitFor(() => expect(paintAdjusted).toHaveBeenCalled())
  view.unmount()
  expect(bitmap.close).toHaveBeenCalled()
})

test('trocar o arquivo antes da primeira foto abrir fecha o bitmap da execução cancelada', async () => {
  const resolvers: Array<(b: unknown) => void> = []
  vi.stubGlobal('createImageBitmap', vi.fn(() => new Promise(res => { resolvers.push(res) })))
  const old = { width: 100, height: 100, close: vi.fn() }
  const novo = { width: 1200, height: 1600, close: vi.fn() }
  const f2 = new File(['y'], 'outra.png', { type: 'image/png' })
  const { rerender } = render(<PhotoEditor file={file} onApply={vi.fn()} onCancel={vi.fn()} />)
  rerender(<PhotoEditor file={f2} onApply={vi.fn()} onCancel={vi.fn()} />)
  resolvers[1](novo)
  await waitFor(() => expect(paintAdjusted).toHaveBeenCalled())
  resolvers[0](old)
  await waitFor(() => expect(old.close).toHaveBeenCalled())
  expect(novo.close).not.toHaveBeenCalled()
  expect(vi.mocked(paintAdjusted).mock.calls.every(c => c[1] === novo)).toBe(true)
})

test('ao fechar, o foco volta ao botão que abriu o editor', async () => {
  function Host() {
    const [aberto, setAberto] = useState(false)
    return (
      <>
        <button onClick={() => setAberto(true)}>Ajustar foto 1</button>
        {aberto && <PhotoEditor file={file} onApply={() => setAberto(false)} onCancel={() => setAberto(false)} />}
      </>
    )
  }
  render(<Host />)
  const opener = screen.getByRole('button', { name: 'Ajustar foto 1' })
  await userEvent.click(opener)
  await waitFor(() => expect(paintAdjusted).toHaveBeenCalled())
  expect(screen.getByLabelText('Enquadramento da foto')).toHaveFocus()
  await userEvent.click(screen.getByRole('button', { name: 'Cancelar' }))
  expect(opener).toHaveFocus()
})

test('slider de zoom ajusta a prévia e anuncia o valor', async () => {
  bitmap.width = 1600
  bitmap.height = 1200
  await open()
  const slider = screen.getByRole('slider', { name: 'Zoom' })
  expect(slider).toHaveAttribute('aria-valuetext', '100%')
  fireEvent.change(slider, { target: { value: '2' } })
  expect(lastAdjust().zoom).toBeCloseTo(2)
  expect(slider).toHaveAttribute('aria-valuetext', '200%')
  await userEvent.click(screen.getByRole('button', { name: 'Aproximar' }))
  expect(slider).toHaveValue('2.5')
})

test('setas no slider mudam o zoom de 10 em 10%', async () => {
  bitmap.width = 1600
  bitmap.height = 1200
  await open()
  const slider = screen.getByRole('slider', { name: 'Zoom' })
  slider.focus()
  await userEvent.keyboard('{ArrowRight}{ArrowUp}')
  expect(slider).toHaveAttribute('aria-valuetext', '120%')
  await userEvent.keyboard('{ArrowLeft}')
  expect(slider).toHaveAttribute('aria-valuetext', '110%')
  await userEvent.keyboard('{ArrowDown}{ArrowDown}')
  expect(slider).toHaveAttribute('aria-valuetext', '100%')
})

test('teclado: Shift+"-" ("_") afasta, Shift+"=" ("+") e o teclado numérico aproximam', async () => {
  bitmap.width = 1600
  bitmap.height = 1200
  await open()
  const frame = screen.getByLabelText('Enquadramento da foto')
  fireEvent.keyDown(frame, { key: '+', code: 'Equal', shiftKey: true })
  fireEvent.keyDown(frame, { key: '+', code: 'NumpadAdd' })
  expect(lastAdjust().zoom).toBeCloseTo(1.5625)
  fireEvent.keyDown(frame, { key: '_', code: 'Minus', shiftKey: true })
  expect(lastAdjust().zoom).toBeCloseTo(1.25)
  fireEvent.keyDown(frame, { key: '-', code: 'NumpadSubtract' })
  expect(lastAdjust().zoom).toBe(1)
})

test('atalhos valem com o foco em outro controle do editor', async () => {
  bitmap.width = 1600
  bitmap.height = 1200
  await open()
  screen.getByRole('button', { name: 'Girar à direita' }).focus()
  await userEvent.keyboard('{+}')
  expect(lastAdjust().zoom).toBeCloseTo(1.25)
})

test('setas do pad ficam inativas no limite e Centralizar volta ao meio', async () => {
  bitmap.width = 1600
  bitmap.height = 1200
  await open()
  const right = screen.getByRole('button', { name: 'Mover para a direita' })
  expect(right).toHaveAttribute('aria-disabled', 'true') // foto 4:3 no zoom de abertura: nada a andar
  await userEvent.click(screen.getByRole('button', { name: 'Aproximar' }))
  await userEvent.click(screen.getByRole('button', { name: 'Afastar' }))
  await userEvent.click(screen.getByRole('button', { name: 'Aproximar' }))
  await userEvent.click(screen.getByRole('button', { name: 'Afastar' }))
  fireEvent.change(screen.getByRole('slider', { name: 'Zoom' }), { target: { value: '2' } })
  expect(right).not.toHaveAttribute('aria-disabled')
  // Com zoom 2 (largura 8), a borda da foto chega à borda da moldura em x = 2: 8 passos de 0,25.
  for (let i = 0; i < 8; i++) await userEvent.click(right)
  expect(lastAdjust().x).toBeCloseTo(2)
  expect(right).toHaveAttribute('aria-disabled', 'true')
  await userEvent.click(right)
  expect(lastAdjust().x).toBeCloseTo(2)
  await userEvent.click(screen.getByRole('button', { name: 'Aproximar' }))
  await userEvent.click(screen.getByRole('button', { name: 'Centralizar' }))
  expect(lastAdjust().x).toBe(0)
  expect(lastAdjust().zoom).toBe(1) // volta ao zoom de abertura (4:3 já cobre com 1)
  expect(right).toHaveAttribute('aria-disabled', 'true') // sem sobra para andar
})

test('abre com a foto cobrindo a moldura, centralizada (vertical)', async () => {
  await open()
  expectAdjust(0, 16 / 9)
  expect(screen.getByRole('slider', { name: 'Zoom' })).toHaveAttribute('aria-valuetext', '178%')
})

test('Restaurar fica inativo na abertura e volta a ela depois de girar e aproximar', async () => {
  await open()
  const restaurar = screen.getByRole('button', { name: 'Restaurar' })
  expect(restaurar).toHaveAttribute('aria-disabled', 'true')
  await userEvent.click(screen.getByRole('button', { name: 'Girar à direita' }))
  expectAdjust(90, 1) // girada fica deitada (1600x1200): já cobre com zoom 1
  await userEvent.click(screen.getByRole('button', { name: 'Aproximar' }))
  expect(restaurar).not.toHaveAttribute('aria-disabled')
  await userEvent.click(restaurar)
  expectAdjust(0, 16 / 9)
  expect(restaurar).toHaveAttribute('aria-disabled', 'true')
})

test('Centralizar volta ao enquadramento de abertura da rotação atual (zoom que cobre, centralizado)', async () => {
  await open()
  const centralizar = screen.getByRole('button', { name: 'Centralizar' })
  expect(centralizar).toHaveAttribute('aria-disabled', 'true')
  await userEvent.click(screen.getByRole('button', { name: 'Aproximar' }))
  await userEvent.click(screen.getByRole('button', { name: 'Mover para baixo' }))
  expect(lastAdjust().y).toBeGreaterThan(0)
  expect(centralizar).not.toHaveAttribute('aria-disabled')
  await userEvent.click(centralizar)
  expectAdjust(0, 16 / 9)
  expect(centralizar).toHaveAttribute('aria-disabled', 'true')
  // afastar até o mínimo e voltar: também cai no zoom de abertura
  fireEvent.change(screen.getByRole('slider', { name: 'Zoom' }), { target: { value: '0.5' } })
  await userEvent.click(centralizar)
  expectAdjust(0, 16 / 9)
  // girada, a abertura é a da rotação atual (deitada cobre com zoom 1), sem voltar ao giro 0
  await userEvent.click(screen.getByRole('button', { name: 'Girar à direita' }))
  await userEvent.click(screen.getByRole('button', { name: 'Aproximar' }))
  await userEvent.click(centralizar)
  expectAdjust(90, 1)
})

test('com a moldura do banner, a prévia usa a faixa 5:2; sem ela continua 4:3', async () => {
  bitmap.width = 1600
  bitmap.height = 1200
  const { unmount } = render(<PhotoEditor file={file} onApply={vi.fn()} onCancel={vi.fn()} frame={{ w: 5, h: 2 }} where="no banner" />)
  await waitFor(() => expect(paintAdjusted).toHaveBeenCalled())
  const canvas = screen.getByLabelText('Enquadramento da foto') as HTMLCanvasElement
  expect(canvas.style.aspectRatio.replace(/\s/g, '')).toBe('5/2')
  expect(canvas.height).toBe(256)
  expect(screen.getByText('A moldura mostra a foto como ela aparece no banner.')).toBeInTheDocument()
  expect(vi.mocked(paintAdjusted).mock.calls.at(-1)![5]).toEqual({ w: 5, h: 2 })
  unmount()

  await open()
  const normal = screen.getByLabelText('Enquadramento da foto') as HTMLCanvasElement
  expect(normal.style.aspectRatio.replace(/\s/g, '')).toBe('4/3')
  expect(normal.height).toBe(480)
})
