import type { Me } from '../api/types'

// Quem pode anunciar é decisão da API: o /me traz publish_refusal (o que falta no cadastro)
// só quando a pessoa não pode. A interface só reflete essa resposta.
export function canPublish(me: Me | null): boolean {
  return me != null && !me.publish_refusal
}

// A mesma mensagem que a API usa no 403. Sem usuário (não deveria acontecer numa rota
// protegida), pede para entrar.
export function publishRefusal(me: Me | null): string {
  return me?.publish_refusal || 'Entre para anunciar'
}
