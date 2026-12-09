import { validateRegister } from '../validateProfile'

const ok = { name: 'Ana', phone: '11999990000', whatsapp: '', complement: '' }

test('cadastro válido passa', () => {
  expect(validateRegister(ok)).toBeNull()
})

test.each([
  [{ name: ' A ' }, 'name'],
  [{ name: 'a'.repeat(81) }, 'name'],
  [{ phone: '999990000' }, 'phone'],
  [{ phone: '(011) 3333-4444' }, 'phone'],
  [{ whatsapp: '12345' }, 'whatsapp'],
  [{ complement: 'c'.repeat(101) }, 'complement'],
])('%o é recusado no campo %s', (patch, field) => {
  expect(validateRegister({ ...ok, ...patch })?.field).toBe(field)
})

test('nome com emoji conta cada emoji como um caractere, como o backend', () => {
  expect(validateRegister({ ...ok, name: '😀'.repeat(80) })).toBeNull()
})
