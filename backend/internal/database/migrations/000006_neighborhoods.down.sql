ALTER TABLE listings DROP COLUMN neighborhood_id;
ALTER TABLE users    DROP COLUMN neighborhood_id;
DROP TABLE neighborhoods;
DROP TYPE neighborhood_tier;
