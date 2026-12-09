import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { listingsApi } from '../api/listings'
import Layout from '../components/Layout'
import ImageUploader from '../components/ImageUploader'
import ListingForm from '../components/ListingForm'
import { toFormError, type FormError } from '../lib/apiError'
import { canPublish, publishRefusal } from '../lib/publish'
import { withRetry } from '../lib/retry'
import { useObjectUrl } from '../lib/useObjectUrl'
import { toListingInput, type ListingFormValues } from '../lib/validateListing'
import { useAuthStore } from '../store/authStore'

export default function CreateListingPage() {
  const navigate = useNavigate()
  const user = useAuthStore(s => s.user)
  const [loading, setLoading] = useState(false)
  const [serverError, setServerError] = useState<FormError>()
  const [photos, setPhotos] = useState<File[]>([])
  const firstPhoto = useObjectUrl(photos[0])
  // Depois que o anúncio existe, um novo envio só repete o upload (não duplica o anúncio).
  const [createdId, setCreatedId] = useState<string | null>(null)

  const initial: ListingFormValues = {
    title: '', description: '', price: '', category: 'sale', period: '', purpose: '', property_type: '',
    contact_phone: user?.phone ?? '', contact_whatsapp: user?.whatsapp ?? '', contact_visibility: 'registered',
  }

  const handleSubmit = async (values: ListingFormValues) => {
    setServerError(undefined)
    setLoading(true)
    let id = createdId
    if (!id) {
      try {
        id = (await listingsApi.create(toListingInput(values))).id
        setCreatedId(id)
      } catch (err) {
        setServerError(toFormError(err, 'Não foi possível publicar.'))
        setLoading(false)
        return
      }
    }
    if (photos.length > 0) {
      try {
        await withRetry(() => listingsApi.uploadPhotos(id, photos))
      } catch {
        setServerError({ message: 'Anúncio publicado, mas as fotos não foram enviadas. Toque em "Publicar anúncio" para tentar de novo.' })
        setLoading(false)
        return
      }
    }
    navigate(`/listings/${id}`)
  }

  if (!canPublish(user)) {
    return (
      <Layout width="lista">
        <h1 className="text-2xl sm:text-3xl font-bold text-ink mb-6">Novo anúncio</h1>
        <p role="alert" className="max-w-xl rounded-card border border-warning-line bg-warning-light p-5 text-base text-warning">{publishRefusal(user)}</p>
      </Layout>
    )
  }

  return (
    <Layout width="lista">
      <h1 className="text-2xl sm:text-3xl font-bold text-ink mb-6 lg:max-w-[61rem] lg:mx-auto">Novo anúncio</h1>
      <ListingForm initial={initial} onSubmit={handleSubmit} submitLabel={loading ? 'Publicando...' : 'Publicar anúncio'}
        loading={loading} serverError={serverError} previewPhoto={firstPhoto}
        photos={<ImageUploader files={photos} onChange={setPhotos} />} />
    </Layout>
  )
}
