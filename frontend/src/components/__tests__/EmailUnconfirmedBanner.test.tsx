import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import EmailUnconfirmedBanner from '../EmailUnconfirmedBanner'
import { server } from '../../test/server'
import { renderAt } from '../../test/render'
import { makeMe } from '../../test/fixtures'
import { useAuthStore } from '../../store/authStore'

test('mostra a mensagem do 429 de muitas tentativas no reenvio', async () => {
  useAuthStore.getState().setSession({ access_token: 'a', refresh_token: 'r' }, makeMe({ email_confirmed: false }))
  server.use(http.post('*/api/auth/resend-confirmation', () =>
    HttpResponse.json({ error: 'Muitas tentativas. Tente de novo em 5 minutos.' }, { status: 429 })))
  renderAt(<EmailUnconfirmedBanner />)

  await userEvent.click(screen.getByRole('button', { name: 'Reenviar e-mail' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('Muitas tentativas. Tente de novo em 5 minutos.')
  expect(screen.queryByText('E-mail reenviado. Confira sua caixa de entrada.')).not.toBeInTheDocument()
})
