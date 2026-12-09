import { formatPhone, maskPhone, phoneForApi, validPhone } from '../phone'

test.each([
  ['11988887777', '(11) 98888-7777'],
  ['1133334444', '(11) 3333-4444'],
  ['(11) 98888-7777', '(11) 98888-7777'],
  ['5511988887777', '(11) 98888-7777'],
])('mostra "%s" como "%s"', (stored, shown) => {
  expect(formatPhone(stored)).toBe(shown)
})

test('valor antigo fora da regra aparece como foi gravado', () => {
  expect(formatPhone('99999-0000')).toBe('99999-0000')
})

test('DDD com 0 não vale', () => {
  expect(validPhone('01133334444')).toBe(false)
})

describe('phoneForApi', () => {
  it('telefone válido vai só com os dígitos', () => {
    expect(phoneForApi('(11) 97777-6666')).toBe('11977776666')
  })
  it('valor fora da regra vai como está, sem espaços nas pontas', () => {
    expect(phoneForApi(' 119999900001 ')).toBe('119999900001')
  })
})

describe('maskPhone', () => {
  it('digitar um dígito a mais não mexe no DDD 55 (RS)', () => {
    expect(maskPhone('(55) 98888-77771')).toBe('(55) 98888-7777')
  })
  it('cola com o 55 do país na frente e tira o prefixo', () => {
    expect(maskPhone('5511988887777')).toBe('(11) 98888-7777')
    expect(maskPhone('+55 11 98888-7777')).toBe('(11) 98888-7777')
  })
  it('cola com o 55 do país e o DDD 55', () => {
    expect(maskPhone('5555988887777')).toBe('(55) 98888-7777')
  })
  it('não tira o 55 quando o resto não é um telefone válido', () => {
    expect(maskPhone('550123456789')).toBe('(55) 01234-5678')
  })
  it('máscara parcial', () => {
    expect(maskPhone('119')).toBe('(11) 9')
    expect(maskPhone('')).toBe('')
  })
})
