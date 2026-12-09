// Atalhos de teclado do editor de foto. Lê primeiro `key` (o caractere que o layout produz) e,
// se ele não for um atalho, `code` (a tecla física): assim Shift+"-" (que dá "_"), Shift+"="
// (que dá "+") e o teclado numérico funcionam no ABNT2 e no US.
export type PhotoKeyAction =
  | 'zoomIn' | 'zoomOut' | 'left' | 'right' | 'up' | 'down' | 'rotateRight' | 'rotateLeft'

interface KeyLike {
  key: string
  code?: string
  shiftKey?: boolean
  ctrlKey?: boolean
  metaKey?: boolean
  altKey?: boolean
}

const BY_KEY: Record<string, PhotoKeyAction> = {
  '+': 'zoomIn', '=': 'zoomIn', Add: 'zoomIn',
  '-': 'zoomOut', '_': 'zoomOut', Subtract: 'zoomOut',
  ArrowLeft: 'left', ArrowRight: 'right', ArrowUp: 'up', ArrowDown: 'down',
}

const BY_CODE: Record<string, PhotoKeyAction> = {
  Equal: 'zoomIn', NumpadAdd: 'zoomIn',
  Minus: 'zoomOut', NumpadSubtract: 'zoomOut',
}

export function photoKeyAction(e: KeyLike): PhotoKeyAction | null {
  // Ctrl/Cmd/Alt + tecla fica com o navegador (Ctrl+"-" é o zoom da página).
  if (e.ctrlKey || e.metaKey || e.altKey) return null
  const byKey = BY_KEY[e.key]
  if (byKey) return byKey
  // R gira para a direita e Shift+R para a esquerda; só o Shift decide (com Caps Lock "r" vira "R").
  if (e.key.toLowerCase() === 'r' || e.code === 'KeyR') return e.shiftKey ? 'rotateLeft' : 'rotateRight'
  return (e.code && BY_CODE[e.code]) || null
}
