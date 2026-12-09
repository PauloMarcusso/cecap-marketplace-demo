import { renderHook } from '@testing-library/react'
import { useObjectUrl } from '../useObjectUrl'

describe('useObjectUrl', () => {
  let n = 0
  const revoked: string[] = []
  beforeEach(() => {
    n = 0
    revoked.length = 0
    URL.createObjectURL = vi.fn(() => `blob:${++n}`)
    URL.revokeObjectURL = vi.fn((u: string) => { revoked.push(u) })
  })

  it('ao trocar de arquivo nunca devolve a URL já revogada do anterior', () => {
    const a = new File(['a'], 'a.png')
    const b = new File(['b'], 'b.png')
    const seen: (string | undefined)[] = []
    const { rerender } = renderHook(({ f }) => {
      const u = useObjectUrl(f)
      seen.push(u)
      return u
    }, { initialProps: { f: a as File | undefined } })
    rerender({ f: b })
    expect(revoked).toContain('blob:1')
    expect(seen.at(-1)).toBe('blob:2')
    // Depois da troca nenhuma renderização traz a 'blob:1', já revogada.
    expect(seen.slice(seen.indexOf('blob:1') + 1)).not.toContain('blob:1')
  })

  it('sem arquivo devolve undefined e revoga a URL', () => {
    const { result, rerender } = renderHook(({ f }) => useObjectUrl(f), { initialProps: { f: new File(['a'], 'a.png') as File | undefined } })
    expect(result.current).toBe('blob:1')
    rerender({ f: undefined })
    expect(result.current).toBeUndefined()
    expect(revoked).toEqual(['blob:1'])
  })
})
