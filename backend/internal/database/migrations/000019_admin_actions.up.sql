-- Histórico das ações do admin (spec 2026-11-03-conta-e-admin, regra 17). Nenhuma rota
-- apaga nem edita um registro: a API só insere (junto com a ação) e lê.
--
-- admin_id vira nulo quando a conta do admin for apagada (regra 7.3); o registro fica.
-- target_id não tem FK: o alvo pode sumir (o anúncio removido é apagado de vez) e, quando
-- o alvo for um usuário apagado, o vínculo também vira nulo. target_label é o retrato
-- mínimo do alvo (título do anúncio, nome do bairro) para o registro continuar legível.
--
-- action não tem CHECK: as ações futuras (arquivar denúncia, suspender, promover...) entram
-- sem migration; o service valida os valores conhecidos. target_type tem CHECK porque os
-- quatro tipos da regra 17.1 já são todos conhecidos.
CREATE TABLE admin_actions (
    id           UUID PRIMARY KEY,
    admin_id     UUID REFERENCES users(id) ON DELETE SET NULL,
    action       TEXT NOT NULL CHECK (action <> ''),
    target_type  TEXT NOT NULL CHECK (target_type IN ('user', 'listing', 'neighborhood', 'report')),
    target_id    UUID,
    reason       TEXT NOT NULL DEFAULT '',
    target_label TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX admin_actions_created_at_idx ON admin_actions (created_at DESC, id);
CREATE INDEX admin_actions_admin_id_idx ON admin_actions (admin_id);
