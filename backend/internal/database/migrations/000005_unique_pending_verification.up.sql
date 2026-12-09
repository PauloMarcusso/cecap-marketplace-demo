-- No máximo um pedido pendente por usuário (fecha a corrida de envios simultâneos).
CREATE UNIQUE INDEX uniq_verification_pending_per_user ON verification_requests (user_id) WHERE status = 'pending';
