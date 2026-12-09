import { useResendConfirmation } from '../hooks/useResendConfirmation'
import Button from './Button'
import { useAuthStore } from '../store/authStore'

// Aviso para quem está logado e ainda não confirmou o e-mail. A regra mora na API;
// aqui só se reflete o `email_confirmed` do /me e se pede um novo link.
// `width` é a classe de largura do Layout (sempre o container de 1120 px), para o aviso
// alinhar com o cabeçalho e o conteúdo.
export default function EmailUnconfirmedBanner({ width = 'max-w-[1120px]' }: { width?: string }) {
  const unconfirmed = useAuthStore(s => s.tokens !== null && s.user?.email_confirmed === false)
  const { sending, sent, error, resend } = useResendConfirmation()

  if (!unconfirmed) return null

  return (
    <div className="bg-warning-light border-b border-warning-line">
      <div className={`${width} mx-auto px-4 py-3 text-sm text-warning space-y-2`}>
        <p>Confirme seu e-mail para ver contatos e anunciar. Enviamos um link para a sua caixa de entrada.</p>
        <Button onClick={resend} loading={sending}>
          {sending ? 'Enviando...' : 'Reenviar e-mail'}
        </Button>
        {sent && <p role="status" className="text-success">E-mail reenviado. Confira sua caixa de entrada.</p>}
        {error && <p role="alert" className="text-danger">{error}</p>}
      </div>
    </div>
  )
}
