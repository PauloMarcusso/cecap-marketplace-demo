# Tetos de preço e título dos anúncios

Contrato completo; o resumo fica no `AGENTS.md`. Mude os dois juntos, e o app (`frontend/src/lib/validateListing.ts`) junto com o backend (`priceCeiling` e `hasWordWithoutVowel` em `backend/internal/service/listing_service.go`, chamados por `normalizeListing`).

## Tetos de preço

Valem para todas as categorias, ao criar e ao editar. Acima do teto: 400 com `field` `price` e a mensagem literal abaixo (o app mostra o mesmo texto no campo, antes de enviar). No teto exato passa; um centavo acima falha.

| Categoria | Teto | Mensagem |
|---|---|---|
| Venda (`sale`) | R$ 100.000,00 | O preço máximo em Venda é R$ 100.000,00. |
| Serviço (`service`) | R$ 100.000,00 | O preço máximo em Serviço é R$ 100.000,00. |
| Procuro (`wanted`) | R$ 100.000,00 | O preço máximo em Procuro é R$ 100.000,00. |
| Aluguel (`rent`) | R$ 50.000,00 por período | O preço máximo em Aluguel é R$ 50.000,00. |
| Imóveis à venda (`property`, `purpose = sale`) | R$ 20.000.000,00 | O preço máximo em Imóveis à venda é R$ 20.000.000,00. |
| Imóveis para alugar (`property`, `purpose = rent`) | R$ 100.000,00 por mês | O preço máximo em Imóveis para alugar é R$ 100.000,00. |
| Desapego (`giveaway`) | sem preço | não se aplica |

O teto é conferido no fim de `normalizeListing`, depois da validação de `purpose`; imóvel sem finalidade usa o teto de venda (e já é recusado por `purpose`). O limite da coluna (`NUMERIC(12,2)`, `MaxPrice`) continua valendo por baixo e não mudou.

## Título

Além de 3 a 100 caracteres, não pode ter nenhuma palavra de 5 letras ou mais sem vogal (palavra é uma sequência contínua de letras; dígitos, espaços e pontuação separam; vogais: a, e, i, o, u, com ou sem acento, maiúscula ou minúscula; "y" não conta). "TV LG 43", "DVD", "TV 50\"" e "bcdf" passam; "gjhghjg" e "Vendo bcdfg" não. Senão: 400 com `field` `title` e "Escreva o título com palavras. Ex.: Bicicleta aro 29." O app só confere as vogais quando o tamanho já está certo, para mostrar uma mensagem por vez.

## Quando vale

- Criar e editar: validam.
- Renovar, pausar, reativar e marcar como vendido: não revalidam. Não há migration: um anúncio antigo fora da regra continua no ar e pode ser renovado; só é barrado quando o dono o edita sem corrigir o preço ou o título.

## Visibilidade do contato padrão

`contact_visibility` é `registered` ("Todos") ou `neighborhood_only` ("Só do meu bairro"); outro valor dá 400 `contact_visibility`. O padrão é `registered`: criar sem o campo grava `registered` (`normalizeListing`), e o DEFAULT da coluna também é `registered` (migration `000028`). Editar sem o campo mantém a visibilidade salva do anúncio. No formulário, "Todos" vem primeiro (à esquerda) e marcado ao criar, com "Mais alcance, de qualquer bairro (padrão)."; "Só do meu bairro" tem "Mais privacidade."; a edição mostra o valor salvo. A troca do padrão não mudou nenhum anúncio existente (a migration não faz UPDATE). Só o contato (telefone e WhatsApp) segue a visibilidade, sempre em `redactContact`, no backend; o anúncio aparece para todos.

## Preço digitado e foto ampliada

O campo de preço só aceita dígitos e a vírgula dos centavos: o que for digitado ou colado fora disso (letras, símbolos) é descartado na hora, com os centavos cortados em 2 casas. O ponto é lido antes de sair: havendo vírgula, os pontos são milhar ("1.500,00" → "1500,00"); sem vírgula, se o texto casa com milhar agrupado `^\d{1,3}(\.\d{3})+$` ("1.500", "10.000", "1.250.000") os pontos saem ("1500"), senão o primeiro ponto vira a vírgula decimal ("19.99" → "19,99", "1." → "1,") e os demais saem (`sanitizePriceInput` em `frontend/src/lib/validateListing.ts`). Tetos e mensagens continuam os acima. Na página do anúncio, clicar na foto abre a foto ampliada em tela cheia (`PhotoLightbox.tsx`) em qualquer categoria; fechar devolve o foco ao botão "Ampliar foto".
