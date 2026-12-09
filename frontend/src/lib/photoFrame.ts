// Geometria do ajuste de foto: moldura (4:3 nas fotos de anúncio; faixa 5:2 na foto de fundo do
// destaque), rotação em passos de 90°, zoom e deslocamento. As unidades são as da moldura (4x3 ou
// 5x2). O deslocamento é o do centro da foto em relação ao centro da moldura, nessas unidades.
export interface Frame { w: number; h: number }
export const FRAME_4_3: Frame = { w: 4, h: 3 }
// Faixa do banner do destaque: a foto de fundo é enquadrada nesta proporção.
export const FRAME_BANNER: Frame = { w: 5, h: 2 }
export const FRAME_W = FRAME_4_3.w
export const FRAME_H = FRAME_4_3.h
export const MIN_ZOOM = 1 // foto inteira visível; as sobras da moldura ficam com a foto desfocada
export const MAX_ZOOM = 4
export const ZOOM_STEP = 1.25

export interface PhotoAdjust {
  rotation: 0 | 90 | 180 | 270
  zoom: number
  x: number
  y: number
}

// Ajuste neutro (foto inteira), usado só até a foto carregar. Ao abrir, vale openingAdjust.
export const initialAdjust: PhotoAdjust = { rotation: 0, zoom: MIN_ZOOM, x: 0, y: 0 }

export function rotatedSize(width: number, height: number, rotation: number) {
  return rotation % 180 === 0 ? { width, height } : { width: height, height: width }
}

// Escala (unidades da moldura por pixel da foto girada) que mostra a foto inteira.
export function containScale(width: number, height: number, rotation: number, f: Frame = FRAME_4_3) {
  const r = rotatedSize(width, height, rotation)
  return Math.min(f.w / r.width, f.h / r.height)
}

// Tamanho da foto já girada, na moldura, com o zoom atual.
export function displaySize(width: number, height: number, a: Pick<PhotoAdjust, 'rotation' | 'zoom'>, f: Frame = FRAME_4_3) {
  const r = rotatedSize(width, height, a.rotation)
  const s = containScale(width, height, a.rotation, f) * a.zoom
  return { width: r.width * s, height: r.height * s }
}

const clampNum = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))

// Enquadramento de abertura (e de volta ao desfazer, centralizar e girar): o zoom que cobre a moldura
// toda, centralizado. Em foto muito comprida o zoom máximo não cobre; a foto desfocada preenche o resto.
export function openingAdjust(width: number, height: number, rotation: PhotoAdjust['rotation'] = 0, f: Frame = FRAME_4_3): PhotoAdjust {
  const r = rotatedSize(width, height, rotation)
  const cover = Math.max(f.w / r.width, f.h / r.height) / containScale(width, height, rotation, f)
  return { rotation, zoom: clampNum(cover, MIN_ZOOM, MAX_ZOOM), x: 0, y: 0 }
}

// Até onde o centro da foto anda em cada eixo: no eixo em que a foto é maior que a moldura, até a borda
// dela encostar na borda da moldura; no eixo em que é menor, nada (fica centralizada).
export function moveLimits(width: number, height: number, a: Pick<PhotoAdjust, 'rotation' | 'zoom'>, f: Frame = FRAME_4_3) {
  const d = displaySize(width, height, a, f)
  return { x: Math.max(0, (d.width - f.w) / 2), y: Math.max(0, (d.height - f.h) / 2) }
}

export function clampAdjust(width: number, height: number, a: PhotoAdjust, f: Frame = FRAME_4_3): PhotoAdjust {
  const zoom = clampNum(a.zoom, MIN_ZOOM, MAX_ZOOM)
  const m = moveLimits(width, height, { rotation: a.rotation, zoom }, f)
  return { rotation: a.rotation, zoom, x: clampNum(a.x, -m.x, m.x) + 0, y: clampNum(a.y, -m.y, m.y) + 0 } // + 0 evita -0
}

export function rotate(width: number, height: number, a: PhotoAdjust, dir: 1 | -1, f: Frame = FRAME_4_3): PhotoAdjust {
  const rotation = ((a.rotation + dir * 90 + 360) % 360) as PhotoAdjust['rotation']
  return openingAdjust(width, height, rotation, f) // girar recomeça do enquadramento de abertura
}

export function zoomBy(width: number, height: number, a: PhotoAdjust, factor: number, f: Frame = FRAME_4_3): PhotoAdjust {
  const zoom = clampNum(a.zoom * factor, MIN_ZOOM, MAX_ZOOM)
  // O deslocamento acompanha o zoom para o ponto central da moldura continuar o mesmo.
  const k = zoom / a.zoom
  return clampAdjust(width, height, { ...a, zoom, x: a.x * k, y: a.y * k }, f)
}

export function moveBy(width: number, height: number, a: PhotoAdjust, dx: number, dy: number, f: Frame = FRAME_4_3): PhotoAdjust {
  return clampAdjust(width, height, { ...a, x: a.x + dx, y: a.y + dy }, f)
}

// Posição da foto (já girada) no canvas de saída outW x outH, para drawImage após rotacionar o contexto.
export function drawParams(width: number, height: number, a: PhotoAdjust, outW: number, outH: number, f: Frame = FRAME_4_3) {
  const unit = outW / f.w
  const s = containScale(width, height, a.rotation, f) * a.zoom * unit
  return { cx: outW / 2 + a.x * unit, cy: outH / 2 + a.y * unit, scale: s }
}
