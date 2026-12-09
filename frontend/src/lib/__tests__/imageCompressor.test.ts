import { fitWithin, paintAdjusted, renderAdjustedImage, MAX_PHOTO_BYTES } from '../imageCompressor'
import { initialAdjust, openingAdjust, FRAME_BANNER } from '../photoFrame'

test('mantém dimensões dentro do limite', () => {
  expect(fitWithin(800, 600, 1600)).toEqual({ width: 800, height: 600 })
})

test('reduz proporcionalmente pelo lado maior', () => {
  expect(fitWithin(4000, 3000, 1600)).toEqual({ width: 1600, height: 1200 })
  expect(fitWithin(3000, 4000, 1600)).toEqual({ width: 1200, height: 1600 })
})

describe('renderAdjustedImage', () => {
  const calls: string[] = []
  const fills: string[] = []
  let bitmap = { width: 1200, height: 1600, close: vi.fn() } // novo a cada teste: o desfoque guarda cache por bitmap
  let canvases: HTMLCanvasElement[] = []

  beforeEach(() => {
    calls.length = 0
    bitmap = { width: 1200, height: 1600, close: vi.fn() }
    canvases = []
    vi.stubGlobal('createImageBitmap', vi.fn(async () => bitmap))
    fills.length = 0
    const ctx = {
      set fillStyle(v: string) { fills.push(v) },
      setTransform: () => calls.push('reset'),
      fillRect: (...a: number[]) => calls.push(`fill ${a.join(',')}`),
      translate: (...a: number[]) => calls.push(`translate ${a.join(',')}`),
      rotate: (r: number) => calls.push(`rotate ${r.toFixed(3)}`),
      scale: (s: number) => calls.push(`scale ${s.toFixed(3)}`),
      drawImage: () => calls.push('draw'),
    }
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(function (this: HTMLCanvasElement) {
      canvases.push(this)
      return ctx as unknown as CanvasRenderingContext2D
    })
    vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation((cb, _t, q) => {
      cb(new Blob([new Uint8Array(q === 0.85 ? MAX_PHOTO_BYTES + 1 : 1000)], { type: 'image/jpeg' }))
    })
  })
  afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks() })

  test('foto vertical sem zoom: 1600x1200, foto inteira centrada, JPEG < 1 MB e bitmap liberado', async () => {
    const out = await renderAdjustedImage(new File(['x'], 'foto.png', { type: 'image/png' }), initialAdjust)
    expect(out.name).toBe('foto.jpg')
    expect(out.type).toBe('image/jpeg')
    expect(out.size).toBeLessThan(MAX_PHOTO_BYTES)
    expect(canvases[0].width).toBe(1600)
    expect(canvases[0].height).toBe(1200)
    expect(calls).toContain('translate 800,600')
    expect(calls).toContain('scale 0.750') // 1600 px de altura cabem em 1200
    expect(bitmap.close).toHaveBeenCalled()
  })

  test('banner 5:2: o enquadramento final usa a moldura do banner (1600x640, foto inteira cabe em 640 px de altura)', async () => {
    await renderAdjustedImage(new File(['x'], 'b.jpg'), initialAdjust, FRAME_BANNER)
    expect(canvases[0].width).toBe(1600)
    expect(canvases[0].height).toBe(640)
    expect(calls).toContain('translate 800,320')
    expect(calls).toContain('scale 0.400') // 1600 px de altura da foto em 640
  })

  test('foto vertical inteira: as sobras ficam com a própria foto desfocada, nunca o cinza', async () => {
    await renderAdjustedImage(new File(['x'], 'foto.jpg'), initialAdjust)
    expect(fills).not.toContain('#e5e7eb')
    // fundo: foto -> ~256 px -> 32x24 -> moldura; mais a foto da frente = 4 desenhos
    expect(calls.filter(c => c === 'draw')).toHaveLength(4)
    expect(canvases.some(c => c.width === 32 && c.height === 24)).toBe(true)
    expect([canvases[0].width, canvases[0].height]).toEqual([1600, 1200])
  })

  test('o desfoque reduz em passos (~256 px, depois 32x24) e guarda o canvas pequeno por bitmap e rotação', async () => {
    const big = { width: 3000, height: 4000, close: vi.fn() } as unknown as ImageBitmap
    const ctx = document.createElement('canvas').getContext('2d')!
    canvases.length = 0
    paintAdjusted(ctx, big, initialAdjust, 640, 480)
    const sizes = canvases.map(c => `${c.width}x${c.height}`)
    expect(sizes).toContain('192x256')
    expect(sizes).toContain('32x24')
    const before = document.createElement.bind(document)
    const created = vi.spyOn(document, 'createElement').mockImplementation(((t: string) => before(t)) as typeof document.createElement)
    paintAdjusted(ctx, big, initialAdjust, 640, 480)
    expect(created).not.toHaveBeenCalled() // mesmo bitmap e rotação: reaproveita
    paintAdjusted(ctx, big, { ...initialAdjust, rotation: 180 }, 640, 480)
    expect(created).toHaveBeenCalled() // outra rotação: refaz
  })

  test('sem contexto no canvas pequeno, o fundo é a própria foto ampliada para cobrir a moldura, nunca barra lisa', () => {
    const ctx = document.createElement('canvas').getContext('2d')!
    const base = vi.mocked(HTMLCanvasElement.prototype.getContext).getMockImplementation()!
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(function (this: HTMLCanvasElement, ...a: []) {
      return this.width === 32 && this.height === 24 ? null : (base as (...x: unknown[]) => unknown).call(this, ...a) as never
    })
    const big = { width: 1200, height: 1600, close: vi.fn() } as unknown as ImageBitmap
    calls.length = 0
    paintAdjusted(ctx, big, initialAdjust, 640, 480)
    expect(calls.filter(c => c === 'draw')).toHaveLength(2) // fundo (bitmap direto) + foto da frente
    expect(calls).toContain('translate 320,240')
    expect(calls).toContain('scale 0.533') // max(640/1200, 480/1600): cobre a moldura
    expect(calls.indexOf('scale 0.533')).toBeLessThan(calls.lastIndexOf('scale 0.300')) // fundo antes da foto
    expect(calls.some(c => c.startsWith('fill 0,0,640,480'))).toBe(true) // escurecimento
  })

  test('foto cobrindo a moldura não desenha fundo: só a foto', async () => {
    await renderAdjustedImage(new File(['x'], 'foto.jpg'), openingAdjust(1200, 1600))
    expect(calls.filter(c => c === 'draw')).toHaveLength(1)
    expect(fills).not.toContain('#e5e7eb')
  })

  test('foto girada 90° gira o contexto e usa o zoom e deslocamento pedidos', async () => {
    await renderAdjustedImage(new File(['x'], 'foto.jpg'), { rotation: 90, zoom: 2, x: 0.5, y: 0 })
    expect(calls).toContain('rotate 1.571')
    expect(canvases[0].width).toBe(800) // zoom 2 mostra metade da largura: 800 px de origem, sem esticar
    expect(calls.some(c => c.startsWith('translate 500,'))).toBe(true) // 400 + 0,5 * 200
    expect(calls).toContain('scale 1.000') // pixel da foto = pixel da saída
  })

  test('foto horizontal 4:3 sem ajuste usa escala 1 sobre 1600 px', async () => {
    bitmap.width = 1600
    bitmap.height = 1200
    await renderAdjustedImage(new File(['x'], 'h.jpg'), initialAdjust)
    expect(calls).toContain('scale 1.000')
    bitmap.width = 1200
    bitmap.height = 1600
  })

  test('foto pequena não é ampliada: 640x480 sai 640x480', async () => {
    bitmap.width = 640
    bitmap.height = 480
    await renderAdjustedImage(new File(['x'], 'p.jpg'), initialAdjust)
    expect([canvases[0].width, canvases[0].height]).toEqual([640, 480])
    expect(calls).toContain('scale 1.000')
    bitmap.width = 1200
    bitmap.height = 1600
  })

  test('foto vertical pequena não passa da resolução da origem', async () => {
    bitmap.width = 300
    bitmap.height = 400
    await renderAdjustedImage(new File(['x'], 'v.jpg'), initialAdjust)
    expect([canvases[0].width, canvases[0].height]).toEqual([533, 400])
    bitmap.width = 1200
    bitmap.height = 1600
  })

  test('com zoom 4 o recorte sai na resolução da origem, não esticado até 1600 px', async () => {
    await renderAdjustedImage(new File(['x'], 'z.jpg'), { rotation: 0, zoom: 4, x: 0, y: 0 })
    expect([canvases[0].width, canvases[0].height]).toEqual([533, 400]) // 1200x1600: 2133 de largura nativa, dividido por 4
  })

  test('falha em reduzir para < 1 MB devolve erro e ainda libera o bitmap', async () => {
    vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation(cb => cb(new Blob([new Uint8Array(MAX_PHOTO_BYTES + 1)])))
    await expect(renderAdjustedImage(new File(['x'], 'a.jpg'), initialAdjust)).rejects.toThrow('1 MB')
    expect(bitmap.close).toHaveBeenCalled()
  })
})
