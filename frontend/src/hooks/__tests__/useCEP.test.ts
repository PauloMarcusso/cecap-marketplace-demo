import { renderHook, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { useCEP } from '../useCEP'
import { server } from '../../test/server'

test('retorna endereço para CEP válido (com ou sem máscara)', async () => {
  server.use(http.get('https://viacep.com.br/ws/07190000/json/', () =>
    HttpResponse.json({ cep: '07190-000', logradouro: 'Rua A', bairro: 'Cecap', localidade: 'Guarulhos', uf: 'SP' })))

  const { result } = renderHook(() => useCEP('07190-000'))

  await waitFor(() => expect(result.current.data?.bairro).toBe('Cecap'))
})

test('CEP incompleto não consulta o ViaCEP', async () => {
  const calls: string[] = []
  server.use(http.get('https://viacep.com.br/ws/*', ({ request }) => {
    calls.push(request.url)
    return HttpResponse.json({ erro: true })
  }))
  const { result } = renderHook(() => useCEP('0719'))
  await new Promise(r => setTimeout(r, 500))
  expect(result.current.data).toBeNull()
  expect(calls).toEqual([]) // lookupCEP engole erros, então o handler é quem prova que não houve fetch
})

test('encurtar o CEP durante a consulta zera o loading', () => {
  const { result, rerender } = renderHook(({ cep }) => useCEP(cep), { initialProps: { cep: '07190000' } })
  expect(result.current.loading).toBe(true) // debounce pendente

  rerender({ cep: '0719' })

  expect(result.current.loading).toBe(false)
  expect(result.current.data).toBeNull()
})

test('CEP inexistente retorna null', async () => {
  server.use(http.get('https://viacep.com.br/ws/99999999/json/', () => HttpResponse.json({ erro: true })))
  const { result } = renderHook(() => useCEP('99999999'))
  await waitFor(() => expect(result.current.loading).toBe(false))
  expect(result.current.data).toBeNull()
})
