-- Suspensão de contas pelo admin (spec 2026-11-03-conta-e-admin, regra 13; issue #50).
--
-- suspended_at nulo = conta ativa. Com data, a conta não entra, não renova o token, perde o
-- acesso na requisição seguinte (o middleware lê esta coluna a cada requisição) e tem os
-- anúncios ocultos do feed e do detalhe, sem apagá-los nem mudar o status. Reativar volta
-- as duas colunas a nulo; as suspensões anteriores ficam nos registros de admin_actions
-- (suspend_user / reactivate_user), gravados na mesma transação.
ALTER TABLE users
    ADD COLUMN suspended_at      TIMESTAMPTZ,
    ADD COLUMN suspension_reason TEXT;
