import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import Button from '../components/Button'
import { buttonClass } from '../lib/ui'
import { authApi, startSession, type RegisterPayload } from '../api/auth'
import AddressForm, { type AddressValues } from '../components/AddressForm'
import Checkbox from '../components/Checkbox'
import FormField from '../components/FormField'
import NewPasswordFields from '../components/NewPasswordFields'
import { useFocusFirstInvalid } from '../hooks/useFocusFirstInvalid'
import { validateNewPassword } from '../lib/password'
import AccountSplit from '../components/AccountBenefits'
import Layout from '../components/Layout'
import { fieldMessage, generalError, toFormError, type FormError } from '../lib/apiError'
import { TERMS_VERSION } from '../lib/terms'
import { NAME_MAX, NAME_MIN, validateAcceptance, validateRegister } from '../lib/validateProfile'

type FormState = Omit<RegisterPayload, 'terms_version' | 'age_confirmed'> & AddressValues

// Campos do formulário: a recusa da API que aponta para um deles aparece junto dele; o resto
// (429, e-mail repetido, endereço incompleto) vai para a mensagem geral do fim do formulário.
const formFields = [
  'name', 'email', 'password', 'phone', 'whatsapp',
  'cep', 'street', 'number', 'complement', 'neighborhood', 'city', 'state', 'terms', 'age',
] as const

const emptyForm: FormState = {
  name: '', email: '', password: '', phone: '', whatsapp: '',
  cep: '', street: '', number: '', complement: '', neighborhood: '', city: '', state: '',
}

// Título de cada grupo do formulário.
const legendClass = 'mb-1 text-base font-semibold text-ink'

export default function RegisterPage() {
  const navigate = useNavigate()
  const [form, setForm] = useState<FormState>(emptyForm)
  const [terms, setTerms] = useState(false)
  const [age, setAge] = useState(false)
  const [confirm, setConfirm] = useState('')
  const [submitted, setSubmitted] = useState(false)
  const [error, setError] = useState<FormError | null>(null)
  const [submitting, setSubmitting] = useState(false)
  // Cada recusa local conta uma vez: depois de pintar os erros, o foco vai ao primeiro campo com erro.
  const { formRef, focusFirstInvalid } = useFocusFirstInvalid()

  const set = (field: keyof FormState, value: string) => setForm(f => ({ ...f, [field]: value }))

  const general = generalError(error, formFields)

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setSubmitted(true)
    const senha = validateNewPassword(form.password, confirm)
    const invalid = validateRegister(form) ?? validateAcceptance(terms, age)
    setError(invalid)
    if (invalid || senha.password || senha.confirmation) {
      focusFirstInvalid()
      return
    }
    setSubmitting(true)
    try {
      await startSession(await authApi.register({ ...form, terms_version: TERMS_VERSION, age_confirmed: age }))
    } catch (err) {
      setError(toFormError(err, 'Erro ao criar conta. Verifique os dados.'))
      setSubmitting(false)
      return
    }

    navigate('/', { replace: true })
  }

  const field = (label: string, key: keyof FormState, opts: { type?: string; required?: boolean; minLength?: number; maxLength?: number } = {}) => (
    <FormField label={label} name={key} value={form[key]} onChange={v => set(key, v)} type={opts.type}
      required={opts.required ?? true} minLength={opts.minLength} maxLength={opts.maxLength} error={fieldMessage(error, key)} />
  )

  return (
    <Layout width="leitura">
      <div className="mb-6 space-y-1">
        <h1 className="text-2xl sm:text-3xl font-bold text-ink">Criar conta</h1>
        <p className="text-base text-ink-muted">Leva dois minutos. Seu bairro vem do CEP.</p>
      </div>
      <AccountSplit>
      <form ref={formRef} onSubmit={handleSubmit} className="bg-surface rounded-card border border-line shadow-sm p-5 sm:p-6 space-y-4">
        {/* Grupos por tarefa: quem é, como falar com a pessoa, onde mora (o CEP define o bairro). */}
        <fieldset className="space-y-4">
          <legend className={legendClass}>Seus dados</legend>
          {field('Nome', 'name', { minLength: NAME_MIN, maxLength: NAME_MAX })}
          {field('E-mail', 'email', { type: 'email' })}
          <NewPasswordFields label="Senha" password={form.password} confirm={confirm} onPassword={v => set('password', v)}
            onConfirm={setConfirm} submitted={submitted} apiError={fieldMessage(error, 'password')} />
        </fieldset>
        <hr className="border-line" />
        <fieldset className="space-y-4">
          <legend className={legendClass}>Contato</legend>
          {field('Telefone', 'phone', { type: 'tel' })}
          {field('WhatsApp (opcional)', 'whatsapp', { type: 'tel', required: false })}
        </fieldset>
        <hr className="border-line" />
        <fieldset className="space-y-4">
          <legend className={legendClass}>Endereço</legend>
          <AddressForm values={form} onChange={set} error={error} />
        </fieldset>
        <hr className="border-line" />
        <div className="space-y-3">
          <Checkbox name="terms" checked={terms} onChange={setTerms} error={fieldMessage(error, 'terms')}>
            Li e aceito os{' '}
            <Link to="/termos" target="_blank" rel="noopener noreferrer" className="text-primary underline">Termos de uso</Link>
            {' '}e a{' '}
            <Link to="/privacidade" target="_blank" rel="noopener noreferrer" className="text-primary underline">Política de privacidade</Link>
          </Checkbox>
          <Checkbox name="age" checked={age} onChange={setAge} error={fieldMessage(error, 'age')}>
            Tenho 18 anos ou mais
          </Checkbox>
        </div>
        {general && <p role="alert" className="rounded-card border border-danger/25 bg-danger-light px-4 py-3 text-sm text-danger">{general}</p>}
        <Button type="submit" size="lg" loading={submitting} className="w-full">
          {submitting ? 'Criando...' : 'Criar conta'}
        </Button>
      </form>
      <p className="text-sm text-ink-muted text-center mt-5">
        Já tem conta? <Link to="/login" className={buttonClass('link')}>Entrar</Link>
      </p>
      </AccountSplit>
    </Layout>
  )
}
