BEGIN;
CREATE TABLE reviews (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    book_id BIGINT NOT NULL REFERENCES books(id) ON DELETE RESTRICT,
    rating INTEGER NOT NULL CHECK (rating BETWEEN 1 AND 5),
    text TEXT NOT NULL CHECK (text ~ '[^[:space:]]'),
    UNIQUE (user_id, book_id)
);
CREATE INDEX reviews_book_id_idx ON reviews (book_id);
COMMIT;
