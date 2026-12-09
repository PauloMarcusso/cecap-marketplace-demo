import { focusRing, photoAdjustButton, photoRemoveButton, photoTile } from '../lib/ui'
import { useEffect, useRef, useState, type ChangeEvent } from 'react'
import { compressImage } from '../lib/imageCompressor'
import PhotoEditor from './PhotoEditor'
import { FRAME_4_3, type Frame } from '../lib/photoFrame'

interface Props {
  files: File[]
  onChange: (files: File[]) => void
  max?: number
  // Limite do anúncio, citado no aviso; na edição, `max` é só o que ainda cabe.
  limit?: number
  // Moldura do "Ajustar" e onde a foto aparece (a foto de fundo do destaque usa a faixa do banner).
  frame?: Frame
  where?: string
  // Rótulo do botão de escolher foto (leitor de tela).
  addLabel?: string
}

export default function ImageUploader({ files, onChange, max = 6, limit = max, frame = FRAME_4_3, where, addLabel = 'Adicionar fotos' }: Props) {
  const inputRef = useRef<HTMLInputElement>(null)
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)
  const [previews, setPreviews] = useState<string[]>([])
  // Arquivo atual (comprimido ou ajustado) -> original escolhido. O editor sempre parte do original.
  const originals = useRef(new WeakMap<File, File>())
  const [editing, setEditing] = useState<{ index: number; original: File } | null>(null)

  // Efeito (e não useMemo) para as URLs sobreviverem ao ciclo montar/desmontar/montar do StrictMode.
  useEffect(() => {
    const urls = files.map(f => URL.createObjectURL(f))
    setPreviews(urls)
    return () => urls.forEach(u => URL.revokeObjectURL(u))
  }, [files])

  const handleSelect = async (e: ChangeEvent<HTMLInputElement>) => {
    const picked = Array.from(e.target.files ?? [])
    e.target.value = '' // permite escolher o mesmo arquivo de novo
    if (picked.length === 0) return
    const room = Math.max(0, max - files.length)
    setMessage(picked.length > room ? (limit === 1 ? 'Escolha uma foto só.' : `Máximo de ${limit} fotos.`) : '')
    const chosen = picked.slice(0, room)
    if (chosen.length === 0) return

    // Remover fica desligado enquanto comprime: `files` aqui é o da seleção, e um remove
    // no meio seria desfeito pelo onChange abaixo.
    setBusy(true)
    const results = await Promise.allSettled(chosen.map(compressImage))
    setBusy(false)
    const compressed = results.flatMap((r, i) => {
      if (r.status !== 'fulfilled') return []
      originals.current.set(r.value, chosen[i])
      return [r.value]
    })
    const failed = results.length - compressed.length
    if (compressed.length > 0) onChange([...files, ...compressed])
    if (failed > 0) {
      setMessage(m => [m, failed === 1 ? '1 foto não pôde ser processada.' : `${failed} fotos não puderam ser processadas.`]
        .filter(Boolean).join(' '))
    }
  }

  const remove = (index: number) => {
    setMessage('')
    onChange(files.filter((_, i) => i !== index))
  }

  // O resultado do editor já vem comprimido: não passa por compressImage de novo.
  const applyAdjust = (adjusted: File) => {
    if (!editing || !files[editing.index]) { setEditing(null); return }
    originals.current.set(adjusted, editing.original)
    onChange(files.map((f, i) => (i === editing.index ? adjusted : f)))
    setEditing(null)
  }

  return (
    <div>
      <div className="flex flex-wrap gap-3">
        {files.map((f, i) => (
          <div key={`${f.name}-${i}`} className={photoTile}>
            {previews[i] && <img src={previews[i]} alt={`Foto ${i + 1}`} className="w-full h-full object-cover" />}
            <button type="button" aria-label={`Ajustar foto ${i + 1}`} disabled={busy} onClick={() => setEditing({ index: i, original: originals.current.get(f) ?? f })}
              className={photoAdjustButton}>
              Ajustar
            </button>
            <button type="button" aria-label="Remover foto" disabled={busy} onClick={() => remove(i)}
              className={photoRemoveButton}>
              <svg aria-hidden="true" viewBox="0 0 24 24" className="h-3.5 w-3.5" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round"><path d="M6 6l12 12M18 6 6 18" /></svg>
            </button>
          </div>
        ))}
        {files.length < max && (
          <button type="button" disabled={busy} onClick={() => inputRef.current?.click()}
            className={`grid w-24 h-24 place-items-center rounded-control border-2 border-dashed border-line-strong bg-surface text-ink-muted transition-colors duration-fast hover:border-primary hover:bg-primary-light hover:text-primary disabled:opacity-50 ${focusRing}`}>
            {busy ? '…' : (
              <span className="flex flex-col items-center gap-1 text-xs font-medium">
                <svg aria-hidden="true" viewBox="0 0 24 24" className="h-6 w-6" fill="none" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M4 8h3l2-3h6l2 3h3v11H4z" /><circle cx="12" cy="13" r="3.5" />
                </svg>
                Adicionar
              </span>
            )}
          </button>
        )}
      </div>
      <input ref={inputRef} type="file" accept="image/*" multiple={max > 1} aria-label={addLabel}
        className="sr-only" onChange={handleSelect} />
      {editing && <PhotoEditor file={editing.original} frame={frame} where={where} onApply={applyAdjust} onCancel={() => setEditing(null)} />}
      {message && <p role="alert" className="text-sm text-danger mt-1">{message}</p>}
    </div>
  )
}
