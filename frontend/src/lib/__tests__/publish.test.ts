import { canPublish, publishRefusal } from '../publish'
import { makeMe } from '../../test/fixtures'

test('cadastro completo (sem recusa no /me) pode publicar', () => {
  expect(canPublish(makeMe())).toBe(true)
})

test('sem usuário não pode publicar', () => {
  expect(canPublish(null)).toBe(false)
  expect(publishRefusal(null)).toBe('Entre para anunciar')
})

test.each([
  'Informe seu nome para anunciar',
  'Confirme seu e-mail para anunciar',
  'Informe um telefone ou WhatsApp para anunciar',
  'Informe seu CEP para anunciar',
])('com a recusa "%s" do /me não pode publicar e mostra a recusa', refusal => {
  const me = makeMe({ publish_refusal: refusal })
  expect(canPublish(me)).toBe(false)
  expect(publishRefusal(me)).toBe(refusal)
})
