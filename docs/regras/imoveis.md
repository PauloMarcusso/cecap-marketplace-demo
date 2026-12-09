# Imóveis

Regra completa, movida do `AGENTS.md` sem mudar o texto. O resumo e o que não pode ser enfraquecido ficam lá; mude os dois juntos.

Real estate is its own category, `property` ("Imóveis"; Sale and Rent stay for everything else). Create and edit require `purpose` (`sale|rent`) and `property_type` (`house|apartment|room|land|commercial`), else 400 with `field` `purpose` or `property_type`; price is required, and `period` (as in Rent) is required only when `purpose = rent` and dropped on sale. Outside `property` both fields are ignored and stored null (CHECK `listings_property_fields`, migrations `000026` and `000027`; no existing listing was reclassified). `GET /listings` also takes `purpose` and `property_type` (invalid → 400 with the field), combinable with `category`, `q` and `scope`, and the `bairro` completion applies the same filters to its count and query. Sale and Rent never list real estate. The "Vendido"/"Alugado" label is the app's; the status stays `sold`.

Os tetos de preço (imóvel à venda até R$ 20.000.000,00, para alugar até R$ 100.000,00 por mês) e a regra do título estão em [`anuncios.md`](anuncios.md).
