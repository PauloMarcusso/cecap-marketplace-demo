-- Nova categoria "Imóveis". Fica numa migration só dela porque o Postgres não deixa usar
-- um valor de enum recém-acrescentado na mesma transação; a 000027 já pode citá-lo.
ALTER TYPE listing_category ADD VALUE IF NOT EXISTS 'property';
