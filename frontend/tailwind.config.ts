import type { Config } from 'tailwindcss'
import defaultTheme from 'tailwindcss/defaultTheme'

// Os valores dos tokens moram em src/index.css (variáveis CSS em :root); aqui só damos nomes
// do Tailwind a eles. Documentação e contrastes em docs/design-system.md.
// Cada cor é guardada como canais RGB ("37 91 70") para os modificadores de opacidade
// (bg-primary/10) continuarem funcionando.
const token = (name: string) => `rgb(var(--color-${name}) / <alpha-value>)`

export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  // hover só em aparelho com mouse: no toque, o estado de hover não fica "preso" depois do toque.
  future: { hoverOnlyWhenSupported: true },
  theme: {
    extend: {
      colors: {
        canvas: token('canvas'),
        surface: token('surface'),
        neutral: {
          50: token('neutral-50'),
          100: token('neutral-100'),
          200: token('neutral-200'),
          300: token('neutral-300'),
          400: token('neutral-400'),
          500: token('neutral-500'),
          600: token('neutral-600'),
          700: token('neutral-700'),
          800: token('neutral-800'),
          900: token('neutral-900'),
        },
        primary: {
          DEFAULT: token('primary'),
          hover: token('primary-hover'),
          light: token('primary-light'),
          soft: token('primary-soft'),
        },
        ink: {
          DEFAULT: token('ink'),
          muted: token('ink-muted'),
        },
        // Bordas: `line` separa cartões e divisores; `line-strong` (3:1 sobre branco e canvas)
        // contorna campos de formulário.
        line: { DEFAULT: token('line'), strong: token('line-strong') },
        success: { DEFAULT: token('success'), light: token('success-light') },
        danger: { DEFAULT: token('danger'), hover: token('danger-hover'), light: token('danger-light') },
        warning: { DEFAULT: token('warning'), light: token('warning-light'), line: token('warning-line') },
        // Gráficos da Visão geral (acentos gráficos, nunca texto): cada série também se distingue por
        // traço, marcador ou texto, então a cor não é a única pista.
        chart: {
          listings: token('chart-listings'),
          users: token('chart-users'),
          active: token('chart-active'),
          paused: token('chart-paused'),
          expired: token('chart-expired'),
          sold: token('chart-sold'),
        },
        // Verde do WhatsApp escurecido para o texto branco passar de 4,5:1 (o oficial não passa).
        whatsapp: { DEFAULT: token('whatsapp'), hover: token('whatsapp-hover') },
      },
      fontFamily: {
        // "Inter Fallback" é a Arial do aparelho com as medidas da Inter: enquanto a Inter baixa, o
        // texto já ocupa o mesmo espaço e nada pula quando ela chega.
        sans: ['"Inter Variable"', '"Inter Fallback"', ...defaultTheme.fontFamily.sans],
      },
      // Escala modular de razão ~1,2 sobre 16 px, com altura de linha em múltiplos de 4 px.
      // Os tamanhos grandes fecham o espaçamento entre letras, como a Inter pede.
      fontSize: {
        xs: ['0.75rem', { lineHeight: '1rem' }],
        sm: ['0.875rem', { lineHeight: '1.25rem' }],
        base: ['1rem', { lineHeight: '1.5rem' }],
        lg: ['1.125rem', { lineHeight: '1.75rem', letterSpacing: '-0.01em' }],
        xl: ['1.25rem', { lineHeight: '1.75rem', letterSpacing: '-0.015em' }],
        '2xl': ['1.5rem', { lineHeight: '2rem', letterSpacing: '-0.02em' }],
        '3xl': ['1.875rem', { lineHeight: '2.25rem', letterSpacing: '-0.025em' }],
        '4xl': ['2.25rem', { lineHeight: '2.5rem', letterSpacing: '-0.03em' }],
        '5xl': ['2.75rem', { lineHeight: '3rem', letterSpacing: '-0.035em' }],
      },
      // Raios semânticos: campos e botões (control), cartões (card), diálogos e folhas (sheet).
      // Os nomes do Tailwind continuam valendo; os semânticos são os que os componentes usam.
      borderRadius: {
        control: 'var(--radius-control)',
        card: 'var(--radius-card)',
        sheet: 'var(--radius-sheet)',
      },
      // Três níveis de elevação. `shadow` (sem sufixo) é o nível 1.
      boxShadow: {
        DEFAULT: 'var(--shadow-1)',
        sm: 'var(--shadow-1)',
        md: 'var(--shadow-2)',
        lg: 'var(--shadow-3)',
        xl: 'var(--shadow-3)',
      },
      transitionDuration: {
        DEFAULT: 'var(--duration-base)',
        fast: 'var(--duration-fast)',
        base: 'var(--duration-base)',
        slow: 'var(--duration-slow)',
      },
      transitionTimingFunction: {
        DEFAULT: 'var(--ease-standard)',
        standard: 'var(--ease-standard)',
        emphasized: 'var(--ease-emphasized)',
      },
      // Entradas curtas (diálogo, toast, menu). `prefers-reduced-motion` as zera no index.css.
      keyframes: {
        'fade-in': { from: { opacity: '0' }, to: { opacity: '1' } },
        'dialog-in': { from: { opacity: '0', transform: 'translateY(8px) scale(0.98)' }, to: { opacity: '1', transform: 'none' } },
        'toast-in': { from: { opacity: '0', transform: 'translateY(12px)' }, to: { opacity: '1', transform: 'none' } },
        'menu-in': { from: { opacity: '0', transform: 'translateY(-4px)' }, to: { opacity: '1', transform: 'none' } },
      },
      animation: {
        'fade-in': 'fade-in var(--duration-base) var(--ease-standard)',
        'dialog-in': 'dialog-in var(--duration-slow) var(--ease-emphasized)',
        'toast-in': 'toast-in var(--duration-slow) var(--ease-emphasized)',
        'menu-in': 'menu-in var(--duration-fast) var(--ease-standard)',
      },
    },
  },
  plugins: [],
} satisfies Config
