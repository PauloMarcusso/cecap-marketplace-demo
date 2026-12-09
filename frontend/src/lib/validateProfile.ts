import type { FormError } from './apiError'
import { PHONE_MESSAGE, validPhone } from './phone'

// Mesmos limites do backend (validateName, validateComplement), contados em code points.
export const NAME_MIN = 2
export const NAME_MAX = 80
export const COMPLEMENT_MAX = 100

interface ProfileFields { name: string; phone: string; whatsapp: string; complement: string }

// Aviso do app antes de enviar o cadastro: cada envio recusado gasta uma das tentativas por hora
// do limite de cadastro. Devolve a primeira recusa no formato da API, para aparecer junto do campo.
// Quem decide é a API; o resto (e-mail, CEP, senha) fica com ela e com a validação do navegador.
export function validateRegister(v: ProfileFields): FormError | null {
  const nameLength = [...v.name.trim()].length
  if (nameLength < NAME_MIN || nameLength > NAME_MAX)
    return { field: 'name', message: `O nome precisa ter de ${NAME_MIN} a ${NAME_MAX} caracteres.` }
  if (!validPhone(v.phone)) return { field: 'phone', message: PHONE_MESSAGE }
  if (v.whatsapp.trim() && !validPhone(v.whatsapp)) return { field: 'whatsapp', message: PHONE_MESSAGE }
  if ([...v.complement.trim()].length > COMPLEMENT_MAX)
    return { field: 'complement', message: `O complemento pode ter até ${COMPLEMENT_MAX} caracteres.` }
  return null
}

// Cadastro sem as duas caixas marcadas nem chega à API (a API recusa do mesmo jeito: `terms` e `age`).
export function validateAcceptance(terms: boolean, age: boolean): FormError | null {
  if (!terms) return { field: 'terms', message: 'Aceite os Termos de uso e a Política de privacidade para criar a conta.' }
  if (!age) return { field: 'age', message: 'Confirme que você tem 18 anos ou mais.' }
  return null
}
