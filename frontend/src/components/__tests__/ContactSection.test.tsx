import { screen } from '@testing-library/react'
import ContactSection from '../ContactSection'
import { renderAt } from '../../test/render'

const anuncio = { id: 'abc1', title: 'Bike' }

test('contato liberado pela API aparece com link do WhatsApp', () => {
  renderAt(<ContactSection listing={anuncio} visibility="registered" whatsapp="(11) 99999-0000" isAuthenticated />)
  expect(screen.getByRole('link', { name: /whatsapp/i })).toHaveAttribute(
    'href',
    `https://wa.me/5511999990000?text=${encodeURIComponent(`Olá! Vi seu anúncio "Bike" no Cecap Marketplace: ${window.location.origin}/s/abc1`)}`,
  )
})

test('o texto do WhatsApp codifica título com aspas, acentos e &', () => {
  const titulo = 'Cadeira "Tábua" & Mesa'
  renderAt(<ContactSection listing={{ id: 'x9', title: titulo }} visibility="registered" whatsapp="5511999990000" isAuthenticated />)
  const href = screen.getByRole('link', { name: /whatsapp/i }).getAttribute('href')!
  expect(href.startsWith('https://wa.me/5511999990000?text=')).toBe(true)
  expect(href).toContain('%22T%C3%A1bua%22%20%26%20Mesa')
  expect(new URL(href).searchParams.get('text')).toBe(`Olá! Vi seu anúncio "${titulo}" no Cecap Marketplace: ${window.location.origin}/s/x9`)
})

test('o botão de ligar continua tel: sem texto', () => {
  renderAt(<ContactSection listing={anuncio} visibility="registered" phone="11999990000" whatsapp="11999990000" isAuthenticated />)
  expect(screen.getByRole('link', { name: /ligar/i })).toHaveAttribute('href', 'tel:11999990000')
})

test('visitante num anúncio para todos recebe o convite para entrar ou criar conta', () => {
  renderAt(<ContactSection listing={anuncio} visibility="registered" hiddenReason="login_required" neighborhood="Vila Barros" isAuthenticated={false} />)
  expect(screen.getByText('Entre ou crie uma conta para ver o contato')).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Entrar' })).toHaveAttribute('href', '/login')
  expect(screen.getByRole('link', { name: 'Criar conta' })).toHaveAttribute('href', '/register')
})

test('visitante num anúncio só do bairro vê que o contato é de moradores do bairro, com Entrar e Criar conta', () => {
  renderAt(<ContactSection listing={anuncio} visibility="neighborhood_only" hiddenReason="login_required" neighborhood="Centro" isAuthenticated={false} />)
  expect(screen.getByText('Contato só para moradores de Centro com conta.')).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Entrar' })).toHaveAttribute('href', '/login')
  expect(screen.getByRole('link', { name: 'Criar conta' })).toHaveAttribute('href', '/register')
})

test('morador de outro bairro vê a mensagem que cita o bairro do anúncio', () => {
  renderAt(<ContactSection listing={anuncio} visibility="neighborhood_only" hiddenReason="neighborhood_only" neighborhood="Vila Barros" isAuthenticated />)
  expect(screen.getByText('Contato disponível só para moradores de Vila Barros')).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: /criar conta/i })).not.toBeInTheDocument()
})

test('bairro "cidade toda" aparece com o rótulo formatado na mensagem', () => {
  renderAt(<ContactSection listing={anuncio} visibility="neighborhood_only" hiddenReason="neighborhood_only" neighborhood="Cunha (cidade toda)" isAuthenticated />)
  expect(screen.getByText('Contato disponível só para moradores de Cunha (cidade toda)')).toBeInTheDocument()
})

test('sem o nome do bairro, a mensagem de outro bairro fica genérica', () => {
  renderAt(<ContactSection listing={anuncio} visibility="neighborhood_only" hiddenReason="neighborhood_only" isAuthenticated />)
  expect(screen.getByText('Contato disponível só para moradores do bairro do anúncio')).toBeInTheDocument()
})

test.each(['registered', 'neighborhood_only'] as const)(
  'logado sem e-mail confirmado num anúncio %s recebe o pedido de confirmar o e-mail',
  visibility => {
    renderAt(<ContactSection listing={anuncio} visibility={visibility} hiddenReason="email_unconfirmed" neighborhood="Vila Barros" isAuthenticated />)
    expect(screen.getByText('Confirme seu e-mail para ver o contato')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /criar conta/i })).not.toBeInTheDocument()
  },
)

test('sem motivo e com telefone mostra o link tel:', () => {
  renderAt(<ContactSection listing={anuncio} visibility="registered" phone="11999990000" isAuthenticated />)
  expect(screen.getByRole('link', { name: /ligar/i })).toHaveAttribute('href', 'tel:11999990000')
})

test('logado num anúncio para todos, sem contato e sem motivo, pede novo login (sessão expirada)', () => {
  renderAt(<ContactSection listing={anuncio} visibility="registered" isAuthenticated />)
  expect(screen.getByText(/entre novamente/i)).toBeInTheDocument()
})

test('sem contato e sem motivo mostra texto neutro para visitante', () => {
  renderAt(<ContactSection listing={anuncio} visibility="registered" isAuthenticated={false} />)
  expect(screen.getByText('Contato indisponível.')).toBeInTheDocument()
  expect(screen.queryByText(/entre novamente/i)).not.toBeInTheDocument()
})

test('com contact_limit mostra a frase do limite e nenhum botão de contato nem de conta', () => {
  renderAt(<ContactSection listing={anuncio} visibility="registered" hiddenReason="contact_limit" neighborhood="Vila Barros" isAuthenticated />)
  expect(screen.getByText('Você abriu muitos contatos agora. Tente de novo em alguns minutos.')).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: /whatsapp/i })).not.toBeInTheDocument()
  expect(screen.queryByRole('link', { name: /ligar/i })).not.toBeInTheDocument()
  expect(screen.queryByRole('link', { name: 'Entrar' })).not.toBeInTheDocument()
  expect(screen.queryByRole('link', { name: 'Criar conta' })).not.toBeInTheDocument()
})
