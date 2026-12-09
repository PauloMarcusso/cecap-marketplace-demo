-- Abertura para qualquer bairro (spec 2026-11-02-abertura-de-bairros). Todo usuário
-- passa a ter um bairro: o do ViaCEP, criado na hora se ainda não existe, ou o bairro
-- "cidade toda" da cidade quando o CEP não tem bairro. A situação core/satellite deixa
-- de existir.

-- Chave de comparação de nomes: ignora caixa, espaços nas pontas e acentos do português.
-- É a regra que vale para não duplicar bairros. IMMUTABLE para servir de índice.
CREATE FUNCTION fold_text(t TEXT) RETURNS TEXT
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    AS $$ SELECT lower(translate(btrim(t),
        'ÁÀÂÃÄÉÈÊËÍÌÎÏÓÒÔÕÖÚÙÛÜÇáàâãäéèêëíìîïóòôõöúùûüç',
        'AAAAAEEEEIIIIOOOOOUUUUCaaaaaeeeeiiiiooooouuuuc')) $$;

-- kind: 'bairro' ou 'cidade' (a cidade inteira, exibida como "Cunha (cidade toda)").
-- O bairro "cidade toda" guarda o nome da cidade em name.
ALTER TABLE neighborhoods
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'bairro' CHECK (kind IN ('bairro', 'cidade'));

-- A unicidade passa a ignorar caixa, acentos e espaços, para que dois cadastros no mesmo
-- bairro novo (mesmo simultâneos) não criem duplicado. O tipo entra na chave: um bairro
-- com o nome da cidade não se confunde com a cidade toda.
ALTER TABLE neighborhoods DROP CONSTRAINT neighborhoods_name_city_state_key;
CREATE UNIQUE INDEX neighborhoods_folded_key
    ON neighborhoods (fold_text(name), fold_text(city), fold_text(state), kind);

ALTER TABLE neighborhoods DROP COLUMN tier;
DROP TYPE neighborhood_tier;

-- Usuários sem bairro ligado (os "other"). A 000006, a 000009 e o cadastro já ligavam,
-- com esta mesma normalização, todo bairro confirmado pelo ViaCEP. Então um usuário sem
-- bairro cujo texto gravado bate com um bairro que já existia só pode ter digitado esse
-- texto no navegador (CEP geral, sem bairro no ViaCEP): ligá-lo ao bairro faria do texto
-- do navegador a regra. Ele vai para a cidade toda, como quem não tem bairro gravado.
-- Isso roda antes de criar os bairros que faltam, para que um bairro criado aqui não conte
-- como "já existia".
INSERT INTO neighborhoods (name, city, state, kind)
SELECT DISTINCT ON (fold_text(u.city), fold_text(u.state))
       btrim(u.city), btrim(u.city), upper(btrim(u.state)), 'cidade'
  FROM users u
 WHERE u.neighborhood_id IS NULL
   AND btrim(u.city) <> '' AND btrim(u.state) <> ''
   AND (btrim(u.neighborhood) = ''
        OR EXISTS (SELECT 1 FROM neighborhoods n
                    WHERE n.kind = 'bairro'
                      AND fold_text(n.name) = fold_text(u.neighborhood)
                      AND fold_text(n.city) = fold_text(u.city)
                      AND fold_text(n.state) = fold_text(u.state)))
 ORDER BY fold_text(u.city), fold_text(u.state), u.created_at
    ON CONFLICT DO NOTHING;

UPDATE users u
   SET neighborhood_id = c.id
  FROM neighborhoods c
 WHERE u.neighborhood_id IS NULL
   AND c.kind = 'cidade'
   AND fold_text(c.city) = fold_text(u.city)
   AND fold_text(c.state) = fold_text(u.state)
   AND (btrim(u.neighborhood) = ''
        OR EXISTS (SELECT 1 FROM neighborhoods n
                    WHERE n.kind = 'bairro'
                      AND fold_text(n.name) = fold_text(u.neighborhood)
                      AND fold_text(n.city) = fold_text(u.city)
                      AND fold_text(n.state) = fold_text(u.state)));

-- Os demais textos gravados vieram do ViaCEP (ou de cadastros antigos, digitados à mão):
-- cria os bairros que faltam a partir do bairro, cidade e UF gravados e liga cada um ao seu.
INSERT INTO neighborhoods (name, city, state, kind)
SELECT DISTINCT ON (fold_text(neighborhood), fold_text(city), fold_text(state))
       btrim(neighborhood), btrim(city), upper(btrim(state)), 'bairro'
  FROM users
 WHERE neighborhood_id IS NULL
   AND btrim(neighborhood) <> '' AND btrim(city) <> '' AND btrim(state) <> ''
 ORDER BY fold_text(neighborhood), fold_text(city), fold_text(state), created_at
    ON CONFLICT DO NOTHING;

UPDATE users u
   SET neighborhood_id = n.id
  FROM neighborhoods n
 WHERE u.neighborhood_id IS NULL
   AND n.kind = 'bairro'
   AND fold_text(n.name) = fold_text(u.neighborhood)
   AND fold_text(n.city) = fold_text(u.city)
   AND fold_text(n.state) = fold_text(u.state);

-- Os anúncios sem bairro recebem o bairro do dono.
UPDATE listings l
   SET neighborhood_id = u.neighborhood_id
  FROM users u
 WHERE u.id = l.user_id
   AND l.neighborhood_id IS NULL
   AND u.neighborhood_id IS NOT NULL;
