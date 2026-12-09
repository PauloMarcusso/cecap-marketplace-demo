import { useState } from 'react'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import ImageUploader from '../ImageUploader'
import { compressImage } from '../../lib/imageCompressor'

vi.mock('../PhotoEditor', () => ({
  default: ({ file, onApply, onCancel }: { file: File; onApply: (f: File) => void; onCancel: () => void }) => (
    <div role="dialog">
      <span>editando {file.name}</span>
      <button onClick={() => onApply(new File(['y'], `ajustada-de-${file.name}`, { type: 'image/jpeg' }))}>Aplicar</button>
      <button onClick={onCancel}>Cancelar</button>
    </div>
  ),
}))
vi.mock('../../lib/imageCompressor', () => ({ compressImage: vi.fn(async (f: File) => f) }))

afterEach(() => { vi.mocked(compressImage).mockImplementation(async f => f) })

const img = (name: string) => new File(['x'], name, { type: 'image/png' })

test('limita a 6 fotos no total e avisa', async () => {
  const onChange = vi.fn()
  render(<ImageUploader files={[img('a.png'), img('b.png')]} onChange={onChange} />)

  await userEvent.upload(screen.getByLabelText('Adicionar fotos'),
    ['1', '2', '3', '4', '5', '6'].map(n => img(`${n}.png`)))

  expect(onChange).toHaveBeenCalledWith(expect.any(Array))
  expect(onChange.mock.calls[0][0]).toHaveLength(6)
  expect(screen.getByText('Máximo de 6 fotos.')).toBeInTheDocument()
})

test('com vagas restantes, o aviso cita o limite do anúncio', async () => {
  const onChange = vi.fn()
  render(<ImageUploader files={[]} onChange={onChange} max={2} limit={6} />)

  await userEvent.upload(screen.getByLabelText('Adicionar fotos'), ['1', '2', '3'].map(n => img(`${n}.png`)))

  expect(onChange.mock.calls[0][0]).toHaveLength(2)
  expect(screen.getByText('Máximo de 6 fotos.')).toBeInTheDocument()
})

test('remove uma foto', async () => {
  const onChange = vi.fn()
  render(<ImageUploader files={[img('a.png'), img('b.png')]} onChange={onChange} />)

  await userEvent.click(screen.getAllByRole('button', { name: 'Remover foto' })[0])

  expect(onChange.mock.calls[0][0].map((f: File) => f.name)).toEqual(['b.png'])
})

test('foto que falha não derruba o lote e o aviso diz quantas falharam', async () => {
  vi.mocked(compressImage).mockImplementation(async f => {
    if (f.name.startsWith('ruim')) throw new Error('quebrada')
    return f
  })
  const onChange = vi.fn()
  render(<ImageUploader files={[]} onChange={onChange} />)

  await userEvent.upload(screen.getByLabelText('Adicionar fotos'),
    [img('1.png'), img('ruim1.png'), img('2.png'), img('ruim2.png')])

  expect(onChange.mock.calls[0][0].map((f: File) => f.name)).toEqual(['1.png', '2.png'])
  expect(screen.getByRole('alert')).toHaveTextContent('2 fotos não puderam ser processadas.')
})

test('uma única falha usa o singular', async () => {
  vi.mocked(compressImage).mockRejectedValueOnce(new Error('quebrada'))
  const onChange = vi.fn()
  render(<ImageUploader files={[]} onChange={onChange} />)

  await userEvent.upload(screen.getByLabelText('Adicionar fotos'), [img('a.png')])

  expect(onChange).not.toHaveBeenCalled()
  expect(screen.getByRole('alert')).toHaveTextContent('1 foto não pôde ser processada.')
})

test('não deixa remover foto enquanto comprime', async () => {
  let finish!: () => void
  vi.mocked(compressImage).mockImplementationOnce(f => new Promise(res => { finish = () => res(f) }))
  const onChange = vi.fn()
  render(<ImageUploader files={[img('a.png')]} onChange={onChange} />)

  await userEvent.upload(screen.getByLabelText('Adicionar fotos'), [img('b.png')])
  expect(screen.getByRole('button', { name: 'Remover foto' })).toBeDisabled()

  finish()
  await vi.waitFor(() => expect(onChange).toHaveBeenCalled())
  expect(screen.getByRole('button', { name: 'Remover foto' })).toBeEnabled()
})

function Harness({ max, onChange }: { max?: number; onChange?: (f: File[]) => void }) {
  const [files, setFiles] = useState<File[]>([])
  return <ImageUploader files={files} max={max} onChange={f => { setFiles(f); onChange?.(f) }} />
}

const compressedAs = (suffix: string) =>
  vi.mocked(compressImage).mockImplementation(async f => new File(['c'], `${suffix}-${f.name}`, { type: 'image/jpeg' }))

test('Ajustar abre o editor com o original, aplicar troca o arquivo sem comprimir de novo', async () => {
  compressedAs('comp')
  const onChange = vi.fn()
  render(<Harness onChange={onChange} />)
  await userEvent.upload(screen.getByLabelText('Adicionar fotos'), [img('a.png'), img('b.png')])
  vi.mocked(compressImage).mockClear()

  await userEvent.click(screen.getByRole('button', { name: 'Ajustar foto 2' }))
  expect(screen.getByText('editando b.png')).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Aplicar' }))

  expect(compressImage).not.toHaveBeenCalled()
  expect(onChange.mock.lastCall![0].map((f: File) => f.name)).toEqual(['comp-a.png', 'ajustada-de-b.png'])
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('cancelar mantém a versão anterior e reabrir parte do original', async () => {
  compressedAs('comp')
  const onChange = vi.fn()
  render(<Harness onChange={onChange} />)
  await userEvent.upload(screen.getByLabelText('Adicionar fotos'), [img('a.png')])

  await userEvent.click(screen.getByRole('button', { name: 'Ajustar foto 1' }))
  await userEvent.click(screen.getByRole('button', { name: 'Cancelar' }))
  expect(onChange).toHaveBeenCalledTimes(1)

  await userEvent.click(screen.getByRole('button', { name: 'Ajustar foto 1' }))
  await userEvent.click(screen.getByRole('button', { name: 'Aplicar' }))
  await userEvent.click(screen.getByRole('button', { name: 'Ajustar foto 1' }))
  expect(screen.getByText('editando a.png')).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Cancelar' }))
  expect(onChange.mock.lastCall![0].map((f: File) => f.name)).toEqual(['ajustada-de-a.png'])
})

test('remover descarta a foto ajustada e libera as URLs; limite segue em max', async () => {
  const revoke = vi.spyOn(URL, 'revokeObjectURL')
  render(<Harness max={1} />)
  await userEvent.upload(screen.getByLabelText('Adicionar fotos'), [img('a.png')])
  await userEvent.click(screen.getByRole('button', { name: 'Ajustar foto 1' }))
  await userEvent.click(screen.getByRole('button', { name: 'Aplicar' }))
  expect(screen.queryByLabelText('Adicionar fotos')).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Adicionar' })).not.toBeInTheDocument()

  revoke.mockClear()
  await userEvent.click(screen.getByRole('button', { name: 'Remover foto' }))
  expect(revoke).toHaveBeenCalled()
  expect(screen.queryByRole('button', { name: /Ajustar foto/ })).not.toBeInTheDocument()
})
