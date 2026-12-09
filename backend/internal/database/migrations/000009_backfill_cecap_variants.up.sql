-- O backfill da 000006 só reconhecia o nome exato do bairro. Cadastros antigos com outra
-- grafia do Cecap ("Conjunto Cecap", "Jd. Cecap", "Cecap I"...) ficaram sem bairro, como
-- "outro", e perderam a publicação. Em Guarulhos/SP, qualquer bairro com "cecap" no nome
-- é o Parque Cecap. Só mexe em quem ainda está sem bairro.
UPDATE users u
   SET neighborhood_id = n.id
  FROM neighborhoods n
 WHERE n.name = 'Parque Cecap'
   AND u.neighborhood_id IS NULL
   AND lower(u.neighborhood) LIKE '%cecap%'
   AND lower(trim(u.city)) = lower(n.city)
   AND upper(trim(u.state)) = n.state;

-- Os anúncios desses usuários recebem o bairro do dono.
UPDATE listings l
   SET neighborhood_id = u.neighborhood_id
  FROM users u
 WHERE u.id = l.user_id
   AND l.neighborhood_id IS NULL
   AND u.neighborhood_id IS NOT NULL;
