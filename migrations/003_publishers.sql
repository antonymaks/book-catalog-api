BEGIN;

CREATE TABLE publishers (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL CHECK (name ~ '[^[:space:]]')
);

ALTER TABLE books
    ADD COLUMN publisher_id BIGINT
        REFERENCES publishers(id) ON DELETE RESTRICT;

COMMIT;
