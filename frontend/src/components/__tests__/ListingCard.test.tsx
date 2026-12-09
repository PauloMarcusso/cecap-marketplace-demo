import { fireEvent, screen } from '@testing-library/react'
import ListingCard from '../ListingCard'
import { makeListing } from '../../test/fixtures'
import { renderAt } from '../../test/render'

test('exibe título, categoria e preço em reais', () => {
  renderAt(<ListingCard listing={makeListing()} />)
  expect(screen.getByText('TV 50"')).toBeInTheDocument()
  expect(screen.getByText('Venda')).toBeInTheDocument()
  expect(screen.getByText(/R\$\s*800,00/)).toBeInTheDocument()
})

test('desapego aparece como Grátis', () => {
  renderAt(<ListingCard listing={makeListing({ category: 'giveaway', price: undefined })} />)
  expect(screen.getByText('Grátis')).toBeInTheDocument()
})

test('categoria aparece escrita junto do bairro', () => {
  renderAt(<ListingCard listing={makeListing({ neighborhood_name: 'Vila Barros' })} />)
  expect(screen.getByText('Venda · Vila Barros')).toBeInTheDocument()
})

test('bairro "cidade toda" aparece como "<cidade> (cidade toda)"', () => {
  renderAt(<ListingCard listing={makeListing({ neighborhood_name: 'Cunha', neighborhood_kind: 'cidade' })} />)
  expect(screen.getByText('Venda · Cunha (cidade toda)')).toBeInTheDocument()
})

test('sem bairro, mostra só a categoria', () => {
  renderAt(<ListingCard listing={makeListing()} />)
  expect(screen.getByText('Venda')).toBeInTheDocument()
  expect(screen.queryByText(/·/)).not.toBeInTheDocument()
})

test('procuro sem preço não renderiza linha de preço vazia', () => {
  const { container } = renderAt(<ListingCard listing={makeListing({ category: 'wanted', price: undefined })} />)
  expect(screen.getByText('Procuro')).toBeInTheDocument()
  // Só a categoria e a data: nenhuma linha de preço vazia.
  expect(container.querySelectorAll('p')).toHaveLength(2)
})

test('com foto, a imagem preenche a área 4:3 sem distorcer', () => {
  const { container } = renderAt(<ListingCard listing={makeListing({ photos: ['http://x/a.jpg'] })} />)
  const img = container.querySelector('img')!
  expect(img).toHaveClass('object-cover')
  expect(img).toHaveAttribute('alt', '')
  // O título aparece uma vez só no nome acessível do link.
  expect(screen.getByRole('link')).toHaveAccessibleName(/^TV 50"/)
  expect(screen.getByRole('link').textContent?.match(/TV 50"/g)).toHaveLength(1)
  expect(img.parentElement).toHaveClass('aspect-[4/3]')
})

test('sem foto, mostra a área neutra 4:3 com o ícone da categoria', () => {
  const { container } = renderAt(<ListingCard listing={makeListing()} />)
  expect(screen.queryByRole('img')).not.toBeInTheDocument()
  const media = screen.getByTestId('card-media')
  expect(media).toHaveClass('aspect-[4/3]')
  const svg = media.querySelector('svg')
  expect(svg).toHaveAttribute('aria-hidden', 'true')
  expect(container.querySelectorAll('[class*="aspect-[4/3]"]')).toHaveLength(1)
})

test('cada categoria tem o seu ícone na área neutra', () => {
  const icons = new Set<string>()
  for (const category of ['sale', 'giveaway', 'service', 'wanted'] as const) {
    const { unmount } = renderAt(<ListingCard listing={makeListing({ category })} />)
    const svg = screen.getByTestId('card-media').querySelector('svg')
    expect(svg).not.toBeNull()
    icons.add(svg!.innerHTML)
    unmount()
  }
  expect(icons.size).toBe(4)
})

test('foto que falha ao carregar mostra "Imagem indisponível"', () => {
  const { container } = renderAt(<ListingCard listing={makeListing({ photos: ['http://x/quebrada.jpg'] })} />)
  fireEvent.error(container.querySelector('img')!)
  expect(screen.getByText('Imagem indisponível')).toBeInTheDocument()
  expect(container.querySelector('img')).toBeNull()
  // O aviso é visual: o nome acessível do link continua só com o texto do anúncio.
  expect(screen.getByText('Imagem indisponível')).toHaveAttribute('aria-hidden', 'true')
  expect(screen.getByRole('link')).toHaveAccessibleName(/^TV 50"/)
  expect(screen.getByTestId('card-media')).toHaveClass('aspect-[4/3]')
})

test('não existe mais selo de verificação', () => {
  renderAt(<ListingCard listing={makeListing({ neighborhood_name: 'Parque Cecap' })} />)
  expect(screen.queryByText('Verificação em andamento')).not.toBeInTheDocument()
  expect(screen.queryByText('Não verificado')).not.toBeInTheDocument()
})

test('aluguel mostra o preço com o período', () => {
  renderAt(<ListingCard listing={makeListing({ category: 'rent', price: 800, period: 'month' })} />)
  expect(screen.getByText(/R\$\s*800,00\/mês/)).toBeInTheDocument()
  expect(screen.getByText('Aluguel')).toBeInTheDocument()
})

test('mostra há quanto tempo o anúncio foi publicado', () => {
  vi.useFakeTimers({ toFake: ['Date'] })
  try {
    vi.setSystemTime(new Date('2026-11-16T15:00:00Z'))
    const { unmount } = renderAt(<ListingCard listing={makeListing({ created_at: '2026-11-16T10:00:00Z' })} />)
    expect(screen.getByText('Publicado hoje')).toBeInTheDocument()
    unmount()
    renderAt(<ListingCard listing={makeListing({ created_at: '2026-11-13T12:00:00Z' })} />)
    expect(screen.getByText('Publicado há 3 dias')).toBeInTheDocument()
  } finally {
    vi.useRealTimers()
  }
})

test('imóvel mostra finalidade, tipo e o período do aluguel', () => {
  renderAt(<ListingCard listing={makeListing({ category: 'property', purpose: 'rent', property_type: 'apartment', price: 900, period: 'month' })} />)
  expect(screen.getByText(/R\$\s*900,00\/mês/)).toBeInTheDocument()
  expect(screen.getByText('Imóveis · Aluguel · Apartamento')).toBeInTheDocument()
})
