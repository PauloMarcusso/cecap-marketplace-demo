export interface CEPData { cep: string; logradouro: string; bairro: string; localidade: string; uf: string }

// Retorna null para CEP mal formatado, inexistente ou se o ViaCEP estiver fora do ar —
// o usuário sempre pode preencher o endereço à mão.
export async function lookupCEP(cep: string): Promise<CEPData | null> {
  const clean = cep.replace(/\D/g, '')
  if (clean.length !== 8) return null
  try {
    const res = await fetch(`https://viacep.com.br/ws/${clean}/json/`)
    if (!res.ok) return null
    const data = await res.json()
    return data.erro ? null : data
  } catch {
    return null
  }
}
