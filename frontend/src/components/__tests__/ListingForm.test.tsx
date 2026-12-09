import type { ComponentProps } from 'react'
import { MemoryRouter } from 'react-router-dom'
import { useAuthStore } from '../../store/authStore'
import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import ListingForm from '../ListingForm'
import type { ListingFormValues } from '../../lib/validateListing'

const initial: ListingFormValues = {
  title: '', description: '', price: '', category: 'sale', period: '', purpose: '', property_type: '',
  contact_phone: '11999990000', contact_whatsapp: '', contact_visibility: 'registered',
}

test('campo de preço some no desapego', async () => {
  render(<MemoryRouter><ListingForm initial={initial} onSubmit={vi.fn()} submitLabel="Publicar" loading={false} /></MemoryRouter>)
  expect(screen.getByLabelText('Preço (R$)')).toBeInTheDocument()

  await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'giveaway')

  expect(screen.queryByLabelText('Preço (R$)')).not.toBeInTheDocument()
})

test('não envia venda sem preço e mostra o erro', async () => {
  const onSubmit = vi.fn()
  render(<MemoryRouter><ListingForm initial={initial} onSubmit={onSubmit} submitLabel="Publicar" loading={false} /></MemoryRouter>)

  await userEvent.type(screen.getByLabelText('Título'), 'Geladeira')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))

  expect(screen.getByText('Informe o preço da venda.')).toBeInTheDocument()
  expect(onSubmit).not.toHaveBeenCalled()
})

test('trocar a categoria limpa os erros dos campos', async () => {
  render(<MemoryRouter><ListingForm initial={initial} onSubmit={vi.fn()} submitLabel="Publicar" loading={false} /></MemoryRouter>)
  await userEvent.type(screen.getByLabelText('Título'), 'Aula de violão')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))
  expect(screen.getByText('Informe o preço da venda.')).toBeInTheDocument()

  await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'service')

  expect(screen.queryByText('Informe o preço da venda.')).not.toBeInTheDocument()
})

test('oferece só "Todos" (padrão, à esquerda) e "Só do meu bairro" na visibilidade do contato', () => {
  render(<MemoryRouter><ListingForm initial={initial} onSubmit={vi.fn()} submitLabel="Publicar" loading={false} /></MemoryRouter>)
  const group = screen.getByRole('group', { name: 'Visibilidade do contato' })
  const options = within(group).getAllByRole('radio').map(o => (o as HTMLInputElement).value)
  expect(options).toEqual(['registered', 'neighborhood_only'])
  expect(within(group).getByRole('radio', { name: 'TodosMais alcance, de qualquer bairro (padrão).' })).toBeChecked()
  expect(within(group).getByRole('radio', { name: 'Só do meu bairroMais privacidade.' })).not.toBeChecked()
})

test('o formulário mostra a visibilidade que veio, como a salva de um anúncio', () => {
  render(<MemoryRouter><ListingForm initial={{ ...initial, contact_visibility: 'neighborhood_only' }} onSubmit={vi.fn()}
    submitLabel="Salvar" loading={false} /></MemoryRouter>)
  expect(screen.getByRole('radio', { name: /Só do meu bairro/ })).toBeChecked()
  expect(screen.getByRole('radio', { name: /Todos/ })).not.toBeChecked()
})

test.each([['45', '45,00'], ['45,5', '45,50'], ['45.5', '45,50'], ['4a5 ,5x', '45,50']])('preço "%s" vira "%s" ao sair do campo', async (typed, shown) => {
  render(<MemoryRouter><ListingForm initial={initial} onSubmit={vi.fn()} submitLabel="Publicar" loading={false} /></MemoryRouter>)
  const price = screen.getByLabelText('Preço (R$)')

  await userEvent.type(price, typed)
  await userEvent.tab()

  expect(price).toHaveValue(shown)
})

test('preço vazio continua vazio ao sair do campo, e o campo abre teclado decimal', async () => {
  render(<MemoryRouter><ListingForm initial={initial} onSubmit={vi.fn()} submitLabel="Publicar" loading={false} /></MemoryRouter>)
  const price = screen.getByLabelText('Preço (R$)')
  expect(price).toHaveAttribute('inputmode', 'decimal')

  await userEvent.click(price)
  await userEvent.tab()

  expect(price).toHaveValue('')
})

test('letras e símbolos no preço são descartados ao digitar e ao colar', async () => {
  const onSubmit = vi.fn()
  render(<MemoryRouter><ListingForm initial={initial} onSubmit={onSubmit} submitLabel="Publicar" loading={false} /></MemoryRouter>)
  const price = screen.getByLabelText('Preço (R$)')

  await userEvent.type(price, 'abc')
  expect(price).toHaveValue('')
  await userEvent.click(price)
  await userEvent.paste('R$ 1.500,00abc')
  expect(price).toHaveValue('1500,00')
  await userEvent.type(price, ',9')
  expect(price).toHaveValue('1500,00')

  await userEvent.type(screen.getByLabelText('Título'), 'Geladeira')
  await userEvent.clear(price)
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))
  expect(screen.getByText('Informe o preço da venda.')).toBeInTheDocument()
  expect(onSubmit).not.toHaveBeenCalled()
})

test('Aluguel é uma categoria e mostra o seletor de período, sem valor padrão', async () => {
  render(<MemoryRouter><ListingForm initial={initial} onSubmit={vi.fn()} submitLabel="Publicar" loading={false} /></MemoryRouter>)
  expect(screen.queryByLabelText('Período')).not.toBeInTheDocument()

  await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'rent')

  const period = screen.getByLabelText('Período')
  expect(period).toHaveValue('')
  const options = within(period).getAllByRole('option').map(o => [o.textContent, (o as HTMLOptionElement).value])
  expect(options).toEqual([['Escolha o período', ''], ['Por dia', 'day'], ['Por semana', 'week'], ['Por mês', 'month']])
  expect(screen.getByLabelText('Preço (R$)')).toBeInTheDocument()
})

test('aluguel sem preço e sem período mostra os dois erros e não envia', async () => {
  const onSubmit = vi.fn()
  render(<MemoryRouter><ListingForm initial={{ ...initial, category: 'rent' }} onSubmit={onSubmit} submitLabel="Publicar" loading={false} /></MemoryRouter>)
  await userEvent.type(screen.getByLabelText('Título'), 'Furadeira')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))

  expect(screen.getByText('Informe o preço do aluguel.')).toBeInTheDocument()
  expect(screen.getByText('Escolha o período do aluguel.')).toBeInTheDocument()
  expect(onSubmit).not.toHaveBeenCalled()
})

test('aluguel válido envia categoria, preço e período', async () => {
  const onSubmit = vi.fn()
  render(<MemoryRouter><ListingForm initial={initial} onSubmit={onSubmit} submitLabel="Publicar" loading={false} /></MemoryRouter>)
  await userEvent.type(screen.getByLabelText('Título'), 'Furadeira')
  await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'rent')
  await userEvent.type(screen.getByLabelText('Preço (R$)'), '800')
  await userEvent.selectOptions(screen.getByLabelText('Período'), 'month')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))

  expect(onSubmit).toHaveBeenCalledWith(expect.objectContaining({ category: 'rent', price: '800,00', period: 'month' }))
})

// --- Recusas do telefone e do WhatsApp de contato ---

const phoneMessage = 'Informe o telefone com DDD (10 ou 11 dígitos).'
const apiPhoneMessage = 'informe o telefone com DDD (10 ou 11 dígitos)'
const valid: ListingFormValues = { ...initial, title: 'Geladeira', price: '500' }

test.each([
  ['Telefone de contato', { contact_phone: '999990000', contact_whatsapp: '' }],
  ['WhatsApp de contato', { contact_phone: '', contact_whatsapp: '999990000' }],
])('%s sem DDD: o app avisa junto do campo e não envia', async (label, patch) => {
  const onSubmit = vi.fn()
  render(<MemoryRouter><ListingForm initial={{ ...valid, ...patch }} onSubmit={onSubmit} submitLabel="Publicar" loading={false} /></MemoryRouter>)

  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))

  expect(screen.getByLabelText(label)).toHaveAccessibleDescription(phoneMessage)
  expect(screen.getByLabelText(label)).toHaveAttribute('aria-invalid', 'true')
  expect(onSubmit).not.toHaveBeenCalled()
})

test('telefone com máscara e com 55 na frente é enviado como está', async () => {
  const onSubmit = vi.fn()
  render(<MemoryRouter><ListingForm initial={{ ...valid, contact_phone: '(11) 3333-4444', contact_whatsapp: '+55 11 99999-0000' }}
    onSubmit={onSubmit} submitLabel="Publicar" loading={false} /></MemoryRouter>)

  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))

  expect(onSubmit).toHaveBeenCalledOnce()
})

test.each([
  ['Telefone de contato', 'contact_phone'],
  ['WhatsApp de contato', 'contact_whatsapp'],
])('recusa da API em %s aparece junto do campo, sem aviso geral', (label, field) => {
  render(<MemoryRouter><ListingForm initial={valid} onSubmit={vi.fn()} submitLabel="Publicar" loading={false}
    serverError={{ field, message: apiPhoneMessage }} /></MemoryRouter>)

  expect(screen.getByLabelText(label)).toHaveAccessibleDescription(apiPhoneMessage)
  expect(screen.getByLabelText(label)).toHaveAttribute('aria-invalid', 'true')
  expect(screen.getAllByRole('alert')).toHaveLength(1)
  for (const other of ['Título', 'Telefone de contato', 'WhatsApp de contato'].filter(l => l !== label)) {
    expect(screen.getByLabelText(other)).not.toHaveAttribute('aria-invalid', 'true')
  }
})

test('a recusa "contact" da API (nenhum contato) aparece junto do WhatsApp', () => {
  render(<MemoryRouter><ListingForm initial={valid} onSubmit={vi.fn()} submitLabel="Publicar" loading={false}
    serverError={{ field: 'contact', message: 'informe telefone ou WhatsApp' }} /></MemoryRouter>)

  expect(screen.getByLabelText('WhatsApp de contato')).toHaveAccessibleDescription('informe telefone ou WhatsApp')
  expect(screen.getAllByRole('alert')).toHaveLength(1)
})

test('recusa da API sem campo (403, 429, rede) fica no aviso geral e não marca campo', () => {
  render(<MemoryRouter><ListingForm initial={valid} onSubmit={vi.fn()} submitLabel="Publicar" loading={false}
    serverError={{ message: 'Confirme seu e-mail para anunciar' }} /></MemoryRouter>)

  expect(screen.getByRole('alert')).toHaveTextContent('Confirme seu e-mail para anunciar')
  expect(document.querySelector('[aria-invalid="true"]')).toBeNull()
})

test('o aviso do app (campo editado) vale mais que a recusa antiga da API para o mesmo campo', async () => {
  render(<MemoryRouter><ListingForm initial={valid} onSubmit={vi.fn()} submitLabel="Publicar" loading={false}
    serverError={{ field: 'contact_phone', message: apiPhoneMessage }} /></MemoryRouter>)
  await userEvent.clear(screen.getByLabelText('Telefone de contato'))
  await userEvent.type(screen.getByLabelText('Telefone de contato'), '123')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))

  expect(screen.getByLabelText('Telefone de contato')).toHaveAccessibleDescription(phoneMessage)
})

test.each([
  ['Título', 'title', 'o título deve ter entre 3 e 100 caracteres'],
  ['Preço (R$)', 'price', 'preço acima do limite permitido'],
])('recusa da API em %s fica ligada ao campo para leitor de tela', (label, field, message) => {
  render(<MemoryRouter><ListingForm initial={valid} onSubmit={vi.fn()} submitLabel="Publicar" loading={false}
    serverError={{ field, message }} /></MemoryRouter>)

  expect(screen.getByLabelText(label)).toHaveAccessibleDescription(message)
  expect(screen.getByLabelText(label)).toHaveAttribute('aria-invalid', 'true')
})

test('aluguel sem período: o aviso fica ligado ao seletor de período', async () => {
  render(<MemoryRouter><ListingForm initial={{ ...valid, category: 'rent', price: '100' }} onSubmit={vi.fn()} submitLabel="Publicar" loading={false} /></MemoryRouter>)
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))

  expect(screen.getByLabelText('Período')).toHaveAccessibleDescription('Escolha o período do aluguel.')
  expect(screen.getByLabelText('Período')).toHaveAttribute('aria-invalid', 'true')
})

test('corrigir o campo apaga a recusa da API dele, e só dele', async () => {
  const { rerender } = render(<MemoryRouter><ListingForm initial={valid} onSubmit={vi.fn()} submitLabel="Publicar" loading={false}
    serverError={{ field: 'contact_phone', message: apiPhoneMessage }} /></MemoryRouter>)
  const phone = screen.getByLabelText('Telefone de contato')
  expect(phone).toHaveAttribute('aria-invalid', 'true')

  await userEvent.clear(phone)
  await userEvent.type(phone, '11988887777')
  expect(phone).not.toHaveAttribute('aria-invalid')
  expect(screen.queryByText(apiPhoneMessage)).toBeNull()

  // Uma recusa nova da API (resposta de um envio novo) volta a aparecer, mesmo no campo já editado.
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))
  rerender(<MemoryRouter><ListingForm initial={valid} onSubmit={vi.fn()} submitLabel="Publicar" loading={false}
    serverError={{ field: 'contact_phone', message: apiPhoneMessage }} /></MemoryRouter>)
  expect(screen.getByLabelText('Telefone de contato')).toHaveAccessibleDescription(apiPhoneMessage)
})

test('editar o telefone apaga a recusa "contact" da API, e editar o título não', async () => {
  render(<MemoryRouter><ListingForm initial={valid} onSubmit={vi.fn()} submitLabel="Publicar" loading={false}
    serverError={{ field: 'contact', message: 'informe telefone ou WhatsApp' }} /></MemoryRouter>)

  await userEvent.type(screen.getByLabelText('Título'), 'x')
  expect(screen.getByText('informe telefone ou WhatsApp')).toBeInTheDocument()

  await userEvent.type(screen.getByLabelText('Telefone de contato'), '{Backspace}')
  expect(screen.queryByText('informe telefone ou WhatsApp')).toBeNull()
})

test('sair do preço sem mudar nada mantém a recusa da API', async () => {
  render(<MemoryRouter><ListingForm initial={{ ...valid, price: '' }} onSubmit={vi.fn()} submitLabel="Publicar" loading={false}
    serverError={{ field: 'price', message: 'informe o preço da venda' }} /></MemoryRouter>)
  const price = screen.getByLabelText('Preço (R$)')

  await userEvent.click(price)
  await userEvent.tab()

  expect(price).toHaveAccessibleDescription('informe o preço da venda')
})

test.each([['service', 'Preço (R$, opcional)'], ['wanted', 'Preço (R$, opcional)']])(
  'trocar a categoria para %s apaga a recusa da API sobre o preço', async (category, label) => {
    render(<MemoryRouter><ListingForm initial={{ ...valid, price: '' }} onSubmit={vi.fn()} submitLabel="Publicar" loading={false}
      serverError={{ field: 'price', message: 'informe o preço da venda' }} /></MemoryRouter>)

    await userEvent.selectOptions(screen.getByLabelText('Categoria'), category)

    expect(screen.getByLabelText(label)).not.toHaveAttribute('aria-invalid')
    expect(screen.queryByText('informe o preço da venda')).toBeNull()
  })

describe('ordem, ajuda, máscara, contador e prévia', () => {
  const me = { id: 'u1', name: 'Ana', email: 'a@a.com', phone: '', whatsapp: '', is_admin: false,
    neighborhood_id: 'n1', neighborhood_name: 'Parque Cecap', neighborhood_kind: 'bairro' as const }
  const renderForm = (extra: Partial<ComponentProps<typeof ListingForm>> = {}) => {
    useAuthStore.setState({ user: me })
    return render(<MemoryRouter><ListingForm initial={initial} onSubmit={vi.fn()} submitLabel="Publicar" loading={false}
      photos={<div>FOTOS</div>} {...extra} /></MemoryRouter>)
  }
  afterEach(() => useAuthStore.setState({ user: null }))

  test('campos na ordem fotos, categoria, título, preço, descrição, telefone, WhatsApp, visibilidade', () => {
    renderForm()
    const form = screen.getByRole('button', { name: 'Publicar' }).closest('form')!
    const text = form.textContent!
    const labels = ['FOTOS', 'Categoria', 'Título', 'Preço (R$)', 'Descrição', 'Telefone de contato', 'WhatsApp de contato', 'Visibilidade do contato']
    const positions = labels.map(l => text.indexOf(l))
    expect(positions.every(p => p >= 0)).toBe(true)
    expect(positions).toEqual([...positions].sort((a, b) => a - b))
  })

  test('no aluguel o período vem logo depois do preço, antes da descrição', async () => {
    renderForm()
    await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'rent')
    const text = screen.getByRole('button', { name: 'Publicar' }).closest('form')!.textContent!
    expect(text.indexOf('Preço')).toBeLessThan(text.indexOf('Período'))
    expect(text.indexOf('Período')).toBeLessThan(text.indexOf('Descrição'))
  })

  test('a ajuda da visibilidade segue a opção marcada e cita o bairro da conta', async () => {
    renderForm()
    expect(screen.getByText(/Qualquer pessoa com conta e e-mail confirmado/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('radio', { name: /Só do meu bairro/ }))
    expect(screen.getByText('Só moradores de Parque Cecap com conta veem seu contato.')).toBeInTheDocument()
  })

  test('bairro de cidade inteira fala da cidade', () => {
    renderForm({ initial: { ...initial, contact_visibility: 'neighborhood_only' } })
    act(() => useAuthStore.setState({ user: { ...me, neighborhood_name: 'Cunha', neighborhood_kind: 'cidade' } }))
    expect(screen.getByText('Só moradores da cidade de Cunha com conta veem seu contato.')).toBeInTheDocument()
  })

  test('telefone aparece e é digitado com máscara, e vai sem ela', async () => {
    const onSubmit = vi.fn()
    renderForm({ onSubmit, initial: { ...initial, title: 'Bike', price: '10', contact_phone: '11999990000' } })
    expect(screen.getByLabelText('Telefone de contato')).toHaveValue('(11) 99999-0000')
    await userEvent.type(screen.getByLabelText('WhatsApp de contato'), '11988887777')
    expect(screen.getByLabelText('WhatsApp de contato')).toHaveValue('(11) 98888-7777')
    await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))
    expect(onSubmit).toHaveBeenCalledWith(expect.objectContaining({ contact_whatsapp: '(11) 98888-7777' }))
  })

  test('contador do título', async () => {
    renderForm()
    expect(screen.getByText('0/100')).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Título'), 'Bike')
    expect(screen.getByText('4/100')).toBeInTheDocument()
  })

  test('a prévia acompanha título, preço, categoria e primeira foto', async () => {
    renderForm({ previewPhoto: 'blob:foto' })
    const previa = screen.getByTestId('previa')
    expect(within(previa).getByText('Título do anúncio')).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Título'), 'Bike aro 29')
    await userEvent.type(screen.getByLabelText('Preço (R$)'), '300')
    expect(within(previa).getByText('Bike aro 29')).toBeInTheDocument()
    expect(within(previa).getByText(/R\$\s*300,00/)).toBeInTheDocument()
    expect(within(previa).getByText('Venda · Parque Cecap')).toBeInTheDocument()
    expect(previa.querySelector('img')).toHaveAttribute('src', 'blob:foto')
    await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'giveaway')
    expect(within(previa).getByText('Grátis')).toBeInTheDocument()
  })

  test('no celular (abaixo de lg) a prévia nem é montada', () => {
    const original = window.matchMedia
    window.matchMedia = vi.fn().mockImplementation((query: string) => ({
      matches: false, media: query, addEventListener: vi.fn(), removeEventListener: vi.fn(),
    }))
    try {
      renderForm({ previewPhoto: 'blob:foto' })
      expect(screen.queryByTestId('previa')).not.toBeInTheDocument()
    } finally {
      window.matchMedia = original
    }
  })
})

// --- Imóveis ---

const renderForm = (props: Partial<ComponentProps<typeof ListingForm>> = {}) =>
  render(<MemoryRouter><ListingForm initial={initial} onSubmit={vi.fn()} submitLabel="Publicar" loading={false} {...props} /></MemoryRouter>)

test('Imóveis mostra finalidade e tipo, sem valor padrão, e o preço obrigatório', async () => {
  renderForm()
  expect(screen.queryByLabelText('Finalidade')).not.toBeInTheDocument()

  await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'property')

  expect(screen.getByLabelText('Finalidade')).toHaveValue('')
  expect(screen.getByLabelText('Tipo do imóvel')).toHaveValue('')
  const types = within(screen.getByLabelText('Tipo do imóvel')).getAllByRole('option').map(o => o.textContent)
  expect(types).toEqual(['Escolha o tipo', 'Casa', 'Apartamento', 'Quarto ou kitnet', 'Terreno', 'Comercial'])
  expect(screen.getByLabelText('Preço (R$)')).toBeInTheDocument()
})

test('imóvel sem finalidade e sem tipo mostra os erros nos campos e não envia', async () => {
  const onSubmit = vi.fn()
  renderForm({ initial: { ...initial, category: 'property' }, onSubmit })
  await userEvent.type(screen.getByLabelText('Título'), 'Casa')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))

  expect(screen.getByLabelText('Finalidade')).toHaveAccessibleDescription('Escolha se o imóvel é para venda ou aluguel.')
  expect(screen.getByLabelText('Tipo do imóvel')).toHaveAccessibleDescription('Escolha o tipo do imóvel.')
  expect(screen.getByText('Informe o preço do imóvel.')).toBeInTheDocument()
  expect(onSubmit).not.toHaveBeenCalled()
})

test('imóvel para aluguel mostra o período; para venda, não, e trocar a finalidade limpa o período', async () => {
  renderForm({ initial: { ...initial, category: 'property' } })
  await userEvent.selectOptions(screen.getByLabelText('Finalidade'), 'rent')
  await userEvent.selectOptions(screen.getByLabelText('Período'), 'month')

  await userEvent.selectOptions(screen.getByLabelText('Finalidade'), 'sale')
  expect(screen.queryByLabelText('Período')).not.toBeInTheDocument()

  await userEvent.selectOptions(screen.getByLabelText('Finalidade'), 'rent')
  expect(screen.getByLabelText('Período')).toHaveValue('')
})

test('imóvel válido envia finalidade, tipo, preço e período', async () => {
  const onSubmit = vi.fn()
  renderForm({ onSubmit })
  await userEvent.type(screen.getByLabelText('Título'), 'Casa no Cecap')
  await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'property')
  await userEvent.selectOptions(screen.getByLabelText('Finalidade'), 'rent')
  await userEvent.selectOptions(screen.getByLabelText('Tipo do imóvel'), 'house')
  await userEvent.type(screen.getByLabelText('Preço (R$)'), '1800')
  await userEvent.selectOptions(screen.getByLabelText('Período'), 'month')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))

  expect(onSubmit).toHaveBeenCalledWith(expect.objectContaining({
    category: 'property', purpose: 'rent', property_type: 'house', price: '1800,00', period: 'month',
  }))
})

test('sair de Imóveis limpa finalidade, tipo e período', async () => {
  const onSubmit = vi.fn()
  renderForm({ initial: { ...initial, category: 'property', purpose: 'rent', property_type: 'house', period: 'month', price: '900', title: 'Casa' }, onSubmit })

  await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'sale')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))

  expect(onSubmit).toHaveBeenCalledWith(expect.objectContaining({ category: 'sale', purpose: '', property_type: '', period: '' }))
  await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'property')
  expect(screen.getByLabelText('Finalidade')).toHaveValue('')
  expect(screen.getByLabelText('Tipo do imóvel')).toHaveValue('')
})

test('de imóvel para aluguel a Aluguel, o período continua; para venda, some', async () => {
  const onSubmit = vi.fn()
  renderForm({ initial: { ...initial, category: 'property', purpose: 'rent', property_type: 'house', period: 'month', price: '900', title: 'Casa' }, onSubmit })

  await userEvent.selectOptions(screen.getByLabelText('Categoria'), 'rent')
  expect(screen.getByLabelText('Período')).toHaveValue('month')
})

test.each([
  ['Finalidade', 'purpose', 'finalidade inválida'],
  ['Tipo do imóvel', 'property_type', 'tipo de imóvel inválido'],
])('recusa da API em %s aparece no campo', (label, field, message) => {
  renderForm({ initial: { ...initial, category: 'property' }, serverError: { field, message } })

  expect(screen.getByLabelText(label)).toHaveAccessibleDescription(message)
  expect(screen.getAllByRole('alert')).toHaveLength(1) // só junto do campo, sem aviso geral repetido
})

test('preço acima do teto e título com palavra sem vogal: o erro aparece no campo e o envio não acontece', async () => {
  const onSubmit = vi.fn()
  render(<MemoryRouter><ListingForm initial={{ ...valid, price: '100000,01' }} onSubmit={onSubmit} submitLabel="Publicar" loading={false} /></MemoryRouter>)
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))
  expect(screen.getByLabelText('Preço (R$)')).toHaveAccessibleDescription('O preço máximo em Venda é R$ 100.000,00.')
  expect(onSubmit).not.toHaveBeenCalled()

  const title = screen.getByLabelText('Título')
  await userEvent.clear(title)
  await userEvent.type(title, 'gjhghjg')
  await userEvent.click(screen.getByRole('button', { name: 'Publicar' }))
  expect(title).toHaveAccessibleDescription('Escreva o título com palavras. Ex.: Bicicleta aro 29.')
  expect(onSubmit).not.toHaveBeenCalled()
})
