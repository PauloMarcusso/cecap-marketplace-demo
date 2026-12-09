// Mesma regra do backend (canonicalPhone/validPhone): só os dígitos contam, 10 ou 11, e o 55 do
// país na frente (12 ou 13 dígitos) é aceito; nenhum DDD começa com 0. Quem decide é a API; aqui só se avisa antes.
function nationalDigits(text: string): string {
  const digits = text.replace(/\D/g, '')
  return (digits.length === 12 || digits.length === 13) && digits.startsWith('55') ? digits.slice(2) : digits
}

export function validPhone(text: string): boolean {
  const national = nationalDigits(text)
  return (national.length === 10 || national.length === 11) && !national.startsWith('0')
}

export const PHONE_MESSAGE = 'Informe o telefone com DDD (10 ou 11 dígitos).'

// Para mostrar: a API grava só os dígitos ("11988887777" → "(11) 98888-7777"). Um valor antigo
// fora da regra aparece como foi gravado.
export function formatPhone(text: string): string {
  if (!validPhone(text)) return text
  const n = nationalDigits(text)
  return `(${n.slice(0, 2)}) ${n.slice(2, -4)}-${n.slice(-4)}`
}

// Máscara ao digitar: "11988887777" → "(11) 98888-7777". Só os dígitos contam; o 55 do país colado
// na frente (12 ou 13 dígitos, e o resto um telefone válido, como em validPhone) cai fora e o que
// passa de 11 dígitos é cortado. 55 também é DDD (RS): o que já veio mascarado, "(55) ...", é
// digitação e não perde o DDD; só um texto colado sem a máscara perde o prefixo.
export function maskPhone(text: string): string {
  let d = text.replace(/\D/g, '')
  if ((d.length === 12 || d.length === 13) && d.startsWith('55') && !text.trim().startsWith('(') && validPhone(d.slice(2))) d = d.slice(2)
  d = d.slice(0, 11)
  if (d.length === 0) return ''
  if (d.length <= 2) return `(${d}`
  if (d.length <= 6) return `(${d.slice(0, 2)}) ${d.slice(2)}`
  const cut = d.length === 11 ? 7 : 6
  return `(${d.slice(0, 2)}) ${d.slice(2, cut)}-${d.slice(cut)}`
}

// Para enviar: telefone válido vai só com os dígitos, sem a máscara; um inválido vai como está (a API recusa).
export function phoneForApi(text: string): string {
  return validPhone(text) ? text.replace(/\D/g, '') : text.trim()
}
