import { useState } from 'react'
import FormField from './FormField'
import { PASSWORD_MAX, PASSWORD_MIN, passwordRule, validateConfirmation, validatePassword } from '../lib/password'

function Rule({ ok, children }: { ok: boolean; children: string }) {
  return (
    <li className={ok ? 'text-success' : undefined}>
      <span aria-hidden="true">{ok ? '✓ ' : '• '}</span>
      <span className="sr-only">{ok ? 'Atende: ' : 'Não atende: '}</span>
      {children}
    </li>
  )
}

// Senha nova com a regra como orientação (muda ao digitar) e o campo de confirmação.
// Erro vermelho só depois da primeira interação: sair do campo (blur) ou tentar enviar
// (`submitted`). `apiError` é a recusa da API que aponta para a senha. A confirmação é só
// da tela: quem envia usa o valor da senha e a confirmação não vai para a API.
export default function NewPasswordFields({ label = 'Nova senha', name = 'password', password, confirm, onPassword, onConfirm, submitted, apiError }: {
  label?: string; name?: string
  password: string; confirm: string
  onPassword: (v: string) => void; onConfirm: (v: string) => void
  submitted: boolean; apiError?: string
}) {
  const [passwordTouched, setPasswordTouched] = useState(false)
  const [confirmTouched, setConfirmTouched] = useState(false)
  const rule = passwordRule(password)
  const showPassword = submitted || passwordTouched
  const showConfirm = submitted || confirmTouched
  // A recusa da API vale até a pessoa editar a senha; o mesmo texto de um novo envio volta a aparecer.
  const [dismissed, setDismissed] = useState<string | undefined>()
  if (apiError === undefined && dismissed !== undefined) setDismissed(undefined)
  const shownApiError = apiError !== undefined && apiError === dismissed ? undefined : apiError
  const passwordError = (showPassword ? validatePassword(password) : undefined) ?? shownApiError
  // Só compara depois de a pessoa ter digitado algo na confirmação, ou ao tentar enviar.
  const confirmError = showConfirm && (submitted || confirm !== '') ? validateConfirmation(password, confirm) : undefined
  return (
    <>
      <FormField label={label} name={name} type="password" value={password} onChange={v => { setDismissed(apiError); onPassword(v) }}
        onBlur={() => setPasswordTouched(true)} autoComplete="new-password" error={passwordError}
        hint={(
          <ul>
            <Rule ok={rule.minOk}>{`Pelo menos ${PASSWORD_MIN} caracteres`}</Rule>
            <Rule ok={rule.maxOk}>{`No máximo ${PASSWORD_MAX} caracteres (letras com acento contam mais de um)`}</Rule>
          </ul>
        )} />
      <FormField label="Confirmar senha" name={`${name}_confirmation`} type="password" value={confirm} onChange={onConfirm}
        onBlur={() => setConfirmTouched(true)} autoComplete="new-password" error={confirmError} />
    </>
  )
}
