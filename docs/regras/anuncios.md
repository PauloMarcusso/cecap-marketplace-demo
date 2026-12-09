# Price ceilings and listing title

The complete contract; the summary lives in `AGENTS.md`. Change both together, and the app (`frontend/src/lib/validateListing.ts`) together with the backend (`priceCeiling` and `hasWordWithoutVowel` in `backend/internal/service/listing_service.go`, called by `normalizeListing`).

## Price ceilings

They apply to every category, on create and on edit. Above the ceiling: 400 with `field` `price` and the literal message below (the app shows the same text in the field, before sending). At the exact ceiling it passes; one cent above fails. The messages are the product's user-facing text and stay in Portuguese.

| Category | Ceiling | Message |
|---|---|---|
| Sale (`sale`) | R$ 100,000.00 | O preço máximo em Venda é R$ 100.000,00. |
| Service (`service`) | R$ 100,000.00 | O preço máximo em Serviço é R$ 100.000,00. |
| Wanted (`wanted`, "Procuro") | R$ 100,000.00 | O preço máximo em Procuro é R$ 100.000,00. |
| Rent (`rent`) | R$ 50,000.00 per period | O preço máximo em Aluguel é R$ 50.000,00. |
| Property for sale (`property`, `purpose = sale`) | R$ 20,000,000.00 | O preço máximo em Imóveis à venda é R$ 20.000.000,00. |
| Property for rent (`property`, `purpose = rent`) | R$ 100,000.00 per month | O preço máximo em Imóveis para alugar é R$ 100.000,00. |
| Giveaway (`giveaway`, "Desapego") | no price | not applicable |

The ceiling is checked at the end of `normalizeListing`, after the `purpose` validation; a property with no purpose uses the sale ceiling (and is already refused by `purpose`). The column's limit (`NUMERIC(12,2)`, `MaxPrice`) still holds underneath and did not change.

## Title

Besides 3 to 100 characters, it cannot have any word of 5 or more letters with no vowel (a word is a continuous sequence of letters; digits, spaces and punctuation separate; vowels: a, e, i, o, u, with or without an accent, upper or lower case; "y" does not count). "TV LG 43", "DVD", "TV 50\"" and "bcdf" pass; "gjhghjg" and "Vendo bcdfg" do not. Otherwise: 400 with `field` `title` and "Escreva o título com palavras. Ex.: Bicicleta aro 29." (Write the title with words. E.g. "Bicicleta aro 29".) The app only checks the vowels once the length is already right, to show one message at a time.

## When it applies

- Create and edit: they validate.
- Renew, pause, reactivate and mark as sold: they do not revalidate. There is no migration: an old listing outside the rule stays up and can be renewed; it is only stopped when the owner edits it without fixing the price or the title.

## Default contact visibility

`contact_visibility` is `registered` ("Todos", everyone) or `neighborhood_only` ("Só do meu bairro", my neighborhood only); any other value gives 400 `contact_visibility`. The default is `registered`: creating without the field stores `registered` (`normalizeListing`), and the column's DEFAULT is also `registered` (migration `000028`). Editing without the field keeps the listing's saved visibility. In the form, "Todos" comes first (on the left) and checked when creating, with "Mais alcance, de qualquer bairro (padrão)." (More reach, from any neighborhood (default)); "Só do meu bairro" has "Mais privacidade." (More privacy); editing shows the saved value. Changing the default did not alter any existing listing (the migration does no UPDATE). Only the contact (phone and WhatsApp) follows the visibility, always in `redactContact`, in the backend; the listing itself appears to everyone.

## Typed price and enlarged photo

The price field only accepts digits and the cents comma: whatever is typed or pasted outside that (letters, symbols) is discarded on the spot, with the cents cut to 2 places. The dot is read before it leaves: if there is a comma, the dots are thousands separators ("1.500,00" → "1500,00"); with no comma, if the text matches grouped thousands `^\d{1,3}(\.\d{3})+$` ("1.500", "10.000", "1.250.000") the dots go away ("1500"), otherwise the first dot becomes the decimal comma ("19.99" → "19,99", "1." → "1,") and the rest go away (`sanitizePriceInput` in `frontend/src/lib/validateListing.ts`). The ceilings and messages stay as above. On the listing page, clicking the photo opens the enlarged photo full screen (`PhotoLightbox.tsx`) in any category; closing returns focus to the "Ampliar foto" (enlarge photo) button.
