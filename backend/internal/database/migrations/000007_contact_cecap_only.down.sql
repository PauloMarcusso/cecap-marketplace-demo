-- O Postgres não permite remover um valor de enum. O valor 'cecap_only' fica no tipo;
-- é inofensivo sem linhas que o usem. Reverter de verdade exigiria recriar o tipo.
SELECT 1;
