import { passwordBytes, passwordRule, validateConfirmation, validatePassword } from '../password'

test.each([
  [7, 'recusa'], [8, 'aceita'], [72, 'aceita'], [73, 'recusa'],
])('%i caracteres ASCII: %s', (n, expected) => {
  const msg = validatePassword('a'.repeat(n))
  expect(msg === undefined ? 'aceita' : 'recusa').toBe(expected)
})

test('mensagens dos limites', () => {
  expect(validatePassword('a'.repeat(7))).toBe('A senha precisa ter ao menos 8 caracteres')
  expect(validatePassword('a'.repeat(73))).toBe('A senha pode ter no máximo 72 caracteres')
})

test('conta bytes UTF-8 como o servidor: 72 caracteres com um "ç" são 73 bytes e são recusados', () => {
  const s = 'a'.repeat(71) + 'ç'
  expect([...s].length).toBe(72)
  expect(passwordBytes(s)).toBe(73)
  expect(validatePassword(s)).toBeDefined()
  expect(validatePassword('a'.repeat(70) + 'ç')).toBeUndefined()
})

test('4 letras com acento já são 8 bytes', () => {
  expect(validatePassword('çççç')).toBeUndefined()
  expect(passwordRule('ççç')).toEqual({ minOk: false, maxOk: true })
})

test('confirmação diferente é recusada', () => {
  expect(validateConfirmation('abc', 'abc')).toBeUndefined()
  expect(validateConfirmation('abc', 'abd')).toBe('As senhas não são iguais')
})
