-- Nova categoria "Aluguel". Fica numa migration só dela porque o Postgres não deixa usar
-- um valor de enum recém-acrescentado na mesma transação; a 000018 já pode citá-lo.
ALTER TYPE listing_category ADD VALUE IF NOT EXISTS 'rent';
