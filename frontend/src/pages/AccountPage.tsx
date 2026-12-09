import { useCallback, useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type ReactNode } from 'react'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import { authApi, refreshMe, type ProfilePayload } from '../api/auth'
import type { Me } from '../api/types'
import ChangeCepForm from '../components/ChangeCepForm'
import ChangeEmailForm from '../components/ChangeEmailForm'
import DeleteAccountForm, { ACCOUNT_DELETED } from '../components/DeleteAccountForm'
import Button from '../components/Button'
import FormField from '../components/FormField'
import NewPasswordFields from '../components/NewPasswordFields'
import { validateNewPassword } from '../lib/password'
import Layout from '../components/Layout'
import { useFocusFirstInvalid } from '../hooks/useFocusFirstInvalid'
import { useResendConfirmation } from '../hooks/useResendConfirmation'
import { fieldMessage, generalError, toFormError, type FormError } from '../lib/apiError'
import { formatCep, formatDate, neighborhoodLabel } from '../lib/format'
import { buttonClass, focusRing } from '../lib/ui'
import Badge from '../components/Badge'
import Skeleton from '../components/Skeleton'
import { formatPhone, maskPhone, phoneForApi } from '../lib/phone'
import { COMPLEMENT_MAX, NAME_MAX } from '../lib/validateProfile'
import { useAuthStore } from '../store/authStore'
import ConfirmDialog from '../components/ConfirmDialog'
import { toast } from '../store/toastStore'
import { UnsavedChangesContext, useReportDirty } from '../lib/unsavedChanges'

const cardClass = 'bg-surface rounded-card border border-line shadow-sm p-5 sm:p-6 space-y-4'

interface AccountTab { id: string; label: string; icon: string }

// Abas de Minha conta; cada uma tem endereço próprio (`?aba=`), como no painel admin.
// `icon` é o traço SVG (24×24) mostrado ao lado do nome, só decorativo.
const TABS: AccountTab[] = [
  { id: 'dados', label: 'Seus dados', icon: 'M20 21a8 8 0 0 0-16 0M12 13a4 4 0 1 0 0-8 4 4 0 0 0 0 8Z' },
  { id: 'seguranca', label: 'Segurança', icon: 'M6 11h12v10H6zM8.5 11V7.5a3.5 3.5 0 0 1 7 0V11' },
  { id: 'privacidade', label: 'Privacidade', icon: 'M12 3 4.5 6v5.5c0 4.5 3.2 8.2 7.5 9.5 4.3-1.3 7.5-5 7.5-9.5V6L12 3Z' },
]

// Título e descrição de cada painel.
const PANEL_INTRO: Record<string, { title: string; text: string }> = {
  dados: { title: 'Seus dados', text: 'Nome, contatos e endereço. O CEP define o seu bairro, que decide o feed "Meu bairro" e quem vê seus contatos.' },
  seguranca: { title: 'E-mail e senha', text: 'Como você entra na conta.' },
  privacidade: { title: 'Privacidade', text: 'Documentos e a opção de apagar sua conta.' },
}

// Título de um cartão da conta, com uma linha de explicação opcional.
function CardTitle({ id, as: Tag = 'h3', title, text }: { id?: string; as?: 'h2' | 'h3'; title: string; text?: string }) {
  return (
    <div className="space-y-1">
      <Tag id={id} className="text-lg font-semibold text-ink">{title}</Tag>
      {text && <p className="text-sm text-ink-muted">{text}</p>}
    </div>
  )
}

// Âncoras das versões antigas da página (`/account#apagar`...) levam à aba que hoje as tem.
const LEGACY_HASH: Record<string, string> = {
  perfil: 'dados', endereco: 'dados', 'email-senha': 'seguranca', apagar: 'privacidade',
}

// `?aba=` de antes de o endereço entrar em Seus dados.
const LEGACY_TAB: Record<string, string> = { endereco: 'dados' }

// A aba aberta: `?aba=` válido (ou o antigo `?aba=endereco`); sem ele (ou inválido), a âncora antiga; senão Seus dados.
function useActiveTab() {
  const [searchParams, setSearchParams] = useSearchParams()
  const { hash } = useLocation()
  const aba = searchParams.get('aba') ?? ''
  const active = TABS.find(t => t.id === (LEGACY_TAB[aba] ?? aba))
    ?? TABS.find(t => t.id === LEGACY_HASH[hash.replace('#', '')])
    ?? TABS[0]
  // Único ponto de troca de aba (clique, teclado): quem precisar interceptar a troca mexe aqui.
  // Com formulário alterado, a troca espera a confirmação (`pending`); sem alterações, é direta.
  const dirty = useRef(new Set<string>())
  // `from` é a aba aberta quando o diálogo abriu: se a aba mudou por outro caminho (voltar do
  // navegador), o alvo pendente ficou velho: ele é descartado já no render (sem efeito), para não
  // reabrir se a aba de origem voltar a ficar ativa.
  const [request, setRequest] = useState<{ tab: AccountTab; from: string } | null>(null)
  if (request && request.from !== active.id) setRequest(null)
  const pending = request && request.from === active.id ? request.tab : null
  // Devolve se a troca aconteceu (false: nada mudou, ou o diálogo foi aberto).
  const goToTab = useCallback((tab: AccountTab): boolean => {
    if (tab.id === active.id) return false
    if (dirty.current.size > 0) { setRequest({ tab, from: active.id }); return false }
    setSearchParams({ aba: tab.id })
    return true
  }, [active.id, setSearchParams])
  // O diálogo devolve o foco a quem o abriu (a aba clicada, que pode já não ser a ativa): depois
  // que ele fecha, o foco vai para a aba que ficou ativa (a nova, ao descartar; a antiga, ao cancelar).
  const refocus = useRef<string | null>(null)
  useEffect(() => {
    if (refocus.current === active.id && !pending) {
      refocus.current = null
      document.getElementById(`aba-${active.id}`)?.focus()
    }
  })
  // Recarregar ou fechar a página também perderia o que foi digitado.
  useEffect(() => {
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      if (dirty.current.size > 0) e.preventDefault()
    }
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => window.removeEventListener('beforeunload', onBeforeUnload)
  }, [])
  const discard = () => {
    if (pending) {
      dirty.current.clear()
      setSearchParams({ aba: pending.id })
    }
    refocus.current = pending?.id ?? null
    setRequest(null)
  }
  const cancel = () => { refocus.current = active.id; setRequest(null) }
  return { active, goToTab, dirty, pending, discard, cancel }
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex justify-between gap-4 py-3 first:pt-0 last:pb-0">
      <dt className="text-ink-muted">{label}</dt>
      <dd className="text-ink text-right break-words min-w-0">{children}</dd>
    </div>
  )
}

// Rua e número; o complemento se edita no Perfil e não se repete aqui.
function address(u: Me): string {
  return [u.street, u.number].filter(Boolean).join(', ')
}

// Abas: menu lateral no computador, linha rolável no celular (só ela rola na horizontal).
// Setas, Home e End andam entre as abas (WAI-ARIA, ativação automática).
function AccountTabs({ active, goToTab }: { active: AccountTab; goToTab: (t: AccountTab) => boolean }) {
  const refs = useRef<Record<string, HTMLButtonElement | null>>({})
  const onKeyDown = (e: KeyboardEvent) => {
    const i = TABS.indexOf(active)
    const vertical = window.matchMedia?.('(min-width: 1024px)').matches ?? false
    const prev = vertical ? 'ArrowUp' : 'ArrowLeft'
    const next = vertical ? 'ArrowDown' : 'ArrowRight'
    const target = {
      [next]: TABS[(i + 1) % TABS.length],
      [prev]: TABS[(i - 1 + TABS.length) % TABS.length],
      Home: TABS[0],
      End: TABS[TABS.length - 1],
    }[e.key]
    if (!target) return
    e.preventDefault()
    // O foco só vai junto quando a troca acontece; com o diálogo aberto ele fica na aba ativa.
    if (goToTab(target)) refs.current[target.id]?.focus()
  }
  return (
    <div className="-mx-4 mb-6 px-4 lg:mx-0 lg:mb-0 lg:px-0 lg:sticky lg:top-24 lg:self-start">
      <div role="tablist" aria-label="Seções da conta" onKeyDown={onKeyDown}
        className="flex gap-1 overflow-x-auto overscroll-x-contain pb-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden lg:flex-col lg:overflow-visible lg:pb-0">
        {TABS.map(tab => {
          const selected = tab.id === active.id
          return (
            <button key={tab.id} type="button" role="tab" id={`aba-${tab.id}`}
              aria-controls={selected ? `painel-${tab.id}` : undefined}
              aria-selected={selected} tabIndex={selected ? 0 : -1} onClick={() => goToTab(tab)}
              ref={el => { refs.current[tab.id] = el }}
              className={`flex flex-shrink-0 items-center gap-2.5 whitespace-nowrap rounded-control px-3 py-2.5 text-sm font-medium transition-colors duration-fast lg:text-left ${focusRing} ${
                selected
                  ? 'bg-surface text-primary shadow-sm ring-1 ring-line'
                  : 'text-ink-muted hover:bg-neutral-100 hover:text-ink'
              }`}>
              <svg aria-hidden="true" viewBox="0 0 24 24" className="h-[18px] w-[18px] shrink-0" fill="none" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round">
                <path d={tab.icon} />
              </svg>
              {tab.label}
            </button>
          )
        })}
      </div>
    </div>
  )
}

function Panel({ tab, children }: { tab: AccountTab; children: ReactNode }) {
  return (
    <section role="tabpanel" tabIndex={0} id={`painel-${tab.id}`} aria-labelledby={`aba-${tab.id}`} className="space-y-4">
      {children}
    </section>
  )
}

const legalLink = `flex items-center justify-between gap-3 rounded-control px-3 py-3 text-ink font-medium transition-colors duration-fast hover:bg-neutral-100 ${focusRing}`

function PrivacySection({ user }: { user: Me }) {
  return (
    <>
      <div className={`${cardClass} text-sm`}>
        <CardTitle as="h3" title="Documentos" text="As regras do app e o que fazemos com os seus dados." />
        <ul className="-mx-3 divide-y divide-line">
          <li><Link to="/privacidade" className={legalLink}>Política de privacidade<span aria-hidden="true" className="text-ink-muted">→</span></Link></li>
          <li><Link to="/termos" className={legalLink}>Termos de uso<span aria-hidden="true" className="text-ink-muted">→</span></Link></li>
        </ul>
      </div>
      <DeleteSection user={user} />
    </>
  )
}

// A regra de quem pode anunciar mora na API: aqui só se mostra o `publish_refusal` do /me, e só
// quando falta algo. Sem o /me desta visita, o perfil salvo pode ser de antes do publish_refusal:
// não afirma nada.
function PublishNotice({ user, fresh }: { user: Me; fresh: boolean }) {
  if (!fresh || !user.publish_refusal) return null
  return (
    <section aria-labelledby="anunciar-titulo" className="rounded-card border border-warning-line bg-warning-light p-5 space-y-1">
      <h2 id="anunciar-titulo" className="font-semibold text-warning">Para anunciar</h2>
      <p className="text-sm text-warning">{user.publish_refusal}</p>
    </section>
  )
}

function AddressSummary({ user }: { user: Me }) {
  return (
    <div role="group" aria-label="Endereço e bairro atuais" className={`${cardClass} text-sm`}>
      <CardTitle as="h2" title="Endereço atual" />
      <dl className="divide-y divide-line">
        <Row label="CEP">{user.cep ? formatCep(user.cep) : '—'}</Row>
        <Row label="Endereço">{address(user) || '—'}</Row>
        <Row label="Bairro">{neighborhoodLabel(user) ?? user.neighborhood ?? '—'}</Row>
      </dl>
    </div>
  )
}

// O e-mail atual, se está confirmado e o reenvio do link quando não está (vale mesmo quando a
// recusa de anunciar é outra).
function EmailStatus({ user }: { user: Me }) {
  const { sending, sent, error, resend } = useResendConfirmation()
  const unconfirmed = user.email_confirmed === false
  return (
    <div className={`${cardClass} text-sm`}>
      <dl>
        <Row label="E-mail atual">
          <span className="block font-medium">{user.email}</span>
          <Badge tone={unconfirmed ? 'warning' : 'success'} className="mt-1">
            {unconfirmed ? 'E-mail não confirmado' : 'E-mail confirmado'}
          </Badge>
        </Row>
      </dl>
      {unconfirmed && (
        <>
          <Button onClick={resend} loading={sending}>{sending ? 'Enviando...' : 'Reenviar confirmação'}</Button>
          {sent && <p role="status" className="text-success">E-mail reenviado. Confira sua caixa de entrada.</p>}
          {error && <p role="alert" className="text-danger">{error}</p>}
        </>
      )}
    </div>
  )
}

function ProfileForm({ user, fresh }: { user: Me; fresh: boolean }) {
  const setUser = useAuthStore(s => s.setUser)
  // Só o que a pessoa digitou fica aqui; o resto acompanha o usuário da sessão, que pode ser
  // recarregado (/me) depois de o formulário abrir.
  const [edits, setEdits] = useState<Partial<ProfilePayload>>({})
  const baseline: ProfilePayload = {
    name: user.name,
    phone: formatPhone(user.phone),
    whatsapp: formatPhone(user.whatsapp),
    complement: user.complement ?? '',
  }
  const form: ProfilePayload = { ...baseline, ...edits }
  const [error, setError] = useState<FormError | null>(null)
  const [submitting, setSubmitting] = useState(false)

  useReportDirty(Object.entries(edits).some(([k, v]) => v !== baseline[k as keyof ProfilePayload]))

  const set = (key: keyof ProfilePayload) => (value: string) => setEdits(e => ({ ...e, [key]: value }))

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    setSubmitting(true)
    try {
      setUser(await authApi.updateProfile({ ...form, phone: phoneForApi(form.phone), whatsapp: phoneForApi(form.whatsapp) }))
      setEdits({})
      toast('Dados salvos.')
    } catch (err) {
      setError(toFormError(err, 'Não foi possível salvar os dados. Tente novamente.'))
    } finally {
      setSubmitting(false)
    }
  }

  const general = generalError(error, ['name', 'phone', 'whatsapp', 'complement'])

  return (
    <form onSubmit={handleSubmit} noValidate aria-labelledby="perfil-titulo" className={cardClass}>
      <CardTitle id="perfil-titulo" as="h2" title="Perfil" text={user.created_at ? `Conta criada em ${formatDate(user.created_at)}.` : undefined} />
      {/* Campos travados enquanto salva: o que fosse digitado nesse meio sumiria com o setEdits({}). */}
      {/* Também travados até o /me desta visita chegar: com o perfil salvo antigo (sem complemento,
          por exemplo), salvar gravaria os valores velhos. */}
      <fieldset disabled={submitting || !fresh} className="min-w-0 space-y-4">
      <FormField label="Nome" name="name" value={form.name} onChange={set('name')} error={fieldMessage(error, 'name')} autoComplete="name" maxLength={NAME_MAX} />
      <p className="text-sm text-ink-muted">Informe ao menos um: telefone ou WhatsApp.</p>
      <FormField label="Telefone" name="phone" type="tel" value={form.phone} onChange={v => set('phone')(maskPhone(v))} placeholder="(11) 99999-0000" error={fieldMessage(error, 'phone')} autoComplete="tel" />
      <FormField label="WhatsApp" name="whatsapp" type="tel" value={form.whatsapp} onChange={v => set('whatsapp')(maskPhone(v))} placeholder="(11) 99999-0000" error={fieldMessage(error, 'whatsapp')} />
      <FormField label="Complemento (opcional)" name="complement" value={form.complement} onChange={set('complement')} error={fieldMessage(error, 'complement')} maxLength={COMPLEMENT_MAX} />
      </fieldset>
      <p className="text-sm text-ink-muted">
        Mudar telefone ou WhatsApp não altera os anúncios já publicados: o contato de cada anúncio é o que estava nele ao publicar.
      </p>
      {general && <p role="alert" className="text-sm text-danger">{general}</p>}
      <Button type="submit" disabled={!fresh} loading={submitting} className="w-full">
        {submitting ? 'Salvando...' : 'Salvar dados'}
      </Button>
    </form>
  )
}

// O access token das outras sessões vale até vencer (15 min); só a renovação é recusada.
const passwordChanged = 'Senha alterada. Os outros aparelhos saem da conta em até 15 minutos.'

function PasswordForm() {
  const setTokens = useAuthStore(s => s.setTokens)
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [submitted, setSubmitted] = useState(false)
  const [error, setError] = useState<FormError | null>(null)
  const [done, setDone] = useState(false)
  // Muda a cada troca feita: os campos de senha nascem de novo, sem toque nem erro da vez anterior.
  const [round, setRound] = useState(0)
  const [submitting, setSubmitting] = useState(false)

  const { formRef, focusFirstInvalid } = useFocusFirstInvalid()

  useReportDirty(current !== '' || next !== '' || confirm !== '')

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    setDone(false)
    setSubmitted(true)
    const invalid = validateNewPassword(next, confirm)
    if (invalid.password || invalid.confirmation) {
      focusFirstInvalid()
      return
    }
    setSubmitting(true)
    try {
      // As outras sessões foram encerradas: os tokens novos entram antes de qualquer outra chamada.
      setTokens(await authApi.changePassword(current, next))
      setCurrent('')
      setNext('')
      setConfirm('')
      setSubmitted(false)
      setRound(r => r + 1)
      setDone(true)
    } catch (err) {
      setError(toFormError(err, 'Não foi possível trocar a senha. Tente novamente.'))
    } finally {
      setSubmitting(false)
    }
  }

  const general = generalError(error, ['current_password', 'password'])

  return (
    <form ref={formRef} onSubmit={handleSubmit} noValidate aria-labelledby="senha-titulo" className={cardClass}>
      <CardTitle id="senha-titulo" title="Trocar senha" text="As outras sessões abertas são encerradas ao trocar." />
      {/* Travados enquanto envia, como no perfil: o que fosse digitado nesse meio sumiria ao limpar. */}
      <fieldset disabled={submitting} className="min-w-0 space-y-4">
      <FormField label="Senha atual" name="current_password" type="password" value={current} onChange={setCurrent}
        error={fieldMessage(error, 'current_password')} autoComplete="current-password" />
      <NewPasswordFields key={round} password={next} confirm={confirm} onPassword={setNext} onConfirm={setConfirm}
        submitted={submitted} apiError={fieldMessage(error, 'password')} />
      </fieldset>
      {general && <p role="alert" className="text-sm text-danger">{general}</p>}
      {done && <p role="status" className="text-sm text-success">{passwordChanged}</p>}
      <Button type="submit" loading={submitting} className="w-full">
        {submitting ? 'Trocando...' : 'Trocar senha'}
      </Button>
    </form>
  )
}

function DeleteSection({ user }: { user: Me }) {
  const navigate = useNavigate()
  // Vai para o login e só encerra a sessão quando esta página sai da tela: encerrando antes, o
  // RequireAuth redirecionaria para /login?next=/account, sem o aviso. A navegação do router é
  // adiada (transição); a desmontagem só acontece depois que ela foi aplicada.
  const deleted = useRef(false)
  useEffect(() => () => { if (deleted.current) useAuthStore.getState().logout() }, [])
  const done = () => {
    deleted.current = true
    navigate('/login', { replace: true, state: { notice: ACCOUNT_DELETED } })
  }
  return <DeleteAccountForm email={user.email} onDeleted={done} />
}

// useFreshProfile recarrega o /me ao abrir a página. O perfil salvo no navegador pode ser de
// uma versão anterior do app (sem complemento ou sem publish_refusal), e a página não pode
// afirmar nem gravar nada com base nele. 'error' quando a recarga falha.
function useFreshProfile() {
  const [state, setState] = useState<'loading' | 'ok' | 'error'>('loading')
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    let cancelled = false
    void refreshMe(() => !cancelled).then(me => {
      if (!cancelled) setState(me ? 'ok' : 'error')
    })
    return () => { cancelled = true }
  }, [attempt])
  const retry = useCallback(() => { setState('loading'); setAttempt(a => a + 1) }, [])
  return { state, retry }
}

function AccountSkeleton() {
  return (
    <div role="status" aria-label="Carregando sua conta" className="space-y-4">
      <Skeleton className="h-20 w-full !rounded-card" />
      {[0, 1].map(i => (
        <div key={i} className={`${cardClass}`}>
          <Skeleton className="h-5 w-1/3" />
          <Skeleton className="h-11 w-full !rounded-control" />
          <Skeleton className="h-11 w-full !rounded-control" />
        </div>
      ))}
    </div>
  )
}

export default function AccountPage() {
  const user = useAuthStore(s => s.user)
  const { state, retry } = useFreshProfile()
  const fresh = state === 'ok'
  const { active, goToTab, dirty, pending, discard, cancel } = useActiveTab()
  return (
    <UnsavedChangesContext.Provider value={dirty}>
    <Layout width="lista" emailBanner={false}>
      <h1 className="text-2xl sm:text-3xl font-bold text-ink mb-6">Minha conta</h1>
      {state === 'error' && (
        <div role="alert" className="mb-6 flex flex-col gap-3 rounded-card border border-danger/25 bg-danger-light px-4 py-3 text-sm text-danger sm:flex-row sm:items-center sm:justify-between">
          <p>Não foi possível carregar seus dados agora.</p>
          <button type="button" onClick={retry} className={`${buttonClass('secondary', 'sm')} self-start`}>Tentar de novo</button>
        </div>
      )}
      {user ? (
        <>
        <div className="lg:grid lg:grid-cols-[14rem_minmax(0,42rem)] lg:gap-10">
          <AccountTabs active={active} goToTab={goToTab} />
          <Panel tab={active}>
            <div className="space-y-1">
              <p className="text-xl font-semibold text-ink">{PANEL_INTRO[active.id].title}</p>
              <p className="text-sm text-ink-muted">{PANEL_INTRO[active.id].text}</p>
            </div>
            {active.id === 'dados' && (
              <>
                <PublishNotice user={user} fresh={fresh} />
                <ProfileForm user={user} fresh={fresh} />
                <AddressSummary user={user} />
                <ChangeCepForm user={user} fresh={fresh} className={cardClass} />
              </>
            )}
            {active.id === 'seguranca' && (
              <>
                <h2 className="sr-only">E-mail e senha</h2>
                <EmailStatus user={user} />
                <ChangeEmailForm fresh={fresh} className={cardClass} />
                <PasswordForm />
              </>
            )}
            {active.id === 'privacidade' && <PrivacySection user={user} />}
          </Panel>
        </div>
        </>
      ) : (
        <AccountSkeleton />
      )}
      {pending && (
        <ConfirmDialog title="Descartar alterações?"
          message="Você tem alterações não salvas. Se trocar de aba, elas serão perdidas; senhas digitadas não são guardadas."
          confirmLabel="Descartar e trocar" danger onConfirm={discard} onCancel={cancel} />
      )}
    </Layout>
    </UnsavedChangesContext.Provider>
  )
}
