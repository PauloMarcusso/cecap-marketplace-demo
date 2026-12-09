// Regra da senha nova, espelho de validatePassword (backend/internal/service/auth_service.go):
// o servidor conta bytes UTF-8 (len em Go), não caracteres; o limite de 72 é o do bcrypt.
// A tela conta igual para não aceitar o que a API recusa. Quem decide continua sendo a API.
export const PASSWORD_MIN = 8
export const PASSWORD_MAX = 72

export function passwordBytes(p: string): number {
  return new TextEncoder().encode(p).length
}

export const passwordTooShort = `A senha precisa ter ao menos ${PASSWORD_MIN} caracteres`
export const passwordTooLong = `A senha pode ter no máximo ${PASSWORD_MAX} caracteres`
export const passwordMismatch = 'As senhas não são iguais'

/** Orientação mostrada junto ao campo, antes e durante a digitação. */
export const passwordGuidance = `De ${PASSWORD_MIN} a ${PASSWORD_MAX} caracteres. Letras com acento contam mais de um.`

export type PasswordRuleState = { minOk: boolean; maxOk: boolean }

export function passwordRule(p: string): PasswordRuleState {
  const n = passwordBytes(p)
  return { minOk: n >= PASSWORD_MIN, maxOk: n <= PASSWORD_MAX }
}

/** Recusa local da senha nova, ou undefined quando atende. */
export function validatePassword(p: string): string | undefined {
  const { minOk, maxOk } = passwordRule(p)
  if (!minOk) return passwordTooShort
  if (!maxOk) return passwordTooLong
  return undefined
}

/** Recusa local da confirmação, ou undefined quando é igual à senha. */
export function validateConfirmation(p: string, confirm: string): string | undefined {
  return p === confirm ? undefined : passwordMismatch
}

/** Recusas locais dos dois campos, para o formulário decidir se envia. */
export function validateNewPassword(password: string, confirm: string) {
  return { password: validatePassword(password), confirmation: validateConfirmation(password, confirm) }
}
