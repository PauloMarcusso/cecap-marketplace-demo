import { AxiosError, AxiosHeaders } from 'axios'
import { withRetry } from '../retry'

const httpError = (status: number) =>
  new AxiosError('x', 'ERR', undefined, undefined,
    { status, statusText: '', data: {}, headers: {}, config: { headers: new AxiosHeaders() } })

test('tenta de novo em erro 5xx/rede e devolve o resultado', async () => {
  const fn = vi.fn().mockRejectedValueOnce(httpError(503)).mockResolvedValueOnce('ok')
  await expect(withRetry(fn, { attempts: 3, delayMs: 0 })).resolves.toBe('ok')
  expect(fn).toHaveBeenCalledTimes(2)
})

test('não repete erro 4xx (validação)', async () => {
  const fn = vi.fn().mockRejectedValue(httpError(400))
  await expect(withRetry(fn, { attempts: 3, delayMs: 0 })).rejects.toBeInstanceOf(AxiosError)
  expect(fn).toHaveBeenCalledTimes(1)
})

test('desiste após o número de tentativas', async () => {
  const fn = vi.fn().mockRejectedValue(new Error('rede'))
  await expect(withRetry(fn, { attempts: 3, delayMs: 0 })).rejects.toThrow('rede')
  expect(fn).toHaveBeenCalledTimes(3)
})
