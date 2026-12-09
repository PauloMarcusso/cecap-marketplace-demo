-- Tira o período. Com aluguéis gravados, a volta é recusada: sem a coluna eles ficariam sem
-- período (a 000018 não subiria de novo, pela restrição) e o código anterior não conhece a
-- categoria 'rent'. Nada é apagado nem reescrito aqui; quem precisa voltar decide antes o
-- que fazer com esses anúncios.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM listings WHERE category = 'rent') THEN
        RAISE EXCEPTION 'há anúncios de aluguel; trate-os antes de desfazer a migration 000018';
    END IF;
END
$$;

ALTER TABLE listings DROP CONSTRAINT IF EXISTS listings_price_period_only_rent;
ALTER TABLE listings DROP COLUMN IF EXISTS price_period;
DROP TYPE IF EXISTS price_period;
