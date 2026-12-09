import { useState } from 'react'
import { authApi } from '../api/auth'
import { apiErrorMessage } from '../lib/apiError'

// Pedido de um novo link de confirmação do e-mail, com o estado que a tela mostra.
// Compartilhado pelo aviso do cabeçalho e pela página Minha conta.
export function useResendConfirmation() {
  const [sending, setSending] = useState(false)
  const [sent, setSent] = useState(false)
  const [error, setError] = useState('')

  const resend = async () => {
    setError('')
    setSent(false)
    setSending(true)
    try {
      await authApi.resendConfirmation()
      setSent(true)
    } catch (err) {
      setError(apiErrorMessage(err, 'Não foi possível reenviar o e-mail. Tente novamente.'))
    } finally {
      setSending(false)
    }
  }

  return { sending, sent, error, resend }
}
