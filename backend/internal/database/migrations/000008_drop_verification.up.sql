-- A verificação por boleto saiu: quem é morador do Cecap agora vem do bairro (000006).
DROP TABLE verification_requests;
ALTER TABLE users DROP COLUMN verification_status;
DROP TYPE verification_request_status;
DROP TYPE verification_status;
