import { useState, type FormEvent, type ReactNode } from 'react'
import type { Category, ContactVisibility, Listing, PricePeriod, PropertyType, Purpose } from '../api/types'
import { fieldMessage, generalError, type FormError } from '../lib/apiError'
import { PROPERTY_TYPE_LABEL, PURPOSE_LABEL, hasPeriod, neighborhoodLabel } from '../lib/format'
import { formatPhone, maskPhone } from '../lib/phone'
import { formatPriceInput, parsePrice, sanitizePriceInput, priceRequired, validateListing, TITLE_MAX, type ListingFormErrors, type ListingFormValues } from '../lib/validateListing'
import { useDesktop } from '../lib/useDesktop'
import { useAuthStore } from '../store/authStore'
import ListingCard from './ListingCard'
import { errorProps, hintClass, inputClass, inputClassSemMargem, labelClass } from '../lib/ui'
import Button from './Button'
import FormField, { FieldError } from './FormField'

interface Props {
  initial: ListingFormValues
  onSubmit: (values: ListingFormValues) => void
  submitLabel: string
  loading: boolean
  // Fotos, o primeiro bloco do formulário (a ordem segue a tarefa: fotos, categoria, título...).
  photos?: ReactNode
  // Primeira foto, para a prévia do card (a do anúncio ou a recém-escolhida).
  previewPhoto?: string
  // Recusa da API: a de um campo do formulário aparece junto dele, o resto no aviso geral.
  serverError?: FormError
}

// Campos do formulário que a API pode recusar; a recusa de outro vai para o aviso geral.
// Quem vê o contato: as duas opções da API, com o que cada uma quer dizer. "Todos" é o
// padrão e vem primeiro.
const VISIBILITY: { value: ContactVisibility; label: string; detail: string }[] = [
  { value: 'registered', label: 'Todos', detail: 'Mais alcance, de qualquer bairro (padrão).' },
  { value: 'neighborhood_only', label: 'Só do meu bairro', detail: 'Mais privacidade.' },
]

// Bloco do formulário: título, ajuda curta e os campos de uma parte da tarefa.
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

const FORM_FIELDS = ['title', 'price', 'period', 'purpose', 'property_type', 'contact', 'contact_phone', 'contact_whatsapp'] as const


export default function ListingForm({ initial, onSubmit, submitLabel, loading, photos, previewPhoto, serverError }: Props) {
  const user = useAuthStore(s => s.user)
  const desktop = useDesktop()
  // Telefone gravado como dígitos aparece mascarado; um valor antigo fora da regra fica como veio.
  const [values, setValues] = useState<ListingFormValues>(() => ({
    ...initial, contact_phone: formatPhone(initial.contact_phone), contact_whatsapp: formatPhone(initial.contact_whatsapp),
  }))
  const [errors, setErrors] = useState<ListingFormErrors>({})

  // Campos cuja recusa da API deixou de valer desde o último envio: o valor recusado mudou.
  // Esvazia a cada envio, porque a resposta dele traz a recusa nova (ou nenhuma).
  const [stale, setStale] = useState<ReadonlySet<string>>(new Set())
  const markStale = (...keys: string[]) => setStale(s => new Set([...s, ...keys]))

  const set = <K extends keyof ListingFormValues>(key: K, value: ListingFormValues[K]) => {
    if (values[key] === value) return
    setValues(v => ({ ...v, [key]: value }))
    markStale(key)
  }

  // As regras de preço e período mudam com a categoria: os erros anteriores sobre eles,
  // do app ou da API, deixam de valer.
  const changeCategory = (category: Category) => {
    // Sair de Imóveis esquece finalidade e tipo; o período só fica onde ainda vale.
    setValues(v => {
      const next = { ...v, category }
      if (category !== 'property') { next.purpose = ''; next.property_type = '' }
      if (!hasPeriod(next)) next.period = ''
      return next
    })
    markStale('category', 'price', 'period', 'purpose', 'property_type')
    setErrors({})
  }

  // Imóvel para venda não tem período: trocar a finalidade o esquece.
  const changePurpose = (purpose: Purpose | '') => {
    setValues(v => {
      const next = { ...v, purpose }
      if (!hasPeriod(next)) next.period = ''
      return next
    })
    markStale('purpose', 'period')
  }

  // Ao sair do campo o preço só ganha a forma "45,00": não é edição e não apaga a recusa.
  const formatPrice = () => setValues(v => ({ ...v, price: formatPriceInput(v.price) }))

  // O aviso do app sobre o campo vale mais que a recusa anterior da API, que pode ser do valor antigo.
  const serverStale = (name: keyof ListingFormErrors) => stale.has(name) ||
    (name === 'contact' && (stale.has('contact_phone') || stale.has('contact_whatsapp')))
  const messageFor = (name: keyof ListingFormErrors) =>
    errors[name] ?? (serverStale(name) ? undefined : fieldMessage(serverError, name))
  const general = generalError(serverError, FORM_FIELDS)

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    const errs = validateListing(values)
    setErrors(errs)
    if (Object.keys(errs).length > 0) return
    setStale(new Set())
    onSubmit(values)
  }

  const [createdAt] = useState(() => new Date().toISOString())
  const place = user ? neighborhoodLabel(user) : undefined
  const cityWide = user?.neighborhood_kind === 'cidade'
  const visibilityHelp = values.contact_visibility === 'registered'
    ? 'Qualquer pessoa com conta e e-mail confirmado vê seu contato, de qualquer bairro.'
    : place
      ? `Só ${cityWide ? 'moradores da cidade de' : 'moradores de'} ${cityWide ? user?.neighborhood_name : place} com conta veem seu contato.`
      : 'Só moradores do seu bairro, com conta, veem seu contato.'

  // Prévia do card como o feed o mostra, montada do que está digitado.
  const price = values.category === 'giveaway' ? undefined : parsePrice(values.price)
  const preview: Listing = {
    id: 'previa', user_id: user?.id ?? '', title: values.title.trim() || 'Título do anúncio',
    description: '', category: values.category, photos: previewPhoto ? [previewPhoto] : [],
    price: price !== undefined && !isNaN(price) ? price : undefined,
    period: hasPeriod(values) && values.period ? values.period : undefined,
    purpose: values.category === 'property' && values.purpose ? values.purpose : undefined,
    property_type: values.category === 'property' && values.property_type ? values.property_type : undefined,
    contact_visibility: values.contact_visibility, status: 'active', expires_at: '', created_at: createdAt,
    neighborhood_id: user?.neighborhood_id, neighborhood_name: user?.neighborhood_name ?? undefined,
    neighborhood_kind: user?.neighborhood_kind ?? undefined,
  }

  const titleId = 'anuncio-o-que'
  return (
    <div className="lg:grid lg:grid-cols-[minmax(0,40rem)_19rem] lg:gap-8 lg:justify-center lg:items-start">
      <form onSubmit={handleSubmit} noValidate className="space-y-4">
        {photos && (
          <Section id="anuncio-fotos" title="Fotos" hint="A primeira foto é a capa. Fotos com luz natural e o objeto inteiro chamam mais atenção.">
            {photos}
          </Section>
        )}
        <Section id={titleId} title="O que você está anunciando">
          <label className="block">
            <span className={labelClass}>Categoria</span>
            <select value={values.category} onChange={e => changeCategory(e.target.value as Category)} className={inputClass}>
              <option value="sale">Venda</option>
              <option value="giveaway">Desapego / Doação</option>
              <option value="service">Serviço</option>
              <option value="wanted">Procuro</option>
              <option value="rent">Aluguel</option>
              <option value="property">Imóveis</option>
            </select>
          </label>
          {values.category === 'property' && (
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="block">
                  <span className={labelClass}>Finalidade</span>
                  <select value={values.purpose} onChange={e => changePurpose(e.target.value as Purpose | '')} className={inputClass}
                    {...errorProps('purpose', messageFor('purpose'))}>
                    <option value="">Escolha a finalidade</option>
                    {(Object.keys(PURPOSE_LABEL) as Purpose[]).map(p => <option key={p} value={p}>{p === 'sale' ? 'Para venda' : 'Para aluguel'}</option>)}
                  </select>
                </label>
                <FieldError name="purpose" error={messageFor('purpose')} />
              </div>
              <div>
                <label className="block">
                  <span className={labelClass}>Tipo do imóvel</span>
                  <select value={values.property_type} onChange={e => set('property_type', e.target.value as PropertyType | '')} className={inputClass}
                    {...errorProps('property_type', messageFor('property_type'))}>
                    <option value="">Escolha o tipo</option>
                    {(Object.keys(PROPERTY_TYPE_LABEL) as PropertyType[]).map(t => <option key={t} value={t}>{PROPERTY_TYPE_LABEL[t]}</option>)}
                  </select>
                </label>
                <FieldError name="property_type" error={messageFor('property_type')} />
              </div>
            </div>
          )}
          <div>
            <label className="block">
              <span className={labelClass}>Título</span>
              <input value={values.title} onChange={e => set('title', e.target.value)} className={inputClass}
                {...errorProps('title', messageFor('title'))} />
            </label>
            <div className="mt-1.5 flex items-start justify-between gap-3 text-sm text-ink-muted">
              <p>Diga o que é, a marca e o estado. Ex.: Bicicleta aro 29 Caloi, pouco usada.</p>
              <p className="shrink-0 tabular-nums" aria-live="off">{[...values.title].length}/{TITLE_MAX}</p>
            </div>
            <FieldError name="title" error={messageFor('title')} />
          </div>
          {values.category !== 'giveaway' && (
            <div className={hasPeriod(values) ? 'grid gap-4 sm:grid-cols-2' : ''}>
              <div>
                <label htmlFor="anuncio-preco-valor" className={labelClass}>
                  {priceRequired(values.category) ? 'Preço (R$)' : 'Preço (R$, opcional)'}
                </label>
                {/* Texto, não number: aceita vírgula. O teclado decimal vem do inputMode. O "R$" fica fora
                    do rótulo, só para o olho (o rótulo já diz a moeda). */}
                <div className="relative mt-1.5">
                  <span aria-hidden="true" className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-base text-ink-muted">R$</span>
                  <input id="anuncio-preco-valor" type="text" inputMode="decimal" value={values.price} onChange={e => set('price', sanitizePriceInput(e.target.value))}
                    onBlur={formatPrice} className={`${inputClassSemMargem} pl-10 tabular-nums`}
                    {...errorProps('price', messageFor('price'))} />
                </div>
                <FieldError name="price" error={messageFor('price')} />
              </div>
              {hasPeriod(values) && (
                <div>
                  <label className="block">
                    <span className={labelClass}>Período</span>
                    <select value={values.period} onChange={e => set('period', e.target.value as PricePeriod | '')} className={inputClass}
                      {...errorProps('period', messageFor('period'))}>
                      <option value="">Escolha o período</option>
                      <option value="day">Por dia</option>
                      <option value="week">Por semana</option>
                      <option value="month">Por mês</option>
                    </select>
                  </label>
                  <FieldError name="period" error={messageFor('period')} />
                </div>
              )}
            </div>
          )}
          <label className="block">
            <span className={labelClass}>Descrição</span>
            <textarea value={values.description} onChange={e => set('description', e.target.value)} rows={5} className={inputClass} />
          </label>
        </Section>
        <Section id="anuncio-contato" title="Contato" hint="Informe ao menos um: telefone ou WhatsApp.">
          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="Telefone de contato" name="contact_phone" type="tel" value={values.contact_phone}
              onChange={v => set('contact_phone', maskPhone(v))} error={messageFor('contact_phone')} />
            {/* A recusa de "nenhum contato" fica junto do WhatsApp, o último dos dois campos. */}
            <FormField label="WhatsApp de contato" name="contact_whatsapp" type="tel" value={values.contact_whatsapp}
              onChange={v => set('contact_whatsapp', maskPhone(v))} error={messageFor('contact_whatsapp') ?? messageFor('contact')} />
          </div>
          <fieldset aria-describedby="visibilidade-ajuda">
            <legend className={labelClass}>Visibilidade do contato</legend>
            <div className="mt-1.5 grid gap-2 sm:grid-cols-2">
              {VISIBILITY.map(o => {
                const checked = values.contact_visibility === o.value
                return (
                  <label key={o.value}
                    className={`relative flex cursor-pointer gap-3 rounded-control border p-3 transition-colors duration-fast has-[:focus-visible]:outline has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-primary ${
                      checked ? 'border-primary bg-primary-light' : 'border-line-strong bg-surface hover:border-ink-muted'}`}>
                    <input type="radio" name="contact_visibility" value={o.value} checked={checked}
                      onChange={() => set('contact_visibility', o.value)} className="mt-0.5 h-5 w-5 shrink-0 accent-primary" />
                    <span className="space-y-0.5">
                      <span className="block text-sm font-semibold text-ink">{o.label}</span>
                      <span className="block text-sm text-ink-muted">{o.detail}</span>
                    </span>
                  </label>
                )
              })}
            </div>
            <p id="visibilidade-ajuda" className={hintClass}>{visibilityHelp}</p>
          </fieldset>
        </Section>
        {general && <p role="alert" className="rounded-card border border-danger/25 bg-danger-light px-4 py-3 text-sm text-danger">{general}</p>}
        <Button type="submit" size="lg" loading={loading} className="w-full">{submitLabel}</Button>
      </form>
      {/* Só montada no desktop (no celular não cria foto nem URL à toa); inert porque é só para olhar (o card é um link para um anúncio que ainda não existe). */}
      {desktop && (
        <aside aria-label="Prévia do anúncio" data-testid="previa" className="sticky top-24 space-y-3">
          <p className="text-sm font-medium text-ink-muted">Prévia no feed</p>
          <div inert aria-hidden="true"><ListingCard listing={preview} /></div>
          <p className="text-sm text-ink-muted">Assim seu anúncio aparece para os vizinhos. A prévia muda enquanto você digita.</p>
        </aside>
      )}
    </div>
  )
}
