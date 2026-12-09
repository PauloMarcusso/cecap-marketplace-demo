// Classes do Tailwind repetidas entre telas. Ficam num lugar só para uma troca de tema
// não precisar de várias edições iguais (os nomes completos precisam aparecer aqui para o
// Tailwind gerá-los). Tokens e regras em docs/design-system.md.

export const focusRing =
  'focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary'

// Campo de texto, select e textarea. 16 px de texto: menos que isso faz o iPhone dar zoom na
// página ao focar. Altura mínima de 44 px (alvo de toque). O erro vem do aria-invalid que
// errorProps põe, então nenhum campo precisa de classe própria para ficar vermelho.
// Sem a margem: para o input que fica dentro de um contêiner que já a tem (campo de senha).
export const inputClassSemMargem =
  'block w-full min-h-11 rounded-control border border-line-strong bg-surface px-3 py-2 text-base text-ink ' +
  'placeholder:text-ink-muted shadow-sm outline-none transition-colors duration-fast ' +
  'hover:border-ink-muted focus:border-primary focus:ring-[3px] focus:ring-primary/25 ' +
  'aria-[invalid=true]:border-danger aria-[invalid=true]:focus:ring-danger/20 ' +
  'disabled:cursor-not-allowed disabled:bg-neutral-100 disabled:text-ink-muted'
export const inputClass = `mt-1.5 ${inputClassSemMargem}`

// Rótulo de campo: texto principal com peso médio; a ajuda e o erro ficam abaixo do campo.
export const labelClass = 'block text-sm font-medium text-ink'
// Texto de ajuda abaixo de um campo.
export const hintClass = 'mt-1.5 text-sm text-ink-muted'

// Atributos que ligam um campo (input ou select) à sua recusa para leitor de tela; o
// FieldError do FormField usa o mesmo id.
export function errorProps(name: string, error?: string) {
  return error ? { 'aria-invalid': true, 'aria-describedby': `${name}-erro` } : {}
}

// Superfície de cartão (painéis, formulários, listas). O Card e o AdminTable usam a mesma.
export const surfaceClass = 'bg-surface rounded-card border border-line shadow-sm'

// Moldura do card de anúncio, usada pelo ListingCard e pelo esqueleto da home: se o raio,
// a borda ou o padding mudarem, os dois mudam juntos e a grade não pula ao carregar.
export const cardShell = `${surfaceClass} overflow-hidden`
export const cardMedia = 'aspect-[4/3] w-full bg-neutral-100'
export const cardBody = 'p-3 sm:p-4 space-y-1'
// Cartão clicável: sobe 2 px e ganha sombra no hover, sem mudar de tamanho (nada pula ao lado).
export const cardInteractive =
  'transition duration-base hover:-translate-y-0.5 hover:shadow-md hover:border-neutral-400 motion-reduce:hover:translate-y-0'

/** Colunas da grade da home em cada largura: 2 no celular, 3 a partir de md, 4 a partir de lg. */
export const FEED_COLUMNS = [2, 3, 4] as const

/**
 * Quantos esqueletos mostrar em cada número de colunas: o que falta para fechar a linha
 * em que a lista termina, mais `rows` linhas cheias. Assim nenhum esqueleto fica sozinho
 * numa linha e a grade não pula quando os cards chegam.
 */
export function skeletonCounts(loaded: number, rows: number): Record<(typeof FEED_COLUMNS)[number], number> {
  const count = (cols: number) => ((cols - (loaded % cols)) % cols) + cols * rows
  return { 2: count(2), 3: count(3), 4: count(4) }
}

export type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'link' | 'whatsapp'
export type ButtonSize = 'sm' | 'md' | 'lg'

// Toque: o botão afunda 1 px ao ser pressionado (feedback de clique sem animação longa).
const buttonBase =
  `inline-flex items-center justify-center gap-2 rounded-control font-medium whitespace-nowrap select-none ` +
  `transition duration-fast active:translate-y-px motion-reduce:active:translate-y-0 ${focusRing}`

// sm: 36 px (barras e linhas densas); md: 44 px, o alvo de toque padrão; lg: 48 px (ação da tela).
export const buttonSizes: Record<ButtonSize, string> = {
  sm: 'min-h-9 px-3 text-sm',
  md: 'min-h-11 px-4 text-sm',
  lg: 'min-h-12 px-6 text-base',
}

const buttonColors: Record<Exclude<ButtonVariant, 'link'>, string> = {
  primary: 'bg-primary text-white shadow-sm hover:bg-primary-hover hover:shadow-md',
  secondary: 'bg-surface text-primary border border-primary/40 shadow-sm hover:border-primary hover:bg-primary-light',
  ghost: 'text-ink hover:bg-neutral-100',
  danger: 'bg-danger text-white shadow-sm hover:bg-danger-hover hover:shadow-md',
  whatsapp: 'bg-whatsapp text-white shadow-sm hover:bg-whatsapp-hover hover:shadow-md',
}

const linkClass =
  `inline-flex items-center gap-1 rounded font-medium text-primary underline underline-offset-2 ` +
  `decoration-primary/40 transition-colors duration-fast hover:text-primary-hover hover:decoration-primary ${focusRing}`

/** Classes de um botão (ou de um <Link>/<a> com cara de botão) numa variante e num tamanho. */
export function buttonClass(variant: ButtonVariant = 'primary', size: ButtonSize = 'md'): string {
  if (variant === 'link') return linkClass
  return `${buttonBase} ${buttonSizes[size]} ${buttonColors[variant]}`
}

// Classes de cada variante no tamanho padrão, para <Link> e <a> que parecem botão.
export const buttonVariants: Record<ButtonVariant, string> = {
  primary: buttonClass('primary'),
  secondary: buttonClass('secondary'),
  ghost: buttonClass('ghost'),
  danger: buttonClass('danger'),
  whatsapp: buttonClass('whatsapp'),
  link: buttonClass('link'),
}

export const buttonDisabled =
  'disabled:opacity-55 disabled:cursor-not-allowed disabled:shadow-none disabled:active:translate-y-0'

// Miniatura de foto no formulário de anúncio (nova ou já publicada) e os botões sobre ela.
export const photoTile = 'relative w-24 h-24 rounded-control overflow-hidden bg-neutral-100 ring-1 ring-line'
export const photoAdjustButton =
  `absolute bottom-1 left-1 rounded-md bg-neutral-900/75 px-2 py-0.5 text-xs font-medium text-white backdrop-blur ` +
  `transition-colors duration-fast hover:bg-neutral-900 disabled:opacity-50 ${focusRing}`
export const photoRemoveButton =
  `absolute top-1 right-1 grid h-7 w-7 place-items-center rounded-full bg-neutral-900/75 text-white backdrop-blur ` +
  `transition-colors duration-fast hover:bg-danger disabled:opacity-50 ${focusRing}`

