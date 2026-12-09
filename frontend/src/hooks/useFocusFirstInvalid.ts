import { useCallback, useEffect, useRef, useState } from 'react'

// Depois de uma recusa local, move o foco ao primeiro campo com aria-invalid do formulário.
// Cada chamada de `focusFirstInvalid` conta uma vez; o foco vai depois que os erros foram pintados.
export function useFocusFirstInvalid() {
  const formRef = useRef<HTMLFormElement>(null)
  const [tick, setTick] = useState(0)
  useEffect(() => {
    if (tick > 0) formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
  }, [tick])
  const focusFirstInvalid = useCallback(() => setTick(t => t + 1), [])
  return { formRef, focusFirstInvalid }
}
