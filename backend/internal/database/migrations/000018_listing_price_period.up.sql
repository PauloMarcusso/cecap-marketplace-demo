-- Período do preço do aluguel: por dia, semana ou mês ("R$ 800,00/mês"). Só o aluguel tem
-- período, e todo aluguel tem um; nos outros tipos (e nos anúncios antigos) fica nulo.
CREATE TYPE price_period AS ENUM ('day', 'week', 'month');

ALTER TABLE listings ADD COLUMN price_period price_period;

ALTER TABLE listings ADD CONSTRAINT listings_price_period_only_rent
    CHECK ((category = 'rent') = (price_period IS NOT NULL));
