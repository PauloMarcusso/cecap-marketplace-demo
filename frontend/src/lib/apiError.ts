import { isAxiosError } from 'axios'

// Mensagem do backend ({"error": "..."}) quando houver; senão o fallback.
export function apiErrorMessage(err: unknown, fallback: string): string {
  if (isAxiosError(err) && typeof err.response?.data?.error === 'string') return err.response.data.error
  return fallback
}

// Campo do formulário a que o erro 400 do backend se refere ({"error": "...", "field": "name"}).
export function apiErrorField(err: unknown): string | undefined {
  if (isAxiosError(err) && typeof err.response?.data?.field === 'string') return err.response.data.field
  return undefined
}

// Erro de um formulário: a mensagem da API e, nos 400 de validação, o campo a que ela se refere.
export interface FormError { field?: string; message: string }

export function toFormError(err: unknown, fallback: string): FormError {
  return { field: apiErrorField(err), message: apiErrorMessage(err, fallback) }
}

// Mensagem que vai junto do campo `name`: só a do erro que aponta para ele.
export function fieldMessage(error: FormError | null | undefined, name: string): string | undefined {
  return error?.field === name ? error.message : undefined
}

// Mensagem que não pertence a nenhum campo do formulário (429, falha de rede, campo que a tela
// não tem): ela vai para o aviso geral; a de um campo, para junto dele.
export function generalError(error: FormError | null | undefined, fields: readonly string[]): string {
  return error && !fields.includes(error.field ?? '') ? error.message : ''
}
