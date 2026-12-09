import {
  clampAdjust, displaySize, drawParams, initialAdjust, moveBy, moveLimits, openingAdjust, rotate, zoomBy,
  MAX_ZOOM, FRAME_W, FRAME_H, FRAME_BANNER,
} from '../photoFrame'

// 1200x1600 (vertical), 1600x1200 (horizontal), 2000x1000 (panorâmica)
test('zoom mínimo mostra a foto inteira: vertical cabe pela altura, com faixas nas laterais', () => {
  const d = displaySize(1200, 1600, initialAdjust)
  expect(d.height).toBeCloseTo(FRAME_H)
  expect(d.width).toBeCloseTo(2.25)
})

test('foto horizontal 4:3 enche a moldura no zoom mínimo; panorâmica cabe pela largura', () => {
  const h = displaySize(1600, 1200, initialAdjust)
  expect(h.width).toBeCloseTo(FRAME_W)
  expect(h.height).toBeCloseTo(FRAME_H)
  expect(displaySize(2000, 1000, initialAdjust).width).toBeCloseTo(FRAME_W)
})

test('abertura cobre a moldura e é centralizada: em pé, deitada, quadrada e girada', () => {
  for (const [w, h, rot] of [[1200, 1600, 0], [2000, 1000, 0], [1000, 1000, 0], [1600, 1200, 90], [1600, 1200, 0]] as const) {
    const a = openingAdjust(w, h, rot)
    const d = displaySize(w, h, a)
    expect(d.width).toBeGreaterThanOrEqual(FRAME_W - 1e-9)
    expect(d.height).toBeGreaterThanOrEqual(FRAME_H - 1e-9)
    expect(Math.min(d.width - FRAME_W, d.height - FRAME_H)).toBeCloseTo(0) // cobre sem sobrar nos dois eixos
    expect([a.rotation, a.x, a.y]).toEqual([rot, 0, 0])
  }
  expect(openingAdjust(1200, 1600).zoom).toBeCloseTo(4 / 2.25)
  expect(openingAdjust(1600, 1200).zoom).toBeCloseTo(1)
})

test('abertura de foto muito comprida para no zoom máximo', () => {
  expect(openingAdjust(10000, 1000).zoom).toBe(MAX_ZOOM)
})

test('girar 90° recomeça no enquadramento de abertura da foto girada', () => {
  const a = rotate(1600, 1200, { ...openingAdjust(1600, 1200), zoom: 2, x: 1 }, 1)
  expect(a).toEqual(openingAdjust(1600, 1200, 90))
  expect(a.zoom).toBeCloseTo(4 / 2.25)
  expect(rotate(1600, 1200, a, -1)).toEqual(openingAdjust(1600, 1200, 0))
  expect(rotate(1600, 1200, { ...initialAdjust, rotation: 270 }, 1).rotation).toBe(0)
  const d = displaySize(1600, 1200, a)
  expect(d.width).toBeCloseTo(FRAME_W)
  expect(d.height).toBeGreaterThan(FRAME_H)
})

test('cobrindo, o arrasto para quando a borda da foto encosta na borda da moldura', () => {
  const o = openingAdjust(1200, 1600) // 4 x 5,33
  expect(moveLimits(1200, 1600, o).x).toBeCloseTo(0)
  expect(moveLimits(1200, 1600, o).y).toBeCloseTo((16 / 3 - FRAME_H) / 2)
  const m = moveBy(1200, 1600, o, 99, -99)
  expect(m.x).toBeCloseTo(0)
  expect(m.y).toBeCloseTo(-(16 / 3 - FRAME_H) / 2)
  const z = zoomBy(1600, 1200, initialAdjust, 2)
  const lim = moveBy(1600, 1200, z, 99, -99)
  expect(lim.x).toBeCloseTo(2) // (8 - 4) / 2
  expect(lim.y).toBeCloseTo(-1.5) // (6 - 3) / 2
})

test('zoom mínimo: o eixo em que a foto é menor que a moldura não anda; o outro segue a borda', () => {
  // vertical 1200x1600 inteira: 2,25 x 3 -> nenhum eixo anda
  expect(moveLimits(1200, 1600, initialAdjust)).toEqual({ x: 0, y: 0 })
  // panorâmica 2000x1000 inteira: 4 x 2 -> nada anda; com zoom 1,5: 6 x 3
  expect(moveLimits(2000, 1000, initialAdjust)).toEqual({ x: 0, y: 0 })
  const l = moveLimits(2000, 1000, { rotation: 0, zoom: 1.5 })
  expect(l.x).toBeCloseTo(1)
  expect(l.y).toBeCloseTo(0) // 3 = altura da moldura
  const c = clampAdjust(1200, 1600, { ...initialAdjust, x: 5, y: -5 })
  expect([c.x, c.y]).toEqual([0, 0])
  const v = clampAdjust(1200, 1600, { ...initialAdjust, zoom: 2, x: 5, y: -5 }) // 4,5 x 6
  expect(v.x).toBeCloseTo(0.25)
  expect(v.y).toBeCloseTo(-1.5)
})

test('zoom mantém o deslocamento dentro dos novos limites', () => {
  const o = moveBy(1200, 1600, { ...openingAdjust(1200, 1600), zoom: 3 }, 99, 99)
  const out = zoomBy(1200, 1600, o, 1 / 3)
  const lim = moveLimits(1200, 1600, out)
  expect(Math.abs(out.x)).toBeLessThanOrEqual(lim.x + 1e-9)
  expect(Math.abs(out.y)).toBeLessThanOrEqual(lim.y + 1e-9)
})

test('zoom respeita o limite e o deslocamento acompanha', () => {
  expect(zoomBy(1600, 1200, initialAdjust, 100).zoom).toBe(MAX_ZOOM)
  expect(zoomBy(1600, 1200, initialAdjust, 0.1).zoom).toBe(1)
  const z = zoomBy(1600, 1200, { ...initialAdjust, zoom: 2, x: 1 }, 1.5)
  expect(z.x).toBeCloseTo(1.5)
  expect(zoomBy(1600, 1200, z, 0.5).x).toBeCloseTo(0.75)
})

test('parâmetros de desenho: foto centrada ocupa a escala contain', () => {
  const p = drawParams(1200, 1600, initialAdjust, 1600, 1200)
  expect(p.cx).toBe(800)
  expect(p.cy).toBe(600)
  expect(p.scale).toBeCloseTo(1200 / 1600)
  expect(drawParams(1600, 1200, { ...initialAdjust, zoom: 2, x: 1 }, 1600, 1200).cx).toBeCloseTo(1200)
})

// Moldura em faixa (foto de fundo do destaque): a foto de anúncio segue 4:3, a de fundo usa 5:2.
test('a moldura é parâmetro: a faixa 5:2 cobre a faixa e limita o deslocamento por ela', () => {
  const banner = FRAME_BANNER
  const open = openingAdjust(1600, 1200, 0, banner) // 4:3 deitada: cobre a largura da faixa, sobra altura
  const d = displaySize(1600, 1200, open, banner)
  expect(d.width).toBeCloseTo(banner.w)
  expect(d.height).toBeGreaterThan(banner.h)
  expect(moveLimits(1600, 1200, open, banner).y).toBeCloseTo((d.height - banner.h) / 2)
  // Na moldura 4:3 a mesma foto cabe inteira (nada a mover).
  expect(moveLimits(1600, 1200, openingAdjust(1600, 1200))).toEqual({ x: 0, y: 0 })
  expect(drawParams(1600, 1200, open, 1000, 400, banner).cx).toBeCloseTo(500)
})
