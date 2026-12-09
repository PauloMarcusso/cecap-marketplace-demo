import { skeletonCounts } from '../ui'

test('primeira carga: linhas cheias em 2, 3 e 4 colunas', () => {
  expect(skeletonCounts(0, 2)).toEqual({ 2: 4, 3: 6, 4: 8 })
})

test('carregar mais: fecha a linha em que a lista termina e acrescenta uma linha', () => {
  // 20 itens: linha completa em 2 e 4 colunas; em 3 colunas sobram 2 na última linha.
  expect(skeletonCounts(20, 1)).toEqual({ 2: 2, 3: 4, 4: 4 })
  expect(skeletonCounts(7, 1)).toEqual({ 2: 3, 3: 5, 4: 5 })
})

test('com qualquer quantidade carregada, itens + esqueletos fecham linhas cheias', () => {
  for (let loaded = 0; loaded < 30; loaded++) {
    const counts = skeletonCounts(loaded, 1)
    for (const cols of [2, 3, 4] as const) expect((loaded + counts[cols]) % cols).toBe(0)
  }
})
