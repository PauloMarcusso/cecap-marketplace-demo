-- O padrão da visibilidade do contato passa a ser 'registered' ("Todos"): mais alcance.
-- Só o DEFAULT muda; anúncio que já existe mantém a visibilidade que tinha (sem UPDATE).
ALTER TABLE listings ALTER COLUMN contact_visibility SET DEFAULT 'registered';
