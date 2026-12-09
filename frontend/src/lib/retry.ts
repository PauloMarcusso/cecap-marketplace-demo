import { isAxiosError } from 'axios'

// Repete falhas de rede/5xx com espera crescente. Erros 4xx são definitivos.
export async function withRetry<T>(fn: () => Promise<T>, { attempts = 3, delayMs = 1000 } = {}): Promise<T> {
  let lastError: unknown
  for (let i = 0; i < attempts; i++) {
    try {
      return await fn()
    } catch (err) {
      lastError = err
      const status = isAxiosError(err) ? err.response?.status : undefined
      if (status !== undefined && status < 500) throw err
      if (i < attempts - 1) await new Promise(r => setTimeout(r, delayMs * (i + 1)))
    }
  }
  throw lastError
}
