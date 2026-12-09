// Versão dos Termos de uso e da Política de privacidade que o cadastro envia e aceita. Muda junto
// com `service.TermsVersion` (backend/internal/service/auth_service.go), que recusa o cadastro com
// outra versão. Ao mudar, mude também TERMS_DATE_LABEL e a data de cada página. A data exibida nas
// páginas é separada (PRIVACY_DATE_LABEL, TERMS_PAGE_DATE_LABEL); TERMS_DATE_LABEL só serve de
// padrão do `updatedLabel` em LegalPage.
export const TERMS_VERSION = '2026-11-26'
export const TERMS_DATE_LABEL = '26/11/2026'

// Versão das regras de conteúdo patrocinado (seção 9 dos Termos) que quem pede um destaque aceita no
// formulário. É própria do destaque: mudá-la não muda TERMS_VERSION nem pede novo aceite dos termos. Muda
// junto com `service.HighlightRulesVersion` (backend/internal/service/highlight_service.go), que grava
// a versão no destaque; um teste do backend (service/highlight_rules_version_test.go) lê este arquivo e confere que as duas batem.
export const HIGHLIGHT_RULES_VERSION = '2026-11-25'

// E-mail de contato, que também atende como encarregado e recebe os pedidos de direitos. Vem do
// build (VITE_SUPPORT_EMAIL) para poder acompanhar o `SUPPORT_EMAIL` do backend; o padrão é o mesmo
// dele (backend/internal/config).
export const SUPPORT_EMAIL: string = import.meta.env.VITE_SUPPORT_EMAIL || 'suporte@cecap.example'
