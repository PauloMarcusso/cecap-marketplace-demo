// O `next` do login vem da URL: só vale caminho interno. Rejeita o que não começa com "/",
// começa com "//", tem barra invertida, caractere de controle ou espaço (o navegador remove
// tab e quebra de linha, e "/\t/evil.com" viraria "//evil.com"), e confere pela URL resolvida
// que a origem continua a do app. Qualquer outra coisa volta para a home.
export function safeNext(next: string | null): string {
  if (!next || !next.startsWith('/') || next.startsWith('//')) return '/'
  if (/[\u0000- \u007f\\]/.test(next)) return '/'
  try {
    const url = new URL(next, window.location.origin)
    if (url.origin !== window.location.origin) return '/'
    return url.pathname + url.search + url.hash
  } catch {
    return '/'
  }
}
