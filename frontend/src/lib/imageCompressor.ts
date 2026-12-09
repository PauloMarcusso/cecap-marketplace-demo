import { clampAdjust, containScale, displaySize, drawParams, FRAME_4_3, rotatedSize, type Frame, type PhotoAdjust } from './photoFrame'

export const MAX_PHOTO_BYTES = 1024 * 1024
export const MAX_DIMENSION = 1600

export function fitWithin(width: number, height: number, max: number) {
  if (width <= max && height <= max) return { width, height }
  const ratio = Math.min(max / width, max / height)
  return { width: Math.round(width * ratio), height: Math.round(height * ratio) }
}

// Redimensiona para no máximo 1600 px e baixa a qualidade JPEG até ficar < 1 MB.
export async function compressImage(file: File): Promise<File> {
  const bitmap = await createImageBitmap(file)
  const { width, height } = fitWithin(bitmap.width, bitmap.height, MAX_DIMENSION)
  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  const ctx = canvas.getContext('2d')!
  ctx.fillStyle = '#fff' // JPEG não tem alpha: sem fundo, PNG transparente viraria preto
  ctx.fillRect(0, 0, width, height)
  ctx.drawImage(bitmap, 0, 0, width, height)
  bitmap.close()

  return canvasToJpeg(canvas, file.name)
}

// Baixa a qualidade JPEG até o arquivo ficar < 1 MB. O canvas já não carrega metadados (EXIF etc.).
async function canvasToJpeg(canvas: HTMLCanvasElement, originalName: string): Promise<File> {
  for (const quality of [0.85, 0.75, 0.65, 0.5, 0.4]) {
    const blob = await new Promise<Blob | null>(res => canvas.toBlob(res, 'image/jpeg', quality))
    if (blob && blob.size < MAX_PHOTO_BYTES) {
      return new File([blob], originalName.replace(/\.\w+$/, '') + '.jpg', { type: 'image/jpeg' })
    }
  }
  throw new Error('Não foi possível reduzir a foto para menos de 1 MB.')
}

const BLUR_W = 32 // o desfoque vem de reduzir a foto a 32x24 e ampliar: funciona em qualquer navegador
const BLUR_H = 24 // (inclusive Safari do iPhone, onde ctx.filter não é confiável)
const BLUR_DIM = 0.15 // leve escurecimento do fundo, para a foto da frente se destacar

const BLUR_MID = 256 // passo intermediário: sem mipmap (Safari do iPhone), reduzir 12 MP direto a 32x24 sai ruidoso

// Foto pequena e desfocada por bitmap e rotação: a prévia repinta a cada movimento do ponteiro.
const blurCache = new WeakMap<ImageBitmap, Map<number, HTMLCanvasElement>>()

function blurredSmall(bitmap: ImageBitmap, rotation: number): HTMLCanvasElement | null {
  const cached = blurCache.get(bitmap)?.get(rotation)
  if (cached) return cached
  const small = document.createElement('canvas')
  small.width = BLUR_W
  small.height = BLUR_H
  const sctx = small.getContext('2d')
  if (!sctx) return null
  const r = rotatedSize(bitmap.width, bitmap.height, rotation)
  sctx.imageSmoothingEnabled = true
  sctx.imageSmoothingQuality = 'high'
  // Primeiro passo: foto girada reduzida a ~256 px no lado maior (se já for menor, vai direto).
  let source: CanvasImageSource = bitmap
  let srcW = bitmap.width
  let srcH = bitmap.height
  let rot = rotation
  const k = Math.min(1, BLUR_MID / Math.max(r.width, r.height))
  if (k < 1) {
    const mid = document.createElement('canvas')
    mid.width = Math.max(1, Math.round(r.width * k))
    mid.height = Math.max(1, Math.round(r.height * k))
    const mctx = mid.getContext('2d')
    if (mctx) {
      mctx.imageSmoothingEnabled = true
      mctx.imageSmoothingQuality = 'high'
      mctx.translate(mid.width / 2, mid.height / 2)
      mctx.rotate((rotation * Math.PI) / 180)
      mctx.scale(k, k)
      mctx.drawImage(bitmap, -bitmap.width / 2, -bitmap.height / 2)
      mctx.setTransform(1, 0, 0, 1, 0, 0)
      source = mid
      srcW = mid.width
      srcH = mid.height
      rot = 0
    }
  }
  const rs = rotatedSize(srcW, srcH, rot)
  const s = Math.max(BLUR_W / rs.width, BLUR_H / rs.height)
  sctx.translate(BLUR_W / 2, BLUR_H / 2)
  sctx.rotate((rot * Math.PI) / 180)
  sctx.scale(s, s)
  sctx.drawImage(source, -srcW / 2, -srcH / 2)
  sctx.setTransform(1, 0, 0, 1, 0, 0)
  let byRotation = blurCache.get(bitmap)
  if (!byRotation) blurCache.set(bitmap, (byRotation = new Map()))
  byRotation.set(rotation, small)
  return small
}

// Fundo das sobras: a própria foto (girada), ampliada até cobrir a moldura inteira, desfocada.
function paintBlurredBackground(
  ctx: CanvasRenderingContext2D, bitmap: ImageBitmap, rotation: number, outW: number, outH: number,
) {
  const small = blurredSmall(bitmap, rotation)
  ctx.imageSmoothingEnabled = true
  ctx.imageSmoothingQuality = 'high'
  if (small) {
    ctx.drawImage(small, 0, 0, outW, outH)
  } else {
    // Sem contexto no canvas pequeno (raro): sem desfoque, mas a foto girada cobre a moldura, nunca barra lisa.
    const r = rotatedSize(bitmap.width, bitmap.height, rotation)
    const s = Math.max(outW / r.width, outH / r.height)
    ctx.translate(outW / 2, outH / 2)
    ctx.rotate((rotation * Math.PI) / 180)
    ctx.scale(s, s)
    ctx.drawImage(bitmap, -bitmap.width / 2, -bitmap.height / 2)
    ctx.setTransform(1, 0, 0, 1, 0, 0)
  }
  ctx.fillStyle = `rgba(0,0,0,${BLUR_DIM})`
  ctx.fillRect(0, 0, outW, outH)
}

// Desenha a foto com o ajuste (giro, zoom, deslocamento) em um canvas de outW x outH. Onde a foto não
// cobre a moldura, o fundo é a própria foto desfocada (nunca uma cor lisa). Usado na prévia do editor
// e na imagem final.
export function paintAdjusted(
  ctx: CanvasRenderingContext2D, bitmap: ImageBitmap, adjust: PhotoAdjust, outW: number, outH: number, f: Frame = FRAME_4_3,
) {
  ctx.setTransform(1, 0, 0, 1, 0, 0)
  const d = displaySize(bitmap.width, bitmap.height, adjust, f)
  const covers = d.width >= f.w - 1e-6 && d.height >= f.h - 1e-6
    && Math.abs(adjust.x) <= (d.width - f.w) / 2 + 1e-6 && Math.abs(adjust.y) <= (d.height - f.h) / 2 + 1e-6
  if (!covers) paintBlurredBackground(ctx, bitmap, adjust.rotation, outW, outH)
  const { cx, cy, scale } = drawParams(bitmap.width, bitmap.height, adjust, outW, outH, f)
  ctx.translate(cx, cy)
  ctx.rotate((adjust.rotation * Math.PI) / 180)
  ctx.scale(scale, scale)
  ctx.drawImage(bitmap, -bitmap.width / 2, -bitmap.height / 2)
  ctx.setTransform(1, 0, 0, 1, 0, 0)
}

// Imagem final do ajuste: moldura (4:3 ou a do banner) no limite de dimensão e de tamanho da compressão normal
// (uma única passagem pelo canvas, sem comprimir duas vezes).
export async function renderAdjustedImage(file: File, adjust: PhotoAdjust, f: Frame = FRAME_4_3): Promise<File> {
  const bitmap = await createImageBitmap(file)
  try {
    const canvas = document.createElement('canvas')
    const clamped = clampAdjust(bitmap.width, bitmap.height, adjust, f)
    // 4:3 sem passar de 1600 px e sem ampliar além da resolução da origem (escala 1 = pixel da foto):
    // com zoom, a moldura mostra só um recorte da foto, então a largura nativa encolhe na mesma razão.
    const native = f.w / (containScale(bitmap.width, bitmap.height, clamped.rotation, f) * clamped.zoom)
    canvas.width = Math.max(1, Math.round(Math.min(MAX_DIMENSION, native)))
    canvas.height = Math.max(1, Math.round(canvas.width * f.h / f.w))
    paintAdjusted(canvas.getContext('2d')!, bitmap, clamped, canvas.width, canvas.height, f)
    return await canvasToJpeg(canvas, file.name)
  } finally {
    bitmap.close()
  }
}
