import { DEFAULT_SCOPE, FEED_SCOPE_KEY, readFeedScope, saveFeedScope } from '../feedScope'

test('sem escolha guardada, o alcance é "Meu bairro"', () => {
  expect(DEFAULT_SCOPE).toBe('bairro')
  expect(readFeedScope()).toBe('bairro')
})

test('guarda e lê de volta a escolha feita no aparelho', () => {
  saveFeedScope('todos')
  expect(localStorage.getItem(FEED_SCOPE_KEY)).toBe('todos')
  expect(readFeedScope()).toBe('todos')
  saveFeedScope('vizinhos')
  expect(readFeedScope()).toBe('vizinhos')
})

test('valor inválido guardado volta ao padrão', () => {
  localStorage.setItem(FEED_SCOPE_KEY, 'cidade')
  expect(readFeedScope()).toBe('bairro')
})

test('armazenamento indisponível não quebra: leitura volta ao padrão e escrita é ignorada', () => {
  const get = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('bloqueado') })
  const set = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('bloqueado') })
  try {
    expect(readFeedScope()).toBe('bairro')
    expect(() => saveFeedScope('todos')).not.toThrow()
  } finally {
    get.mockRestore()
    set.mockRestore()
  }
})
