import { photoKeyAction } from '../photoKeys'

test.each([
  // ABNT2 e US: "-" sem e com Shift, e o "-" do teclado numérico
  [{ key: '-', code: 'Minus' }, 'zoomOut'],
  [{ key: '_', code: 'Minus', shiftKey: true }, 'zoomOut'],
  [{ key: '-', code: 'NumpadSubtract' }, 'zoomOut'],
  [{ key: 'Subtract', code: 'NumpadSubtract' }, 'zoomOut'],
  // "=" sem e com Shift, e o "+" do teclado numérico
  [{ key: '=', code: 'Equal' }, 'zoomIn'],
  [{ key: '+', code: 'Equal', shiftKey: true }, 'zoomIn'],
  [{ key: '+', code: 'NumpadAdd' }, 'zoomIn'],
  [{ key: 'Add', code: 'NumpadAdd' }, 'zoomIn'],
  // a tecla física vale quando o layout produz outro caractere
  [{ key: 'ß', code: 'Minus' }, 'zoomOut'],
  [{ key: '´', code: 'Equal' }, 'zoomIn'],
  [{ key: 'ArrowLeft', code: 'ArrowLeft' }, 'left'],
  [{ key: 'ArrowDown', code: 'ArrowDown' }, 'down'],
  [{ key: 'r', code: 'KeyR' }, 'rotateRight'],
  [{ key: 'R', code: 'KeyR', shiftKey: true }, 'rotateLeft'],
  [{ key: 'к', code: 'KeyR' }, 'rotateRight'],
  // Caps Lock troca a caixa da letra, mas não a direção: só o Shift decide
  [{ key: 'R', code: 'KeyR' }, 'rotateRight'],
  [{ key: 'r', code: 'KeyR', shiftKey: true }, 'rotateLeft'],
] as const)('%o → %s', (e, action) => {
  expect(photoKeyAction(e)).toBe(action)
})

test('Ctrl, Cmd e Alt ficam com o navegador; outras teclas não fazem nada', () => {
  expect(photoKeyAction({ key: '-', code: 'Minus', ctrlKey: true })).toBeNull()
  expect(photoKeyAction({ key: '+', code: 'Equal', metaKey: true })).toBeNull()
  expect(photoKeyAction({ key: '-', code: 'Minus', altKey: true })).toBeNull()
  expect(photoKeyAction({ key: 'a', code: 'KeyA' })).toBeNull()
  expect(photoKeyAction({ key: 'Enter', code: 'Enter' })).toBeNull()
})
