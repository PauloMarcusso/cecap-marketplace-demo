import { Link } from 'react-router-dom'
import type { ContactHiddenReason, ContactVisibility } from '../api/types'
import { listingUrl } from '../lib/share'
import { formatPhone } from '../lib/phone'
import { buttonClass } from '../lib/ui'

interface Props {
  visibility: ContactVisibility
  hiddenReason?: ContactHiddenReason
  // Bairro do anúncio já formatado (neighborhoodLabel), para a mensagem de outro bairro.
  neighborhood?: string
  phone?: string
  whatsapp?: string
  isAuthenticated: boolean
  // Entram só no texto do WhatsApp: título e link do anúncio, nunca dados de quem pergunta.
  listing: { id: string; title: string }
}

function waLink(whatsapp: string, listing: { id: string; title: string }) {
  const digits = whatsapp.replace(/\D/g, '')
  const number = digits.startsWith('55') && digits.length >= 12 ? digits : '55' + digits
  const text = `Olá! Vi seu anúncio "${listing.title}" no Cecap Marketplace: ${listingUrl(listing, window.location.origin)}`
  return `https://wa.me/${number}?text=${encodeURIComponent(text)}`
}

// Quem vê o contato é decidido pela API (redactContact): aqui só se escolhe o texto do motivo.
function hiddenMessage(reason: ContactHiddenReason, visibility: ContactVisibility, neighborhood?: string): { text: string; invite: boolean } {
  if (reason === 'login_required') {
    // Anúncio "Só do meu bairro": o visitante precisa saber que a conta sozinha não basta.
    if (visibility === 'neighborhood_only') {
      return { text: `Contato só para moradores ${neighborhood ? `de ${neighborhood}` : 'do bairro do anúncio'} com conta.`, invite: true }
    }
    return { text: 'Entre ou crie uma conta para ver o contato', invite: true }
  }
  if (reason === 'email_unconfirmed') return { text: 'Confirme seu e-mail para ver o contato', invite: false }
  if (reason === 'contact_limit') return { text: 'Você abriu muitos contatos agora. Tente de novo em alguns minutos.', invite: false }
  // Sem nome (anúncio sem bairro, não deveria acontecer), a frase fica genérica.
  const where = neighborhood ? `de ${neighborhood}` : 'do bairro do anúncio'
  return { text: `Contato disponível só para moradores ${where}`, invite: false }
}

export default function ContactSection({ visibility, hiddenReason, neighborhood, phone, whatsapp, isAuthenticated, listing }: Props) {
  if (hiddenReason) {
    const { text, invite } = hiddenMessage(hiddenReason, visibility, neighborhood)
    return (
      <div className="rounded-card border border-primary-soft bg-primary-light p-4 text-center space-y-3">
        <p className="text-sm font-medium text-primary">{text}</p>
        {invite && (
          <div className="flex justify-center gap-2">
            <Link to="/login" className={buttonClass('secondary')}>
              Entrar
            </Link>
            <Link to="/register" className={buttonClass('primary')}>
              Criar conta
            </Link>
          </div>
        )}
      </div>
    )
  }

  if (!phone && !whatsapp) {
    // Logado num anúncio para todos, sem contato e sem motivo: a sessão deve ter expirado.
    const sessionExpired = visibility === 'registered' && isAuthenticated
    return (
      <p className="text-sm text-ink-muted">
        {sessionExpired ? 'Contato indisponível. Entre novamente para ver os dados.' : 'Contato indisponível.'}
      </p>
    )
  }

  return (
    <div className="space-y-1">
      {whatsapp && (
        <a href={waLink(whatsapp, listing)} target="_blank" rel="noreferrer"
          className={`${buttonClass('whatsapp')} w-full`}>
          Conversar no WhatsApp <span className="font-normal whitespace-nowrap">{formatPhone(whatsapp)}</span>
        </a>
      )}
      {phone && (
        <a href={`tel:${phone}`} className={`${buttonClass(whatsapp ? 'ghost' : 'primary')} w-full ${whatsapp ? 'text-primary' : ''}`}>
          Ligar: {formatPhone(phone)}
        </a>
      )}
    </div>
  )
}
