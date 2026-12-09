import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { isAxiosError } from 'axios'
import { listingsApi } from '../api/listings'
import type { Listing } from '../api/types'
import Layout from '../components/Layout'
import ImageUploader from '../components/ImageUploader'
import PhotoEditor from '../components/PhotoEditor'
import ListingForm from '../components/ListingForm'
import Button from '../components/Button'
import Skeleton from '../components/Skeleton'
import { buttonClass, photoAdjustButton, photoRemoveButton, photoTile, surfaceClass } from '../lib/ui'
import { neighborhoodLabel } from '../lib/format'
import { apiErrorMessage, toFormError, type FormError } from '../lib/apiError'
import { useObjectUrl } from '../lib/useObjectUrl'
import { withRetry } from '../lib/retry'
import { useAuthStore } from '../store/authStore'
import { formatPriceInput, toListingInput, type ListingFormValues } from '../lib/validateListing'

const MAX_PHOTOS = 6

// `key` reinicia o estado ao trocar de anúncio, para não mostrar o anterior.
export default function EditListingPage() {
  const { id = '' } = useParams()
  return <EditListing key={id} id={id} />
}

function EditListing({ id }: { id: string }) {
  const user = useAuthStore(s => s.user)
  const navigate = useNavigate()
  const [listing, setListing] = useState<Listing | null>(null)
  const [loadError, setLoadError] = useState('')
  const [loading, setLoading] = useState(false)
  const [serverError, setServerError] = useState<FormError>()
  const [photoError, setPhotoError] = useState('')
  // Uma operação de foto salva por vez: remover, baixar para ajustar ou enviar o ajuste.
  const [photoBusy, setPhotoBusy] = useState(false)
  const [editing, setEditing] = useState<{ index: number; url: string; file: File } | null>(null)
  const adjustButtons = useRef<(HTMLButtonElement | null)[]>([])
  // Posição cujo "Ajustar" recebe o foco quando o envio do ajuste termina (o botão fica
  // desabilitado durante o envio e perde o foco).
  const refocus = useRef<number | null>(null)
  const [newPhotos, setNewPhotos] = useState<File[]>([])
  const [moving, setMoving] = useState(false)
  const [moveError, setMoveError] = useState('')
  const [moved, setMoved] = useState('')
  const newFirst = useObjectUrl(newPhotos[0])

  useEffect(() => {
    let cancelled = false
    listingsApi.get(id)
      .then(l => { if (!cancelled) setListing(l) })
      .catch(err => { if (!cancelled) setLoadError(apiErrorMessage(err, 'Não foi possível carregar o anúncio.')) })
    return () => { cancelled = true }
  }, [id])

  const handleSubmit = async (values: ListingFormValues) => {
    setServerError(undefined)
    // As fotos do anúncio podem ter mudado (409) depois de escolher as novas.
    const free = listing ? MAX_PHOTOS - listing.photos.length : 0
    if (newPhotos.length > free) {
      setServerError({ message: `O anúncio já tem ${MAX_PHOTOS - free} fotos; o máximo é ${MAX_PHOTOS}. Tire ${newPhotos.length - free} das fotos novas.` })
      return
    }
    setLoading(true)
    try {
      await listingsApi.update(id, toListingInput(values))
    } catch (err) {
      setServerError(toFormError(err, 'Não foi possível salvar.'))
      setLoading(false)
      return
    }
    if (newPhotos.length > 0) {
      try {
        await withRetry(() => listingsApi.uploadPhotos(id, newPhotos))
      } catch {
        setServerError({ message: 'Alterações salvas, mas as fotos novas não foram enviadas. Toque em "Salvar alterações" para tentar de novo.' })
        setLoading(false)
        return
      }
    }
    navigate(`/listings/${id}`)
  }

  // Só as fotos são atualizadas aqui: o que o dono já digitou no formulário não se perde.
  // Num 409 (as fotos mudaram em outra tela), recarrega a lista para o dono ver a atual.
  const photoAction = async (run: () => Promise<Listing>, fallback: string) => {
    setPhotoError('')
    setPhotoBusy(true)
    try {
      const updated = await run()
      setListing(l => l && { ...l, photos: updated.photos })
    } catch (err) {
      setPhotoError(apiErrorMessage(err, fallback))
      if (isAxiosError(err) && err.response?.status === 409) {
        try {
          const fresh = await listingsApi.get(id)
          setListing(l => l && { ...l, photos: fresh.photos })
        } catch { /* mantém a mensagem do 409 */ }
      }
    } finally {
      setPhotoBusy(false)
    }
  }

  const removePhoto = (index: number) => {
    if (!listing) return
    void photoAction(() => listingsApi.removePhoto(id, index, listing.photos[index]), 'Não foi possível remover a foto.')
  }

  // O editor parte da foto publicada (a única cópia que existe depois de salvar).
  const openAdjust = async (index: number) => {
    if (!listing) return
    const url = listing.photos[index]
    setPhotoError('')
    setPhotoBusy(true)
    try {
      setEditing({ index, url, file: await listingsApi.downloadPhoto(url) })
    } catch {
      setPhotoError('Não foi possível abrir a foto para ajustar. Tente de novo.')
    } finally {
      setPhotoBusy(false)
    }
  }

  const applyAdjust = (adjusted: File) => {
    if (!editing) return
    const { index, url } = editing
    setEditing(null)
    refocus.current = index
    void photoAction(() => listingsApi.replacePhoto(id, index, url, adjusted), 'Não foi possível salvar o ajuste da foto.')
  }

  useEffect(() => {
    if (photoBusy || refocus.current === null) return
    adjustButtons.current[refocus.current]?.focus()
    refocus.current = null
  }, [photoBusy])

  // O anúncio não traz o id do bairro: compara por nome e tipo, como o app os mostra. A API é quem
  // decide (403 se o cadastro estiver incompleto) e quem lê o bairro atual do dono no banco.
  const move = async () => {
    setMoveError('')
    setMoved('')
    setMoving(true)
    try {
      const updated = await listingsApi.moveToMyNeighborhood(id)
      setListing(l => l && {
        ...l, neighborhood_id: updated.neighborhood_id,
        neighborhood_name: updated.neighborhood_name, neighborhood_kind: updated.neighborhood_kind,
      })
      setMoved(`Anúncio movido para ${neighborhoodLabel(updated) ?? 'seu bairro atual'}.`)
    } catch (err) {
      setMoveError(apiErrorMessage(err, 'Não foi possível mover o anúncio.'))
    } finally {
      setMoving(false)
    }
  }

  if (loadError) return (
    <Layout width="lista">
      <p role="alert" className={`${surfaceClass} mx-auto max-w-md px-6 py-10 text-center text-ink`}>{loadError}</p>
    </Layout>
  )
  if (!listing) return (
    <Layout width="lista">
      <div role="status" aria-label="Carregando o anúncio" className="mx-auto max-w-[40rem] space-y-4">
        <Skeleton className="h-9 w-1/2" />
        {[0, 1, 2].map(i => (
          <div key={i} className={`${surfaceClass} p-6 space-y-3`}>
            <Skeleton className="h-5 w-1/3" />
            <Skeleton className="h-11 w-full !rounded-control" />
            <Skeleton className="h-11 w-full !rounded-control" />
          </div>
        ))}
      </div>
    </Layout>
  )

  if (listing.user_id !== user?.id) {
    return (
      <Layout width="lista">
        <div className={`${surfaceClass} mx-auto max-w-md px-6 py-10 text-center space-y-4`}>
          <p role="alert" className="text-lg font-semibold text-ink">Este anúncio não é seu.</p>
          <Link to="/my-listings" className={buttonClass('secondary')}>Meus anúncios</Link>
        </div>
      </Layout>
    )
  }

  const initial: ListingFormValues = {
    title: listing.title, description: listing.description,
    price: listing.price != null ? formatPriceInput(String(listing.price)) : '', category: listing.category,
    period: listing.period ?? '', purpose: listing.purpose ?? '', property_type: listing.property_type ?? '',
    contact_phone: listing.contact_phone ?? '', contact_whatsapp: listing.contact_whatsapp ?? '',
    contact_visibility: listing.contact_visibility,
  }
  const listingPlace = neighborhoodLabel(listing)
  const myPlace = user ? neighborhoodLabel(user) : undefined
  // Pelo id, que não se repete entre cidades como o nome; sem id (resposta ou sessão antiga),
  // cai no rótulo.
  const differs = !!listingPlace && !!myPlace &&
    (listing.neighborhood_id && user?.neighborhood_id
      ? listing.neighborhood_id !== user.neighborhood_id
      : listingPlace !== myPlace)
  const room = Math.max(0, MAX_PHOTOS - listing.photos.length)

  return (
    <Layout width="lista">
      <h1 className="text-2xl sm:text-3xl font-bold text-ink mb-6 lg:max-w-[61rem] lg:mx-auto">Editar anúncio</h1>
      {(differs || moved || moveError) && (
        <section aria-labelledby="mover-titulo" className="mb-6 space-y-3 rounded-card border border-warning-line bg-warning-light p-5 lg:max-w-[61rem] lg:mx-auto">
          <h2 id="mover-titulo" className="font-semibold text-warning">Bairro do anúncio</h2>
          {differs && (
            <>
              <p className="text-sm text-ink">
                Este anúncio está em {listingPlace}. Seu bairro atual é {myPlace}.
              </p>
              <Button variant="secondary" size="sm" onClick={move} loading={moving}>
                {moving ? 'Movendo...' : 'Mover para meu bairro atual'}
              </Button>
            </>
          )}
          {moved && <p role="status" className="text-sm text-success">{moved}</p>}
          {moveError && <p role="alert" className="text-sm text-danger">{moveError}</p>}
        </section>
      )}
      <ListingForm initial={initial} onSubmit={handleSubmit} submitLabel={loading ? 'Salvando...' : 'Salvar alterações'}
        loading={loading || photoBusy} serverError={serverError}
        previewPhoto={listing.photos[0] ?? newFirst}
        photos={
          // Fotos salvas e novas na mesma fileira: o uploader entra como mais um item dela.
          <div className="flex flex-wrap items-start gap-3">
            {listing.photos.length > 0 && (
              <div className="contents">
                {/* Chave pela posição: trocar a foto (URL nova) mantém o botão, e o foco volta a ele. */}
                {listing.photos.map((url, i) => (
                  <div key={i} className={photoTile}>
                    <img src={url} alt={`Foto ${i + 1}`} className="w-full h-full object-cover" />
                    <button type="button" ref={el => { adjustButtons.current[i] = el }}
                      aria-label={`Ajustar foto salva ${i + 1}`} disabled={photoBusy || loading}
                      onClick={() => openAdjust(i)}
                      className={photoAdjustButton}>
                      Ajustar
                    </button>
                    <button type="button" aria-label={`Remover foto ${i + 1}`} disabled={photoBusy || loading}
                      onClick={() => removePhoto(i)}
                      className={photoRemoveButton}>
                      <svg aria-hidden="true" viewBox="0 0 24 24" className="h-3.5 w-3.5" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round"><path d="M6 6l12 12M18 6 6 18" /></svg>
                    </button>
                  </div>
                ))}
              </div>
            )}
            {photoError && <p role="alert" className="basis-full text-sm text-danger">{photoError}</p>}
            {editing && <PhotoEditor file={editing.file} onApply={applyAdjust} onCancel={() => setEditing(null)} />}
            {/* Com fotos novas escolhidas, o uploader fica mesmo sem vaga, para dar para tirá-las. */}
            {(room > 0 || newPhotos.length > 0) && <ImageUploader files={newPhotos} onChange={setNewPhotos} max={room} limit={MAX_PHOTOS} />}
          </div>
        } />
    </Layout>
  )
}
