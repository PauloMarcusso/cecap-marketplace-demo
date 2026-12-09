import { useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { errorProps, focusRing, hintClass, inputClass, inputClassSemMargem, labelClass } from '../lib/ui'

// A recusa (da API ou do app) logo abaixo do campo, com o id que errorProps aponta.
export function FieldError({ name, error }: { name: string; error?: string }) {
  return error ? (
    <p id={`${name}-erro`} role="alert" className="mt-1.5 flex items-start gap-1.5 text-sm text-danger">
      <svg aria-hidden="true" viewBox="0 0 20 20" className="mt-0.5 h-4 w-4 shrink-0" fill="currentColor">
        <path fillRule="evenodd" d="M10 18a8 8 0 1 0 0-16 8 8 0 0 0 0 16Zm-.75-11.5a.75.75 0 0 1 1.5 0v4a.75.75 0 0 1-1.5 0v-4ZM10 15a1 1 0 1 0 0-2 1 1 0 0 0 0 2Z" clipRule="evenodd" />
      </svg>
      {error}
    </p>
  ) : null
}

// Campo de texto com a recusa (da API ou do app) logo abaixo, ligada ao campo para leitor de tela.
export default function FormField({ label, name, id, value, onChange, error, type = 'text', autoComplete, required, minLength, maxLength, placeholder, hint, onBlur }: {
  label: string; name: string
  // Prefixo dos ids da dica e do erro quando dois campos da página têm o mesmo name.
  id?: string
  value: string; onChange: (v: string) => void
  error?: string; type?: string; autoComplete?: string
  required?: boolean; minLength?: number; maxLength?: number; placeholder?: string
  // Orientação sempre visível abaixo do campo, ligada a ele por aria-describedby (antes da recusa).
  hint?: ReactNode; onBlur?: () => void
}) {
  // Campo de senha: o botão mostra ou oculta o texto só na tela. O type muda, o autocomplete
  // e o valor não, e nada além do valor digitado sai do formulário.
  const [visivel, setVisivel] = useState(false)
  const ehSenha = type === 'password'
  // Valor limpado de fora (formulário enviado, não a pessoa apagando): a próxima senha volta oculta.
  const digitado = useRef(false)
  const anterior = useRef(value)
  useEffect(() => {
    if (value === '' && anterior.current !== '' && !digitado.current) setVisivel(false)
    anterior.current = value
    digitado.current = false
  }, [value])
  const inputId = useId()
  const base = id ?? name
  const hintId = `${base}-dica`
  const describedBy = [hint ? hintId : '', error ? `${base}-erro` : ''].filter(Boolean).join(' ')
  const input = (
    <input id={inputId} type={ehSenha && visivel ? 'text' : type} value={value} onChange={e => { digitado.current = true; onChange(e.target.value) }} onBlur={onBlur} autoComplete={autoComplete}
      required={required} minLength={minLength} maxLength={maxLength} placeholder={placeholder}
      {...errorProps(base, error)} {...(describedBy ? { 'aria-describedby': describedBy } : {})}
      className={ehSenha ? `${inputClassSemMargem} pr-24` : inputClass} />
  )
  return (
    <div>
      {ehSenha ? (
        <>
          <label htmlFor={inputId} className={labelClass}>{label}</label>
          {/* Contêiner só do input e do botão: o botão se alinha ao input, mesmo com o rótulo em duas linhas. */}
          <div className="relative mt-1.5">
            {input}
            <button type="button" aria-label={`Mostrar senha: ${label}`} aria-pressed={visivel} onClick={() => setVisivel(v => !v)}
              className={`absolute right-1.5 top-1/2 -translate-y-1/2 rounded-md px-2 py-1 text-sm font-medium text-primary hover:bg-primary-light ${focusRing}`}>
              Mostrar senha
            </button>
          </div>
        </>
      ) : (
        <label className="block">
          <span className={labelClass}>{label}</span>
          {input}
        </label>
      )}
      {hint && <div id={hintId} className={hintClass}>{hint}</div>}
      <FieldError name={base} error={error} />
    </div>
  )
}
