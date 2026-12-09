import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { highlightsApi } from '../api/highlights'
import type { Highlight, HighlightKind, HighlightPriceNotice } from '../api/types'
import Button from '../components/Button'
import Checkbox from '../components/Checkbox'
import { FieldError } from '../components/FormField'
import ImageUploader from '../components/ImageUploader'
import Layout from '../components/Layout'
import { fieldMessage, generalError, toFormError, type FormError } from '../lib/apiError'
import {
  emptyHighlight, LIMITS, toFormValues, toHighlightInput, validateHighlight, type HighlightFormErrors, type HighlightFormValues,
} from '../lib/highlightForm'
import { FRAME_BANNER } from '../lib/photoFrame'
import { canPublish, publishRefusal } from '../lib/publish'
import { withRetry } from '../lib/retry'
import { buttonClass, errorProps, hintClass, inputClass, labelClass } from '../lib/ui'
import { neighborhoodLabel } from '../lib/format'
import { useAuthStore } from '../store/authStore'
import { toast } from '../store/toastStore'

const MY_HIGHLIGHTS = '/my-listings?secao=destaques'
const MAX_PAGE_PHOTOS = 6

// Campos do formulário que a API pode recusar; a recusa de outro vai para o aviso geral.
const FORM_FIELDS = ['kind', 'title', 'summary', 'location', 'ticket_price', 'description', 'link_url', 'starts_at', 'ends_at', 'show_from', 'banner_photo', 'photos', 'accept_rules'] as const

const KINDS: { value: HighlightKind; label: string; detail: string }[] = [
  { value: 'event', label: 'Evento', detail: 'Show, festa, feira: tem data, horário e local.' },
  { value: 'promo', label: 'Divulgação', detail: 'Comércio, serviço ou campanha: tem um texto curto e um período.' },
]

function Section({ id, title, hint, children }: { id: string; title: string; hint?: string; children: ReactNode }) {
  return (
    <section aria-labelledby={id} className="space-y-4 rounded-card border border-line bg-surface p-5 shadow-sm sm:p-6">
      <div className="space-y-1">
        <h2 id={id} className="text-lg font-semibold text-ink">{title}</h2>
        {hint && <p className="text-sm text-ink-muted">{hint}</p>}
      </div>
      {children}
    </section>
  )
}

function Field({ name, label, error, hint, children }: { name: string; label: string; error?: string; hint?: string; children: (props: object) => ReactNode }) {
  const describedBy = [hint ? `${name}-dica` : '', error ? `${name}-erro` : ''].filter(Boolean).join(' ')
  return (
    <div>
      <label htmlFor={`dest-${name}`} className={labelClass}>{label}</label>
      {children({ id: `dest-${name}`, ...errorProps(name, error), ...(describedBy ? { 'aria-describedby': describedBy } : {}) })}
      {hint && <p id={`${name}-dica`} className={hintClass}>{hint}</p>}
      <FieldError name={name} error={error} />
    </div>
  )
}

export default function HighlightFormPage() {
  const { id: editId } = useParams()
  const navigate = useNavigate()
  const user = useAuthStore(s => s.user)
  const [loaded, setLoaded] = useState<Highlight | null>(null)
  const [loadError, setLoadError] = useState(false)

  useEffect(() => {
    if (!editId) return
    let cancelled = false
    highlightsApi.get(editId).then(h => { if (!cancelled) setLoaded(h) }).catch(() => { if (!cancelled) setLoadError(true) })
    return () => { cancelled = true }
  }, [editId])

  const title = editId ? 'Editar destaque' : 'Divulgar no bairro'
  if (!canPublish(user)) {
    return (
      <Layout width="lista">
        <h1 className="text-2xl sm:text-3xl font-bold text-ink mb-6">{title}</h1>
        <p role="alert" className="max-w-xl rounded-card border border-warning-line bg-warning-light p-5 text-base text-warning">{publishRefusal(user)}</p>
      </Layout>
    )
  }
  if (editId && !loaded) {
    return (
      <Layout width="lista">
        <h1 className="text-2xl sm:text-3xl font-bold text-ink mb-6">{title}</h1>
        {loadError
          ? <p role="alert" className="text-danger">Não foi possível carregar o destaque. <Link to={MY_HIGHLIGHTS} className="underline">Voltar</Link></p>
          : <p role="status" className="text-ink-muted">Carregando...</p>}
      </Layout>
    )
  }
  if (loaded && (loaded.status === 'ended' || loaded.status === 'removed')) {
    return (
      <Layout width="lista">
        <h1 className="text-2xl sm:text-3xl font-bold text-ink mb-6">{title}</h1>
        <p role="alert" className="max-w-xl rounded-card border border-line bg-surface p-5">
          Este destaque foi {loaded.status === 'ended' ? 'encerrado' : 'tirado do ar'} e não pode mais ser editado.
        </p>
        <Link to={MY_HIGHLIGHTS} className={`${buttonClass('secondary')} mt-4`}>Meus destaques</Link>
      </Layout>
    )
  }
  return (
    <Layout width="lista">
      <h1 className="text-2xl sm:text-3xl font-bold text-ink mb-6 lg:max-w-[40rem] lg:mx-auto">{title}</h1>
      <HighlightForm existing={loaded} onDone={msg => { toast(msg); navigate(MY_HIGHLIGHTS) }} />
    </Layout>
  )
}

function HighlightForm({ existing, onDone }: { existing: Highlight | null; onDone: (message: string) => void }) {
  const user = useAuthStore(s => s.user)
  const approved = existing?.status === 'approved'
  const pending = existing?.status === 'pending' // aguardando aprovação: só salva as mudanças, sem reenviar nem aceitar de novo
  // Num aprovado com versão em revisão, o formulário parte da revisão (o que está para ser aprovado).
  const base = existing?.revision ?? existing
  const [values, setValues] = useState<HighlightFormValues>(() => (base ? toFormValues(base) : emptyHighlight('event')))
  const [errors, setErrors] = useState<HighlightFormErrors>({})
  const [serverError, setServerError] = useState<FormError>()
  const [accept, setAccept] = useState(false)
  const [acceptError, setAcceptError] = useState('')
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState<HighlightPriceNotice | null>(null)
  const [noticeFailed, setNoticeFailed] = useState(false)
  // O que já está no servidor (foto de fundo e fotos da página), atualizado a cada resposta.
  const [current, setCurrent] = useState<Highlight | null>(base)
  const [bannerFiles, setBannerFiles] = useState<File[]>([])
  const [photoFiles, setPhotoFiles] = useState<File[]>([])
  const [removed, setRemoved] = useState<string[]>([])
  // Id do rascunho criado por este formulário: um novo envio atualiza em vez de criar outro.
  const [savedId, setSavedId] = useState<string | null>(existing?.id ?? null)
  const formRef = useRef<HTMLFormElement>(null)
  const acceptRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    let cancelled = false
    highlightsApi.priceNotice().then(n => { if (!cancelled) setNotice(n) }).catch(() => { if (!cancelled) setNoticeFailed(true) })
    return () => { cancelled = true }
  }, [])

  const kind = values.kind
  const event = kind === 'event'
  const set = <K extends keyof HighlightFormValues>(key: K, value: HighlightFormValues[K]) => {
    setValues(v => ({ ...v, [key]: value }))
    setErrors(e => ({ ...e, [key]: undefined }))
    setServerError(s => (s?.field === key ? undefined : s))
  }
  const msg = (name: keyof HighlightFormErrors | 'photos') => errors[name as keyof HighlightFormErrors] ?? fieldMessage(serverError, name)
  const general = generalError(serverError, FORM_FIELDS)
  const place = user ? neighborhoodLabel(user) : undefined

  const keptPhotos = (current?.photos ?? []).filter(u => !removed.includes(u))
  const hasBanner = bannerFiles.length > 0 || !!current?.banner_photo
  const bannerUrl = current?.banner_photo ?? undefined
  const roomForPhotos = Math.max(0, MAX_PAGE_PHOTOS - keptPhotos.length)

  const focusFirstInvalid = () => setTimeout(() => formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus(), 0)

  const save = async (send: boolean) => {
    setServerError(undefined)
    const errs = validateHighlight(values)
    if ((send || approved) && !hasBanner) errs.banner_photo = 'Envie a foto de fundo do banner'
    setErrors(errs)
    if (Object.keys(errs).length > 0) { focusFirstInvalid(); return }
    if ((send || approved) && !accept) { setAcceptError('Marque que leu e aceita as regras de conteúdo patrocinado'); acceptRef.current?.querySelector('input')?.focus(); return }
    setBusy(true)
    let saved = current
    try {
      // Um aprovado editado vira a versão em revisão (a resposta é a revisão; as fotos vão pelo id dela).
      const input = { ...toHighlightInput(values), ...(approved ? { accept_rules: true } : {}) }
      if (savedId) {
        saved = await highlightsApi.update(savedId, input)
      } else {
        saved = await highlightsApi.create(input)
        setSavedId(saved.id)
      }
      setCurrent(saved)
    } catch (err) {
      setServerError(toFormError(err, 'Não foi possível salvar o destaque.'))
      focusFirstInvalid()
      setBusy(false)
      return
    }
    const target = saved.id
    const again = send ? 'Toque em "Enviar para aprovação" para tentar de novo.' : 'Toque em "Salvar rascunho" para tentar de novo.'
    try {
      if (bannerFiles.length > 0) {
        saved = await withRetry(() => highlightsApi.setBanner(target, bannerFiles[0]))
        setCurrent(saved)
        setBannerFiles([])
      }
    } catch (err) {
      setServerError({ field: 'banner_photo', message: `Destaque salvo, mas a foto de fundo não foi enviada${detail(err)}. ${again}` })
      setBusy(false)
      return
    }
    try {
      for (const url of removed) {
        const i = saved.photos.indexOf(url)
        if (i >= 0) saved = await highlightsApi.removePhoto(target, i, url)
      }
      setRemoved([])
      setCurrent(saved)
      if (photoFiles.length > 0) {
        saved = await withRetry(() => highlightsApi.addPhotos(target, photoFiles))
        setCurrent(saved)
        setPhotoFiles([])
      }
    } catch (err) {
      setServerError({ field: 'photos', message: `Destaque salvo, mas as fotos da página não foram enviadas${detail(err)}. ${again}` })
      setBusy(false)
      return
    }
    if (send && !approved) {
      try {
        await highlightsApi.submit(target, true)
      } catch (err) {
        setServerError(toFormError(err, 'Destaque salvo, mas não foi possível enviar para aprovação.'))
        setBusy(false)
        return
      }
    }
    setBusy(false)
    onDone(pending ? 'Alterações salvas; o pedido continua aguardando aprovação.' : send || approved ? 'Destaque enviado para aprovação.' : 'Rascunho salvo.')
  }

  const onSubmit = (e: FormEvent) => { e.preventDefault(); void save(!pending) }
  const waiting = !accept && !pending
  const sendLabel = pending ? 'Salvar alterações' : approved ? 'Enviar alterações para aprovação' : 'Enviar para aprovação'

  return (
    <form ref={formRef} onSubmit={onSubmit} noValidate className="space-y-4 lg:max-w-[40rem] lg:mx-auto">
      {approved && (
        <p className="rounded-card border border-line bg-primary-light p-4 text-sm text-ink">
          Este destaque está aprovado. As mudanças viram uma nova versão que precisa ser aprovada; até lá, a versão aprovada continua valendo.
        </p>
      )}
      {existing?.status === 'rejected' && existing.rejection_reason && (
        <p role="note" className="rounded-card border border-danger/25 bg-danger-light p-4 text-sm text-danger">
          Motivo da recusa: {existing.rejection_reason}
        </p>
      )}
      {place && <p className="text-sm text-ink-muted">Seu destaque aparece para {place} e os bairros vizinhos.</p>}

      <Section id="dest-tipo" title="O que você quer divulgar">
        {savedId ? (
          <p className="text-base text-ink">{KINDS.find(k => k.value === kind)?.label}. O tipo não muda depois de criado.</p>
        ) : (
          <fieldset>
            <legend className={labelClass}>Tipo de destaque</legend>
            <div className="mt-1.5 grid gap-2 sm:grid-cols-2">
              {KINDS.map(k => (
                <label key={k.value} className={`relative flex cursor-pointer gap-3 rounded-control border p-3 has-[:focus-visible]:outline has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-primary ${
                  kind === k.value ? 'border-primary bg-primary-light' : 'border-line-strong bg-surface hover:border-ink-muted'}`}>
                  <input type="radio" name="kind" value={k.value} checked={kind === k.value} onChange={() => { setValues(v => ({ ...v, kind: k.value })); setErrors({}); setServerError(undefined) }}
                    className="mt-0.5 h-5 w-5 shrink-0 accent-primary" />
                  <span className="space-y-0.5">
                    <span className="block text-sm font-semibold text-ink">{k.label}</span>
                    <span className="block text-sm text-ink-muted">{k.detail}</span>
                  </span>
                </label>
              ))}
            </div>
          </fieldset>
        )}
      </Section>

      <Section id="dest-conteudo" title="Conteúdo">
        <Field name="title" label="Título" error={msg('title')} hint={`${[...values.title].length}/${LIMITS.title}`}>
          {p => <input {...p} value={values.title} onChange={e => set('title', e.target.value)} className={inputClass} />}
        </Field>
        {!event && (
          <Field name="summary" label="Texto curto" error={msg('summary')} hint="Aparece no banner. Ex.: 20% de desconto em todo o cardápio até domingo.">
            {p => <input {...p} value={values.summary} onChange={e => set('summary', e.target.value)} className={inputClass} />}
          </Field>
        )}
        {event && (
          <>
            <Field name="location" label="Local" error={msg('location')}>
              {p => <input {...p} value={values.location} onChange={e => set('location', e.target.value)} className={inputClass} />}
            </Field>
            <Field name="ticket_price" label="Preço do ingresso (opcional)" error={msg('ticket_price')} hint='Texto livre. Ex.: "R$ 80" ou "Grátis".'>
              {p => <input {...p} value={values.ticket_price} onChange={e => set('ticket_price', e.target.value)} className={inputClass} />}
            </Field>
          </>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field name="starts_at" label={event ? 'Data e hora de início' : 'Início da divulgação'} error={msg('starts_at')}>
            {p => <input {...p} type="datetime-local" value={values.starts_at} onChange={e => set('starts_at', e.target.value)} className={inputClass} />}
          </Field>
          <Field name="ends_at" label={event ? 'Data e hora de fim (opcional)' : 'Fim da divulgação'} error={msg('ends_at')}
            hint={event ? 'Para festa de vários dias. O evento sai do ar no fim do último dia.' : undefined}>
            {p => <input {...p} type="datetime-local" value={values.ends_at} onChange={e => set('ends_at', e.target.value)} className={inputClass} />}
          </Field>
        </div>
        {event && (
          <Field name="show_from" label="Mostrar a partir de (opcional)" error={msg('show_from')} hint="O dia em que o banner começa a aparecer. Sem ele, aparece quando for aprovado.">
            {p => <input {...p} type="date" value={values.show_from} onChange={e => set('show_from', e.target.value)} className={inputClass} />}
          </Field>
        )}
        <Field name="description" label="Descrição (opcional)" error={msg('description')}>
          {p => <textarea {...p} rows={5} value={values.description} onChange={e => set('description', e.target.value)} className={inputClass} />}
        </Field>
        <Field name="link_url" label="Link" error={msg('link_url')} hint="Para onde o botão da página do destaque leva. Precisa começar com https://. O dono confere o destino ao aprovar.">
          {p => <input {...p} type="url" inputMode="url" value={values.link_url} onChange={e => set('link_url', e.target.value)} className={inputClass} />}
        </Field>
      </Section>

      <Section id="dest-fundo" title="Foto de fundo do banner" hint="O banner é uma faixa larga: o app escreve o título e os detalhes por cima da foto. Use Ajustar para escolher o enquadramento.">
        {bannerUrl && bannerFiles.length === 0 && (
          <img src={bannerUrl} alt="Foto de fundo atual" className="aspect-[5/2] w-full max-w-md rounded-control object-cover ring-1 ring-line" />
        )}
        <ImageUploader files={bannerFiles} onChange={setBannerFiles} max={1} limit={1} frame={FRAME_BANNER} where="no banner"
          addLabel="Adicionar foto de fundo" />
        <FieldError name="banner_photo" error={msg('banner_photo')} />
      </Section>

      <Section id="dest-fotos" title="Cartaz ou fotos da página (opcional)" hint="Aparecem na página do destaque, em qualquer formato. Até 6.">
        {keptPhotos.length > 0 && (
          <ul className="flex flex-wrap gap-3">
            {keptPhotos.map((u, i) => (
              <li key={u} className="relative h-24 w-24 overflow-hidden rounded-control bg-neutral-100 ring-1 ring-line">
                <img src={u} alt={`Foto da página ${i + 1}`} className="h-full w-full object-cover" />
                <button type="button" aria-label={`Remover foto da página ${i + 1}`} onClick={() => setRemoved(r => [...r, u])}
                  className="absolute right-1 top-1 grid h-8 w-8 place-items-center rounded-full bg-black/60 text-white focus-visible:outline focus-visible:outline-2 focus-visible:outline-white">
                  <span aria-hidden="true">×</span>
                </button>
              </li>
            ))}
          </ul>
        )}
        <ImageUploader files={photoFiles} onChange={setPhotoFiles} max={roomForPhotos} limit={MAX_PAGE_PHOTOS} addLabel="Adicionar fotos da página" />
        <FieldError name="photos" error={msg('photos')} />
      </Section>

      <Section id="dest-preco" title="Valor e regras">
        {notice ? (
          <p role="note" data-testid="aviso-preco" className="rounded-card border border-line bg-primary-light p-4 text-sm text-ink">{notice.text}</p>
        ) : noticeFailed ? (
          <p className="text-sm text-ink-muted">Não foi possível carregar o aviso de valor agora. Ele aparece de novo ao recarregar a página.</p>
        ) : (
          <p className="text-sm text-ink-muted" role="status">Carregando o aviso de valor...</p>
        )}
        {!pending && <div ref={acceptRef}>
          <Checkbox name="accept_rules" checked={accept} error={acceptError || msg('accept_rules')}
            onChange={v => { setAccept(v); if (v) setAcceptError(''); setServerError(s => (s?.field === 'accept_rules' ? undefined : s)) }}>
            Li e aceito as{' '}
            <Link to="/termos#9-conteudo-patrocinado-destaques" target="_blank" rel="noopener" className="underline">regras de conteúdo patrocinado</Link>
          </Checkbox>
        </div>}
      </Section>

      {general && <p role="alert" className="rounded-card border border-danger/25 bg-danger-light px-4 py-3 text-sm text-danger">{general}</p>}
      <div className="space-y-2">
        <div className="flex flex-col gap-3 sm:flex-row">
          <Button type="submit" size="lg" loading={busy} aria-disabled={waiting || undefined} aria-describedby={waiting ? 'enviar-ajuda' : undefined}
            className={`sm:flex-1 ${waiting ? 'opacity-60' : ''}`}>
            {busy ? (pending ? 'Salvando...' : 'Enviando...') : sendLabel}
          </Button>
          {!approved && !pending && (
            <Button type="button" variant="secondary" size="lg" disabled={busy} onClick={() => void save(false)} className="sm:flex-1">
              Salvar rascunho
            </Button>
          )}
        </div>
        {waiting && <p id="enviar-ajuda" className="text-sm text-ink-muted">Para enviar, marque &quot;Li e aceito as regras de conteúdo patrocinado&quot;.</p>}
      </div>
    </form>
  )
}

// Motivo curto da recusa de um envio de foto (ex.: "foto falsa"), para o aviso.
function detail(err: unknown): string {
  const m = toFormError(err, '').message
  return m ? ` (${m})` : ''
}
